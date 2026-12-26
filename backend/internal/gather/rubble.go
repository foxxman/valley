package gather

import (
	"context"
	"errors"

	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"
)

// LootRubble transfers as many tiles as fit. Bag changes and the exact amount
// left on the ground commit together, including the last tile of a pile.
func (s *Service) LootRubble(ctx context.Context, gameID, playerID string, x, y int) (Result, error) {
	if _, err := s.games.Find(ctx, gameID); err != nil {
		return Result{}, err
	}
	px, py, ok := s.presence.Position(gameID, playerID)
	if !ok || !inReach(px, py, x, y) {
		return Result{}, ErrNotInReach
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	count, err := mapstate.LockRubble(ctx, tx, gameID, x, y)
	if err != nil {
		return Result{}, err
	}
	if count == 0 {
		return Result{}, ErrAlreadyTaken
	}
	taken, err := inventory.GrantUpTo(ctx, tx, gameID, playerID, mapstate.RoofTile, count)
	if errors.Is(err, inventory.ErrBagFull) {
		return Result{}, ErrBagFull
	}
	if err != nil {
		return Result{}, err
	}
	cell, err := mapstate.SaveRubble(ctx, tx, gameID, x, y, count-taken)
	if err != nil {
		return Result{}, err
	}
	slots, err := s.bags.ListTx(ctx, tx, gameID, playerID)
	if err != nil {
		return Result{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, err
	}
	return Result{
		Cell:      cell,
		Inventory: inventory.Inventory{Capacity: inventory.Capacity, Slots: slots},
	}, nil
}
