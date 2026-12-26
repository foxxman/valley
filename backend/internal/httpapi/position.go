package httpapi

import (
	"context"
	"net/http"

	"game/backend/internal/presence"
)

type PositionService interface {
	LastPosition(ctx context.Context, gameID, playerID string) (*presence.Coordinates, error)
}

func RegisterPosition(mux *http.ServeMux, world PositionService, sessions PlayerSession) {
	h := &positionHandler{world: world, sessions: sessions}
	mux.HandleFunc("GET /api/games/{id}/position", h.get)
}

type positionHandler struct {
	world    PositionService
	sessions PlayerSession
}

// get возвращает последние координаты текущего игрока.
//
// @Summary Позиция игрока
// @Description Координаты в пикселях мира. До первого входа возвращается null.
// @Tags games
// @Produce json
// @Security AccessCookie
// @Param id path string true "ID игры"
// @Success 200 {object} presence.Coordinates "Координаты или null"
// @Failure 401 {object} errorBody "unauthorized"
// @Failure 404 {object} errorBody "game_not_found"
// @Failure 500 {object} errorBody
// @Router /api/games/{id}/position [get]
func (h *positionHandler) get(w http.ResponseWriter, r *http.Request) {
	current, ok := authenticate(w, r, h.sessions)
	if !ok {
		return
	}
	position, err := h.world.LastPosition(r.Context(), r.PathValue("id"), current.ID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, position)
}
