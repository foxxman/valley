package gather

import (
	"context"
	"game/backend/internal/inventory"
)

func (s *Service) checkChests(ctx context.Context, gameID, playerID string, chests ...*inventory.Chest) error {
	if _, err := s.games.Find(ctx, gameID); err != nil {
		return err
	}
	x, y, ok := s.presence.Position(gameID, playerID)
	if !ok {
		return ErrNotInReach
	}
	for _, c := range chests {
		if c == nil {
			continue
		}
		if !adjacent(x, y, c.X, c.Y) {
			return ErrNotInReach
		}
	}
	return nil
}

func (s *Service) OpenChest(ctx context.Context, gameID, playerID string, c inventory.Chest) (inventory.Inventory, error) {
	if err := s.checkChests(ctx, gameID, playerID, &c); err != nil {
		return inventory.Inventory{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return inventory.Inventory{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err = inventory.LockChests(ctx, tx, gameID, &c); err != nil {
		return inventory.Inventory{}, err
	}
	slots, err := inventory.ChestSlots(ctx, tx, gameID, c)
	if err != nil {
		return inventory.Inventory{}, err
	}
	return inventory.Inventory{Capacity: inventory.Capacity, Slots: slots}, tx.Commit(ctx)
}

func (s *Service) Transfer(ctx context.Context, gameID, playerID string, m inventory.Transfer) (inventory.Inventory, error) {
	if m.From == nil && m.To == nil || m.From != nil && m.To != nil && *m.From == *m.To {
		return inventory.Inventory{}, ErrInvalidKind
	}
	if err := s.checkChests(ctx, gameID, playerID, m.From, m.To); err != nil {
		return inventory.Inventory{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return inventory.Inventory{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	bag, err := inventory.Move(ctx, tx, gameID, playerID, m)
	if err != nil {
		return inventory.Inventory{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return inventory.Inventory{}, err
	}
	return bag, nil
}
