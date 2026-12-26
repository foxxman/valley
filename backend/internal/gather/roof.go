package gather

import (
	"context"
	"errors"

	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"

	"github.com/jackc/pgx/v5"
)

var (
	ErrRoofOpen        = mapstate.ErrRoofOpen
	ErrRoofLarge       = mapstate.ErrRoofLarge
	ErrRoofDoor        = mapstate.ErrRoofDoor
	ErrRoofCovered     = mapstate.ErrRoofCovered
	ErrRoofUnsupported = mapstate.ErrRoofUnsupported
	ErrRoofMaterials   = errors.New("not enough roof tiles")
)

func (s *Service) placeRoof(ctx context.Context, gameID, playerID string, x, y, slot int) (Result, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	cells, err := mapstate.CoverRoom(ctx, tx, gameID, x, y)
	if err != nil {
		return Result{}, err
	}
	paid, err := inventory.ConsumeStack(ctx, tx, gameID, playerID, slot, mapstate.RoofTile, len(cells))
	if err != nil {
		return Result{}, err
	}
	if !paid {
		return Result{}, ErrRoofMaterials
	}
	return s.finishRoof(ctx, tx, gameID, playerID, cells)
}

func (s *Service) RemoveRoof(ctx context.Context, gameID, playerID string, x, y int) (Result, error) {
	if _, err := s.games.Find(ctx, gameID); err != nil {
		return Result{}, err
	}
	px, py, ok := s.presence.Position(gameID, playerID)
	if !ok || tileOf(px) != x || tileOf(py) != y {
		return Result{}, ErrNotInReach
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	cells, err := mapstate.RemoveRoof(ctx, tx, gameID, x, y)
	if err != nil {
		return Result{}, err
	}
	if len(cells) == 0 {
		return Result{}, ErrAlreadyTaken
	}
	err = s.bags.Grant(ctx, tx, gameID, playerID, mapstate.RoofTile, len(cells))
	if errors.Is(err, inventory.ErrBagFull) {
		return Result{}, ErrBagFull
	}
	if err != nil {
		return Result{}, err
	}
	return s.finishRoof(ctx, tx, gameID, playerID, cells)
}

func (s *Service) finishRoof(ctx context.Context, tx pgx.Tx, gameID, playerID string, cells []mapstate.Cell) (Result, error) {
	slots, err := s.bags.ListTx(ctx, tx, gameID, playerID)
	if err != nil {
		return Result{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, err
	}
	return Result{
		Inventory: inventory.Inventory{Capacity: inventory.Capacity, Slots: slots},
		Cell:      cells[0], Cells: cells[1:],
	}, nil
}
