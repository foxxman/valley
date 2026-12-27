package gather

import (
	"context"
	"errors"

	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"

	"github.com/jackc/pgx/v5"
)

var (
	ErrRoofChanged     = mapstate.ErrRoofChanged
	ErrRoofOpen        = mapstate.ErrRoofOpen
	ErrRoofLarge       = mapstate.ErrRoofLarge
	ErrRoofDoor        = mapstate.ErrRoofDoor
	ErrRoofCovered     = mapstate.ErrRoofCovered
	ErrRoofUnsupported = mapstate.ErrRoofUnsupported
	ErrRoofMaterials   = errors.New("not enough roof tiles")
)

func (s *Service) placeRoof(ctx context.Context, gameID, playerID string, x, y, slot int, confirmed string) (Result, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := mapstate.LockBuilding(ctx, tx, gameID, x, y); err != nil {
		return Result{}, err
	}
	if err := s.checkPlacementPath(ctx, tx, gameID, playerID, x, y); err != nil {
		return Result{}, err
	}
	cells, err := mapstate.CoverRoom(ctx, tx, gameID, x, y, confirmed)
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
	return s.finishBatch(ctx, tx, gameID, playerID, cells)
}

func (s *Service) RemoveRoof(ctx context.Context, gameID, playerID string, x, y int, confirmed string) (out Result, actionErr error) {
	finish, reserveErr := s.Vitals.Begin(gameID, playerID, 4, .15)
	if reserveErr != nil {
		return Result{}, reserveErr
	}
	defer func() { finish(actionErr == nil) }()
	if _, err := s.games.Find(ctx, gameID); err != nil {
		return Result{}, err
	}
	inside := func() bool {
		px, py, ok := s.presence.Position(gameID, playerID)
		return ok && tileOf(px) == x && tileOf(py) == y
	}
	if !inside() {
		return Result{}, ErrNotInReach
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := mapstate.LockBuilding(ctx, tx, gameID, x, y); err != nil {
		return Result{}, err
	}
	if !inside() {
		return Result{}, ErrNotInReach
	}
	cells, err := mapstate.RemoveRoof(ctx, tx, gameID, x, y, confirmed)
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
	return s.finishBatch(ctx, tx, gameID, playerID, cells)
}

func (s *Service) finishBatch(ctx context.Context, tx pgx.Tx, gameID, playerID string, cells []mapstate.Cell) (Result, error) {
	bag, err := s.bags.Changed(ctx, tx, gameID, playerID)
	if err != nil {
		return Result{}, err
	}
	if err := mapstate.Commit(ctx, tx, gameID, &cells[0]); err != nil {
		return Result{}, err
	}
	return Result{
		Inventory: bag,
		Cell:      cells[0], Cells: cells[1:],
	}, nil
}
