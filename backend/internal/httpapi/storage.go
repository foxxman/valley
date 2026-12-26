package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"game/backend/internal/inventory"
	"game/backend/internal/presence"
	"game/backend/internal/realtime"
)

type StorageService interface {
	OpenChest(context.Context, string, string, inventory.Chest) (inventory.Inventory, error)
	Transfer(context.Context, string, string, inventory.Transfer) (inventory.Inventory, error)
}

type storageHandler struct {
	service  StorageService
	sessions PlayerSession
	publish  mapPublisher
}

func RegisterStorage(mux *http.ServeMux, service StorageService, sessions PlayerSession, publish mapPublisher) {
	h := storageHandler{service, sessions, publish}
	mux.HandleFunc("GET /api/games/{id}/chests/{x}/{y}", h.open)
	mux.HandleFunc("POST /api/games/{id}/actions/transfer", h.transfer)
}

func coordinates(x, y string) (*inventory.Chest, bool) {
	a, ex := strconv.ParseInt(x, 10, 32)
	b, ey := strconv.ParseInt(y, 10, 32)
	return &inventory.Chest{X: int(a), Y: int(b)}, ex == nil && ey == nil
}

func containerID(key string) (*inventory.Chest, bool) {
	if key == "bag" {
		return nil, true
	}
	x, y, _ := strings.Cut(key, ",")
	return coordinates(x, y)
}

// @Summary Содержимое соседнего сундука
// @Tags inventory
// @Security AccessCookie
// @Produce json
// @Param id path string true "ID игры"
// @Param x path int true "X клетки"
// @Param y path int true "Y клетки"
// @Success 200 {object} inventoryBody
// @Failure 400,401,404,500 {object} errorBody
// @Router /api/games/{id}/chests/{x}/{y} [get]
func (h storageHandler) open(w http.ResponseWriter, r *http.Request) {
	p, ok := authenticate(w, r, h.sessions)
	if !ok {
		return
	}
	c, ok := coordinates(r.PathValue("x"), r.PathValue("y"))
	if !ok {
		writeError(w, 400, "invalid_body")
		return
	}
	chest, err := h.service.OpenChest(r.Context(), r.PathValue("id"), p.ID, *c)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, toInventoryBody(chest))
}

type transferRequest struct {
	From     string `json:"from" example:"bag" binding:"required"`
	To       string `json:"to" example:"9,8" binding:"required"`
	Slot     *int   `json:"slot" binding:"required"`
	ItemID   string `json:"itemId" binding:"required"`
	Quantity int    `json:"quantity" binding:"required"`
	Expected int    `json:"expected" binding:"required"`
} //@name transferRequest

type transferResponse struct {
	Bag *inventoryBody `json:"bag,omitempty"`
} //@name transferResponse

// @Summary Перенос между рюкзаком и сундуком или двумя сундуками
// @Description from и to — bag или координаты x,y. expected — исходное количество в выбранной ячейке.
// @Tags inventory
// @Security AccessCookie
// @Accept json
// @Produce json
// @Param id path string true "ID игры"
// @Param body body transferRequest true "Перенос"
// @Success 200 {object} transferResponse
// @Failure 400,401,404,409,500 {object} errorBody
// @Router /api/games/{id}/actions/transfer [post]
func (h storageHandler) transfer(w http.ResponseWriter, r *http.Request) {
	p, ok := authenticate(w, r, h.sessions)
	if !ok {
		return
	}
	var b transferRequest
	if decodeBody(w, r, &b) != nil || b.Slot == nil || *b.Slot < 0 || *b.Slot >= inventory.Capacity || b.ItemID == "" || b.Quantity < 1 || b.Quantity > b.Expected {
		writeError(w, 400, "invalid_body")
		return
	}
	from, a := containerID(b.From)
	to, z := containerID(b.To)
	if !a || !z {
		writeError(w, 400, "invalid_body")
		return
	}
	id := r.PathValue("id")
	bag, err := h.service.Transfer(r.Context(), id, p.ID, inventory.Transfer{From: from, To: to, Slot: *b.Slot, ItemID: b.ItemID, Quantity: b.Quantity, Expected: b.Expected})
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	// Invalidate by coordinates only. Contents require a fresh proximity check.
	room := presence.Room(id)
	for _, c := range []*inventory.Chest{from, to} {
		if c == nil {
			continue
		}
		if env, err := realtime.NewEnvelope("chest", room, c); err == nil {
			h.publish.Publish(room, env, nil)
		}
	}
	var out transferResponse
	if bag.Capacity > 0 {
		data := toInventoryBody(bag)
		out.Bag = &data
	}
	writeJSON(w, 200, out)
}
