package httpapi

import (
	"errors"
	"net/http"

	"game/backend/internal/inventory"
	"game/backend/internal/presence"
)

type equipmentRequest struct {
	Index      *int   `json:"index" example:"-1"`
	BagVersion *int64 `json:"bagVersion"`
} //@name equipmentRequest

// RegisterEquipment changes one physical slot in the player's bag.
// @Summary Взять инструмент из ячейки 0–19 или убрать из руки (-1)
// @Tags inventory
// @Accept json
// @Produce json
// @Security AccessCookie
// @Param id path string true "ID игры"
// @Param body body equipmentRequest true "Ячейка и версия рюкзака"
// @Success 200 {object} inventoryBody
// @Failure 400,401,404,409,500 {object} errorBody
// @Router /api/games/{id}/equipment/main-hand [put]
func RegisterEquipment(mux *http.ServeMux, bags *inventory.Repository, games inventory.Games, sessions PlayerSession, world *presence.Service) {
	mux.HandleFunc("PUT /api/games/{id}/equipment/main-hand", func(w http.ResponseWriter, r *http.Request) {
		player, ok := authenticate(w, r, sessions)
		if !ok {
			return
		}
		var req equipmentRequest
		if decodeBody(w, r, &req) != nil || req.Index == nil || req.BagVersion == nil {
			writeError(w, 400, "invalid_body")
			return
		}
		id := r.PathValue("id")
		if _, err := games.Find(r.Context(), id); err != nil {
			writeServiceError(w, r, err)
			return
		}
		bag, err := bags.Equip(r.Context(), id, player.ID, *req.Index, *req.BagVersion)
		if errors.Is(err, inventory.ErrEquipment) {
			writeError(w, 409, "invalid_equipment")
			return
		}
		if errors.Is(err, inventory.ErrBagFull) {
			writeError(w, 409, "bag_full")
			return
		}
		if err != nil {
			writeServiceError(w, r, err)
			return
		}
		world.Equipment(id, player.ID, bag.MainHand, bag.BagVersion)
		writeJSON(w, 200, toInventoryBody(bag))
	})
}
