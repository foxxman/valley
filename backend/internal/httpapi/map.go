package httpapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"game/backend/internal/gather"
	"game/backend/internal/mapstate"
	"game/backend/internal/presence"
	"game/backend/internal/realtime"
)

type MapService interface {
	LootRubble(ctx context.Context, gameID, playerID string, x, y int) (gather.Result, error)
	RemoveRoof(ctx context.Context, gameID, playerID string, x, y int, roofPlan string) (gather.Result, error)
	Door(ctx context.Context, gameID, playerID string, x, y int, kind string) (mapstate.Cell, error)
	PlaceConfirmed(ctx context.Context, gameID, playerID string, x, y, slot int, kind, confirmedPlan string) (gather.Result, error)
	Snapshot(ctx context.Context, gameID string, window mapstate.Window) (mapstate.Snapshot, error)
	Gather(ctx context.Context, gameID, playerID string, x, y int, kind string) (gather.Result, error)
	Strike(ctx context.Context, gameID, playerID string, x, y int, kind string) (gather.StrikeResult, error)
}

type mapPublisher interface {
	Publish(room string, env realtime.Envelope, except *realtime.Client)
}

type mapBody struct {
	Revision int64      `json:"revision"`
	Cells    []cellBody `json:"cells"`
} //@name mapJournal

type cellBody struct {
	Revision int64              `json:"revision,omitempty"`
	X        int                `json:"x" example:"1"`
	Y        int                `json:"y" example:"2"`
	Layers   map[string]*string `json:"layers"`
} //@name mapCell

type gatherBody struct {
	MainHand   string              `json:"mainHand"`
	BagVersion int64               `json:"bagVersion"`
	Cells      []cellBody          `json:"cells,omitempty"`
	Capacity   int                 `json:"capacity" example:"20"`
	Slots      []inventorySlotBody `json:"slots"`
	Cell       cellBody            `json:"cell"`
} //@name gatherResult

type gatherRequest struct {
	X    int    `json:"x" example:"4"`
	Y    int    `json:"y" example:"5"`
	Kind string `json:"kind" example:"flower-0"`
} //@name gatherRequest

type strikeEvent struct {
	PlayerID string `json:"playerId"`
	MainHand string `json:"mainHand"`
	DX       int    `json:"dx"`
	DY       int    `json:"dy"`
}

type strikeRequest struct {
	X    int    `json:"x" example:"4"`
	Y    int    `json:"y" example:"5"`
	Kind string `json:"kind" example:"tree" enums:"straw-mat,sleeping-bag,campfire,chair,bed,soft-bed,royal-bed,window,stove,table,wardrobe,rug,nightstand,planter,painting,torch,tree,stone,wood-wall,wood-wall-v,wood-door,wood-door-open,wood-door-v,wood-door-v-open,wood-floor,wood-floor-v,workbench,chest,wood-post,bridge-post,wood-bridge"`
} //@name strikeRequest

type strikeBody struct {
	MainHand   string              `json:"mainHand"`
	BagVersion int64               `json:"bagVersion,omitempty"`
	Cells      []cellBody          `json:"cells,omitempty"`
	Broken     bool                `json:"broken" example:"false"`
	Capacity   int                 `json:"capacity,omitempty" example:"20"`
	Slots      []inventorySlotBody `json:"slots,omitempty"`
	Cell       cellBody            `json:"cell"`
} //@name strikeResult

type MapObserver interface {
	MapChanged(gameID string, cell mapstate.Cell, extra []mapstate.Cell, strike bool)
}

func RegisterMap(mux *http.ServeMux, journal MapService, sessions PlayerSession, publish mapPublisher, observers ...MapObserver) func(string, mapstate.Cell, ...mapstate.Cell) {
	h := &mapHandler{observers: observers, journal: journal, sessions: sessions, publish: publish}
	mux.HandleFunc("GET /api/games/{id}/map", h.list)
	mux.HandleFunc("POST /api/games/{id}/actions/gather", h.gather)
	mux.HandleFunc("POST /api/games/{id}/actions/place", h.place)
	mux.HandleFunc("POST /api/games/{id}/actions/door", h.door)
	mux.HandleFunc("POST /api/games/{id}/actions/loot", h.lootRubble)
	mux.HandleFunc("POST /api/games/{id}/actions/remove-roof", h.removeRoof)
	mux.HandleFunc("POST /api/games/{id}/actions/strike", h.strike)
	return func(id string, cell mapstate.Cell, extra ...mapstate.Cell) { h.publishCells(id, cell, extra, nil) }
}

type mapHandler struct {
	observers []MapObserver
	journal   MapService
	sessions  PlayerSession
	publish   mapPublisher
}

// list возвращает журнал текущих изменений карты.
//
//	@Summary	Журнал карты
//	@Tags		map
//	@Produce	json
//	@Security	AccessCookie
//	@Param		id	path		string	true	"ID игры"
//
// @Param cx query integer false "Центральный чанк X, по умолчанию 0"
// @Param cy query integer false "Центральный чанк Y, по умолчанию 0"
// @Description Квадрат 11×11 чанков и общая ревизия карты на момент чтения. cx и cy передаются вместе.
// @Failure 400 {object} errorBody "invalid_body"
//
//	@Success	200	{object}	mapBody
//	@Failure	401	{object}	errorBody	"unauthorized"
//	@Failure	404	{object}	errorBody	"game_not_found"
//	@Failure	500	{object}	errorBody
//	@Router		/api/games/{id}/map [get]
func (h *mapHandler) list(w http.ResponseWriter, r *http.Request) {
	if _, ok := authenticate(w, r, h.sessions); !ok {
		return
	}
	query := r.URL.Query()
	var window mapstate.Window
	if query.Has("cx") || query.Has("cy") {
		x, ex := strconv.ParseInt(query.Get("cx"), 10, 24)
		y, ey := strconv.ParseInt(query.Get("cy"), 10, 24)
		if ex != nil || ey != nil || len(query["cx"]) != 1 || len(query["cy"]) != 1 {
			writeError(w, http.StatusBadRequest, "invalid_body")
			return
		}
		window = mapstate.Window{CX: int(x), CY: int(y)}
	}
	w.Header().Set("Cache-Control", "no-store")
	snapshot, err := h.journal.Snapshot(r.Context(), r.PathValue("id"), window)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	body := toMapBody(snapshot.Cells)
	body.Revision = snapshot.Revision
	writeJSON(w, http.StatusOK, body)
}

// gather срывает цветок в досягаемости и кладёт его в рюкзак.
//
//	@Summary	Собрать цветок
//	@Tags		map
//	@Accept		json
//	@Produce	json
//	@Security	AccessCookie
//	@Param		id		path		string			true	"ID игры"
//	@Param		body	body		gatherRequest	true	"Клетка и вид цветка"
//	@Success	200		{object}	gatherBody
//	@Failure	400		{object}	errorBody	"invalid_body, invalid_kind или not_in_reach"
//	@Failure	401		{object}	errorBody	"unauthorized"
//	@Failure	404		{object}	errorBody	"game_not_found"
//	@Failure	409		{object}	errorBody	"already_taken или bag_full"
//	@Failure	500		{object}	errorBody
//	@Router		/api/games/{id}/actions/gather [post]
func (h *mapHandler) gather(w http.ResponseWriter, r *http.Request) {
	current, ok := authenticate(w, r, h.sessions)
	if !ok {
		return
	}
	body, err := readGather(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	gameID := r.PathValue("id")
	result, err := h.journal.Gather(r.Context(), gameID, current.ID, body.X, body.Y, body.Kind)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	h.publishResult(w, gameID, result)
}

// A whole roof changes in one transaction. Broadcast its cells in one frame
// so a client never renders half a collapse or overflows its send queue.
func (h *mapHandler) publishCells(gameID string, update mapstate.Cell, extra []mapstate.Cell, strike *strikeEvent) (cellBody, []cellBody) {
	for _, obs := range h.observers {
		obs.MapChanged(gameID, update, extra, strike != nil)
	}
	cell := toCellBody(update)
	room := presence.Room(gameID)
	cells := toMapBody(extra).Cells
	payload := struct {
		cellBody
		Cells  []cellBody   `json:"cells,omitempty"`
		Strike *strikeEvent `json:"strike,omitempty"`
	}{cell, cells, strike}
	if env, err := realtime.NewEnvelope("map", room, payload); err == nil {
		h.publish.Publish(room, env, nil)
	}
	return cell, cells
}

func (h *mapHandler) publishResult(w http.ResponseWriter, gameID string, result gather.Result) {
	cell := toCellBody(result.Cell)
	var cells []cellBody
	if result.Cell.Revision != 0 || len(result.Cell.Layers) > 0 {
		cell, cells = h.publishCells(gameID, result.Cell, result.Cells, nil)
	}
	bag := toInventoryBody(result.Inventory)
	writeJSON(w, http.StatusOK, gatherBody{
		MainHand:   bag.MainHand,
		BagVersion: bag.BagVersion,
		Capacity:   bag.Capacity,
		Slots:      bag.Slots,
		Cell:       cell,
		Cells:      cells,
	})
}

// strike наносит один удар по разрушаемому объекту в досягаемости.
//
//	@Summary	Ударить по объекту
//	@Tags		map
//	@Accept		json
//	@Produce	json
//	@Security	AccessCookie
//	@Param		id		path		string			true	"ID игры"
//	@Param		body	body		strikeRequest	true	"Клетка и вид объекта"
//	@Success	200		{object}	strikeBody
//	@Failure	400		{object}	errorBody	"invalid_body, invalid_kind или not_in_reach"
//	@Failure	401		{object}	errorBody	"unauthorized"
//	@Failure	404		{object}	errorBody	"game_not_found"
//	@Failure	409		{object}	errorBody	"already_taken, chest_not_empty или bag_full"
//	@Failure	500		{object}	errorBody
//	@Router		/api/games/{id}/actions/strike [post]
func (h *mapHandler) strike(w http.ResponseWriter, r *http.Request) {
	current, ok := authenticate(w, r, h.sessions)
	if !ok {
		return
	}
	var body strikeRequest
	if err := decodeBody(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	gameID := r.PathValue("id")
	result, err := h.journal.Strike(r.Context(), gameID, current.ID, body.X, body.Y, body.Kind)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	cell, cells := h.publishCells(gameID, result.Cell, result.Cells, &strikeEvent{current.ID, result.MainHand, result.DX, result.DY})
	response := strikeBody{Broken: result.Broken, Cell: cell, Cells: cells}
	if result.Broken {
		bag := toInventoryBody(result.Inventory)
		response.MainHand = bag.MainHand
		response.BagVersion = bag.BagVersion
		response.Capacity = bag.Capacity
		response.Slots = bag.Slots
	}
	writeJSON(w, http.StatusOK, response)
}

func readGather(w http.ResponseWriter, r *http.Request) (gatherRequest, error) {
	var body gatherRequest
	if err := decodeBody(w, r, &body); err != nil {
		return gatherRequest{}, err
	}
	return body, nil
}

func decodeBody(w http.ResponseWriter, r *http.Request, dest any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		return err
	}
	err := decoder.Decode(&struct{}{})
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err == nil {
		return errors.New("trailing json")
	}
	return err
}

func toMapBody(cells []mapstate.Cell) mapBody {
	body := mapBody{Cells: make([]cellBody, 0, len(cells))}
	for _, cell := range cells {
		body.Cells = append(body.Cells, toCellBody(cell))
	}
	return body
}

func toCellBody(cell mapstate.Cell) cellBody {
	layers := make(map[string]*string, len(cell.Layers))
	for key, value := range cell.Layers {
		layers[key] = value
	}
	return cellBody{Revision: cell.Revision, X: cell.X, Y: cell.Y, Layers: layers}
}

type placeRequest struct {
	// Required for wood-bridge and wood-bridge-v. Sorted dx,dy offsets of new sections.
	BridgePlan string `json:"bridgePlan,omitempty" example:"0,0;1,0"`
	// Required for roof-tile. Sorted dx,dy offsets relative to the chosen cell, one per tile.
	RoofPlan string `json:"roofPlan,omitempty" example:"0,0;1,0"`
	X        *int   `json:"x" binding:"required"`
	Y        *int   `json:"y" binding:"required"`
	Slot     *int   `json:"slot" binding:"required" minimum:"0" maximum:"19"`
	Kind     string `json:"kind" binding:"required" example:"chest" enums:"straw-mat,sleeping-bag,campfire,chair,bed,soft-bed,royal-bed,window,stove,table,wardrobe,rug,nightstand,planter,painting,torch,chest,workbench,wood-wall,wood-wall-v,wood-floor,wood-floor-v,wood-door,wood-door-v,wood-post,roof-tile,wood-bridge,wood-bridge-v"`
} //@name placeRequest

// place устанавливает предмет из выбранной ячейки.
// @Summary Разместить предмет в квадрате 5×5
// @Description Для wood-bridge и wood-bridge-v передайте bridgePlan со смещениями новых секций в порядке dx, затем dy.
// @Description Для roof-tile передайте roofPlan со смещениями всех клеток от (x,y), в порядке dx, затем dy. Например, 0,0;1,0 для двух клеток.
// @Tags map
// @Accept json
// @Produce json
// @Security AccessCookie
// @Param id path string true "ID игры"
// @Param body body placeRequest true "Клетка, индекс ячейки и вид предмета"
// @Success 200 {object} gatherBody
// @Failure 400 {object} errorBody "invalid_body, invalid_kind, not_in_reach"
// @Failure 401 {object} errorBody
// @Failure 404 {object} errorBody
// @Failure 409 {object} errorBody "placement_blocked, missing_item, roof_open, roof_door, roof_large, roof_covered, roof_unsupported, roof_materials, roof_changed"
// @Failure 500 {object} errorBody
// @Router /api/games/{id}/actions/place [post]
func (h *mapHandler) place(w http.ResponseWriter, r *http.Request) {
	current, ok := authenticate(w, r, h.sessions)
	if !ok {
		return
	}
	var body placeRequest
	if decodeBody(w, r, &body) != nil || body.X == nil || body.Y == nil || body.Slot == nil || body.Kind == "" || (body.Kind == mapstate.RoofTile) != (body.RoofPlan != "") || mapstate.IsBridge(body.Kind) != (body.BridgePlan != "") {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	gameID := r.PathValue("id")
	result, err := h.journal.PlaceConfirmed(r.Context(), gameID, current.ID, *body.X, *body.Y, *body.Slot, body.Kind, cmp.Or(body.BridgePlan, body.RoofPlan))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	h.publishResult(w, gameID, result)
}

type doorRequest struct {
	X    *int   `json:"x" binding:"required"`
	Y    *int   `json:"y" binding:"required"`
	Kind string `json:"kind" binding:"required" enums:"wood-door,wood-door-v,wood-door-open,wood-door-v-open"`
} //@name doorRequest

type doorResponse struct {
	Cell cellBody `json:"cell"`
} //@name doorResponse

// @Summary Открыть или закрыть соседнюю дверь
// @Tags map
// @Accept json
// @Produce json
// @Security AccessCookie
// @Param id path string true "ID игры"
// @Param body body doorRequest true "Клетка и текущее состояние двери"
// @Success 200 {object} doorResponse
// @Failure 400 {object} errorBody "invalid_body, invalid_kind, not_in_reach"
// @Failure 401 {object} errorBody
// @Failure 404 {object} errorBody
// @Failure 409 {object} errorBody "placement_blocked"
// @Failure 500 {object} errorBody
// @Router /api/games/{id}/actions/door [post]
func (h *mapHandler) door(w http.ResponseWriter, r *http.Request) {
	current, ok := authenticate(w, r, h.sessions)
	if !ok {
		return
	}
	var body doorRequest
	if decodeBody(w, r, &body) != nil || body.X == nil || body.Y == nil || body.Kind == "" {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	gameID := r.PathValue("id")
	result, err := h.journal.Door(r.Context(), gameID, current.ID, *body.X, *body.Y, body.Kind)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	cell, _ := h.publishCells(gameID, result, nil, nil)
	writeJSON(w, http.StatusOK, doorResponse{Cell: cell})
}

type cellRequest struct {
	X *int `json:"x" binding:"required"`
	Y *int `json:"y" binding:"required"`
} //@name cellRequest

// @Summary Забрать черепицу из завала в пределах досягаемости
// @Tags map
// @Accept json
// @Produce json
// @Security AccessCookie
// @Param id path string true "ID игры"
// @Param body body cellRequest true "Клетка с завалом"
// @Success 200 {object} gatherBody
// @Failure 400 {object} errorBody "invalid_body, not_in_reach"
// @Failure 401 {object} errorBody
// @Failure 404 {object} errorBody
// @Failure 409 {object} errorBody "already_taken, bag_full"
// @Failure 500 {object} errorBody
// @Router /api/games/{id}/actions/loot [post]
func (h *mapHandler) lootRubble(w http.ResponseWriter, r *http.Request) {
	player, ok := authenticate(w, r, h.sessions)
	if !ok {
		return
	}
	var body cellRequest
	if decodeBody(w, r, &body) != nil || body.X == nil || body.Y == nil {
		writeError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	gameID := r.PathValue("id")
	result, err := h.journal.LootRubble(r.Context(), gameID, player.ID, *body.X, *body.Y)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	h.publishResult(w, gameID, result)
}

type removeRoofRequest struct {
	cellRequest
	RoofPlan string `json:"roofPlan" binding:"required" example:"0,0;1,0"`
} //@name removeRoofRequest

// @Summary Разобрать крышу над игроком с возвратом всей черепицы
// @Description roofPlan содержит смещения всех клеток крыши от клетки игрока в том же формате, что при установке.
// @Tags map
// @Accept json
// @Produce json
// @Security AccessCookie
// @Param id path string true "ID игры"
// @Param body body removeRoofRequest true "Клетка игрока и подтверждённая форма крыши"
// @Success 200 {object} gatherBody
// @Failure 400 {object} errorBody "invalid_body, not_in_reach"
// @Failure 401 {object} errorBody
// @Failure 404 {object} errorBody
// @Failure 409 {object} errorBody "already_taken, bag_full, roof_changed"
// @Failure 500 {object} errorBody
// @Router /api/games/{id}/actions/remove-roof [post]
func (h *mapHandler) removeRoof(w http.ResponseWriter, r *http.Request) {
	player, ok := authenticate(w, r, h.sessions)
	if !ok {
		return
	}
	var body removeRoofRequest
	if decodeBody(w, r, &body) != nil || body.X == nil || body.Y == nil || body.RoofPlan == "" {
		writeError(w, 400, "invalid_body")
		return
	}
	gameID := r.PathValue("id")
	result, err := h.journal.RemoveRoof(r.Context(), gameID, player.ID, *body.X, *body.Y, body.RoofPlan)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	h.publishResult(w, gameID, result)
}
