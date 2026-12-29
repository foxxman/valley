package gather

import (
	"context"
	"errors"
	"strings"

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
	return s.PlaceConfirmed(ctx, gameID, playerID, x, y, slot, kind, "")
}

func (s *Service) PlaceConfirmed(ctx context.Context, gameID, playerID string, x, y, slot int, kind, confirmedPlan string) (out Result, actionErr error) {
	finish, reserveErr := s.Vitals.Begin(gameID, playerID, 1, 0)
	if reserveErr != nil {
		return Result{}, reserveErr
	}
	defer func() { finish(actionErr == nil) }()
	slug := strings.TrimSuffix(kind, "-v")
	switch slug {
	case mapstate.Bridge, "wood-wall", "wood-door", "wood-floor":
	case "wheat-sheaf", mapstate.Rack, mapstate.Thresher, mapstate.Bale, "torch", "workbench", "chest", "wood-post", mapstate.RoofTile:
		if slug != kind {
			return Result{}, ErrInvalidKind
		}
	default:
		if !mapstate.Furniture(kind) && kind != "rug" {
			return Result{}, ErrInvalidKind
		}
	}
	layer := mapstate.PlacementLayer(kind)
	if slot < 0 || slot >= inventory.Capacity {
		return Result{}, ErrInvalidKind
	}
	g, err := s.games.Find(ctx, gameID)
	if err != nil {
		return Result{}, err
	}
	px, py, ok := s.presence.Position(gameID, playerID)
	ownTile := (kind == "torch" || slug == mapstate.Bridge || layer == mapstate.LayerFloor || kind == mapstate.RoofTile) && x == tileOf(px) && y == tileOf(py)
	if !ok || (!placementReach(px, py, x, y) && !ownTile) {
		return Result{}, ErrNotInReach
	}
	if kind == mapstate.RoofTile {
		return s.placeRoof(ctx, gameID, playerID, x, y, slot, confirmedPlan)
	}
	switch kind {
	case "wheat-sheaf", mapstate.Rack, mapstate.Thresher, mapstate.Bale:
		return s.placeYard(ctx, g, playerID, x, y, slot, kind)
	}
	base, err := worldgen.MeadowAt(g.GeneratorVersion, g.WorldSeed, x, y)
	if err != nil {
		return Result{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if slug == mapstate.Bridge {
		cells, err := mapstate.BuildBridge(ctx, tx, gameID, x, y, g.GeneratorVersion, g.WorldSeed, kind, confirmedPlan)
		if err != nil {
			return Result{}, err
		}
		if len(cells) == 0 {
			return Result{}, ErrBlocked
		}
		for _, c := range cells {
			if err := s.checkPlacementPath(ctx, tx, gameID, playerID, c.X, c.Y); err != nil {
				return Result{}, err
			}
		}
		paid, err := inventory.ConsumeStack(ctx, tx, gameID, playerID, slot, slug, len(cells))
		if err != nil {
			return Result{}, err
		}
		if !paid {
			return Result{}, ErrMissingItem
		}
		return s.finishBatch(ctx, tx, gameID, playerID, cells)
	}
	if kind == "wood-post" && base.Terrain == "water" {
		kind = mapstate.BridgePost
	}
	placed, err := mapstate.PlaceFacing(ctx, tx, gameID, x, y, kind, base, tileOf(py))
	if err != nil {
		return Result{}, err
	}
	if !placed {
		return Result{}, ErrBlocked
	}
	if err := s.checkPlacementPath(ctx, tx, gameID, playerID, x, y); err != nil {
		return Result{}, err
	}
	if mapstate.Bed(kind) {
		if _, err = tx.Exec(ctx, `INSERT INTO bed_access(game_id,x,y,owner_id) VALUES($1,$2,$3,$4)`, gameID, x, y, playerID); err != nil {
			return Result{}, err
		}
	}
	used, err := inventory.ConsumeOne(ctx, tx, gameID, playerID, slot, slug)
	if err != nil {
		return Result{}, err
	}
	if !used {
		return Result{}, ErrMissingItem
	}
	bag, err := s.bags.Changed(ctx, tx, gameID, playerID)
	if err != nil {
		return Result{}, err
	}
	cell := mapstate.Cell{X: x, Y: y, Layers: map[string]*string{layer: &kind}}
	if err = s.commitChange(ctx, tx, gameID, &cell); err != nil {
		return Result{}, err
	}
	return Result{Inventory: bag,
		Cell: cell}, nil
}

// StationNearby checks the live player position and holds the feature until crafting commits.
func (s *Service) StationNearby(ctx context.Context, tx pgx.Tx, gameID, playerID string, x, y int, kind string) (bool, error) {
	px, py, ok := s.presence.Position(gameID, playerID)
	if !ok || !adjacent(px, py, x, y) {
		return false, nil
	}
	if clear, err := mapstate.Exposed(ctx, tx, gameID, x, y); err != nil || !clear {
		return false, err
	}
	var found bool
	err := tx.QueryRow(ctx, `SELECT true FROM map_cells WHERE game_id=$1 AND x=$2 AND y=$3
 AND layer='feature' AND value=$4 FOR SHARE`, gameID, x, y, kind).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return found, err
}

func (s *Service) Door(ctx context.Context, gameID, playerID string, x, y int, kind string) (mapstate.Cell, error) {
	var cell mapstate.Cell
	base := strings.TrimSuffix(kind, "-open")
	if base != "wood-door" && base != "wood-door-v" {
		return cell, ErrInvalidKind
	}
	if _, err := s.games.Find(ctx, gameID); err != nil {
		return cell, err
	}
	px, py, ok := s.presence.Position(gameID, playerID)
	if !ok || !adjacent(px, py, x, y) {
		return cell, ErrNotInReach
	}
	return s.ToggleDoor(ctx, gameID, x, y, kind)
}

// ToggleDoor also serves server-controlled actors after their path check.
func (s *Service) ToggleDoor(ctx context.Context, gameID string, x, y int, kind string) (mapstate.Cell, error) {
	var cell mapstate.Cell
	base := strings.TrimSuffix(kind, "-open")
	next := base
	if kind == base {
		next += "-open"
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return cell, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	changed, err := mapstate.ChangeDoor(ctx, tx, gameID, x, y, kind, next)
	if err != nil {
		return cell, err
	}
	if !changed {
		return cell, ErrBlocked
	}
	cell = mapstate.Cell{X: x, Y: y, Layers: map[string]*string{mapstate.LayerFeature: &next}}
	err = s.commitChange(ctx, tx, gameID, &cell)
	return cell, err
}

// Only feature changes can introduce or remove a building collision.
func (s *Service) commitChange(ctx context.Context, tx pgx.Tx, gameID string, cell *mapstate.Cell) error {
	commit := func() error { return mapstate.Commit(ctx, tx, gameID, cell) }
	value, changed := cell.Layers[mapstate.LayerFeature]
	if !changed {
		return commit()
	}
	blocking := value != nil && *value != mapstate.BridgePost && *value != "wood-door-open" && *value != "wood-door-v-open"
	ok, err := s.presence.CommitPassability(gameID, cell.X, cell.Y, blocking, commit)
	if err != nil {
		return err
	}
	if !ok {
		return ErrBlocked
	}
	return nil
}
