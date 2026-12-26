package gather

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"
	"game/backend/internal/worldgen"
)

var (
	ErrBlocked     = errors.New("placement blocked")
	ErrMissingItem = errors.New("item no longer in selected slot")
)

func placementReach(px, py float64, x, y int) bool {
	cx, cy := tileOf(px), tileOf(py)
	return x >= cx-2 && x <= cx+2 && y >= cy-2 && y <= cy+2 && (x != cx || y != cy)
}

// Place locks the map cell before the bag, as in Strike. A failed debit rolls
// back the feature. Only the caller receives the resulting inventory.
func (s *Service) Place(ctx context.Context, gameID, playerID string, x, y, slot int, kind string) (Result, error) {
	if (kind != "chest" && kind != "workbench") || slot < 0 || slot >= inventory.Capacity {
		return Result{}, ErrInvalidKind
	}
	g, err := s.games.Find(ctx, gameID)
	if err != nil {
		return Result{}, err
	}
	px, py, ok := s.presence.Position(gameID, playerID)
	if !ok || !placementReach(px, py, x, y) {
		return Result{}, ErrNotInReach
	}
	base, err := worldgen.At(g.GeneratorVersion, g.WorldSeed, x, y)
	if err != nil {
		return Result{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	placed, err := mapstate.PlaceFeature(ctx, tx, gameID, x, y, kind, base)
	if err != nil {
		return Result{}, err
	}
	if !placed || s.presence.Occupied(gameID, x, y) {
		return Result{}, ErrBlocked
	}
	used, err := inventory.ConsumeOne(ctx, tx, gameID, playerID, slot, kind)
	if err != nil {
		return Result{}, err
	}
	if !used {
		return Result{}, ErrMissingItem
	}
	slots, err := s.bags.ListTx(ctx, tx, gameID, playerID)
	if err != nil {
		return Result{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Result{}, err
	}
	return Result{Inventory: inventory.Inventory{Capacity: inventory.Capacity, Slots: slots},
		Cell: mapstate.Cell{X: x, Y: y, Layers: map[string]*string{mapstate.LayerFeature: &kind}}}, nil
}

// StationNearby checks the live player position and holds the feature until crafting commits.
func (s *Service) StationNearby(ctx context.Context, tx pgx.Tx, gameID, playerID string, x, y int, kind string) (bool, error) {
	px, py, ok := s.presence.Position(gameID, playerID)
	if !ok || !adjacent(px, py, x, y) {
		return false, nil
	}
	var found bool
	err := tx.QueryRow(ctx, `SELECT true FROM map_cells WHERE game_id=$1 AND x=$2 AND y=$3
 AND layer='feature' AND value=$4 FOR SHARE`, gameID, x, y, kind).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return found, err
}
