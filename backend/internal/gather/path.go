package gather

import (
	"context"

	"game/backend/internal/mapstate"
	"github.com/jackc/pgx/v5"
)

// Re-read the position after waiting on structural locks. The initial
// reach check is still needed to bound the work done by the transaction.
func (s *Service) checkPlacementPath(ctx context.Context, tx pgx.Tx, gameID, playerID string, x, y int) error {
	px, py, ok := s.presence.Position(gameID, playerID)
	cx, cy := tileOf(px), tileOf(py)
	if !ok || abs(cx-x) > 2 || abs(cy-y) > 2 {
		return ErrNotInReach
	}
	clear, err := mapstate.PlacementClear(ctx, tx, gameID, cx, cy, x, y)
	if err != nil {
		return err
	}
	if !clear {
		return ErrBlocked
	}
	return nil
}
