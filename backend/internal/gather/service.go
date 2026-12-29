package gather

import (
	"context"
	"errors"
	"fmt"
	"game/backend/internal/vitals"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"game/backend/internal/damage"
	"game/backend/internal/equipment"
	"game/backend/internal/game"
	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"
	"game/backend/internal/worldgen"
)

var (
	ErrAlreadyTaken = errors.New("already taken")
	ErrBagFull      = errors.New("bag full")
	ErrNotInReach   = errors.New("not in reach")
	ErrInvalidKind  = errors.New("invalid kind")
)

type txBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

type Cells interface {
	Snapshot(ctx context.Context, gameID string, window mapstate.Window) (mapstate.Snapshot, error)
	ClaimFlora(ctx context.Context, tx pgx.Tx, gameID string, x, y int) (mapstate.FloraClaim, error)
	Hit(ctx context.Context, tx pgx.Tx, gameID string, x, y, maxDurability, damage int, target mapstate.Node) (mapstate.Hit, error)
}

type Bags interface {
	Grant(ctx context.Context, tx pgx.Tx, gameID, playerID, slug string, quantity int) error
	Changed(ctx context.Context, tx pgx.Tx, gameID, playerID string) (inventory.Inventory, error)
}

type Games interface {
	Find(ctx context.Context, id string) (game.Game, error)
}

type Presence interface {
	CommitPassability(gameID string, x, y int, blocking bool, commit func() error) (bool, error)
	Position(gameID, playerID string) (x, y float64, ok bool)
}

type Result struct {
	Inventory inventory.Inventory
	Cell      mapstate.Cell
	Cells     []mapstate.Cell // Further map patches committed by the same action.
}

// StrikeResult is one blow. Inventory is set only when Broken is true.
type StrikeResult struct {
	MainHand  string
	DX, DY    int
	Broken    bool
	Inventory inventory.Inventory
	Cell      mapstate.Cell
	Cells     []mapstate.Cell // Further map patches committed by the same action.
}

type Service struct {
	PersonalFields bool // Autonomous residents may only work their own plots.
	Elapsed        func(string) time.Duration
	Vitals         *vitals.Service
	pool           txBeginner
	cells          Cells
	bags           Bags
	games          Games
	presence       Presence
}

func NewService(pool txBeginner, cells Cells, bags Bags, games Games, presence Presence) *Service {
	return &Service{pool: pool, cells: cells, bags: bags, games: games, presence: presence}
}

func (s *Service) Snapshot(ctx context.Context, gameID string, window mapstate.Window) (mapstate.Snapshot, error) {
	if _, err := s.games.Find(ctx, gameID); err != nil {
		return mapstate.Snapshot{}, err
	}
	return s.cells.Snapshot(ctx, gameID, window)
}

// actionCell checks the player's distance and resolves the base cell before
// opening a transaction. The journal itself must be checked under lock.
func (s *Service) actionCell(ctx context.Context, gameID, playerID string, x, y int) (worldgen.Cell, game.Game, int, int, error) {
	g, err := s.games.Find(ctx, gameID)
	if err != nil {
		return worldgen.Cell{}, g, 0, 0, err
	}
	pixelX, pixelY, ok := s.presence.Position(gameID, playerID)
	if !ok || !inReach(pixelX, pixelY, x, y) {
		return worldgen.Cell{}, g, 0, 0, ErrNotInReach
	}
	cell, err := worldgen.At(g.GeneratorVersion, g.WorldSeed, x, y)
	return cell, g, x - tileOf(pixelX), y - tileOf(pixelY), err
}

// Gather claims the flora cell and grants one item in a single transaction.
// The cell is locked before the bag so two players cannot deadlock.
// A full bag rolls the claim back and leaves the flower on the map.
func (s *Service) Gather(ctx context.Context, gameID, playerID string, x, y int, kind string) (out Result, actionErr error) {
	cost, fatigue := ThreshCost(kind)
	finish, reserveErr := s.Vitals.Begin(gameID, playerID, cost, fatigue)
	if reserveErr != nil {
		return Result{}, reserveErr
	}
	defer func() { finish(actionErr == nil) }()
	switch kind {
	case "hand-thresh":
		return s.handThresh(ctx, gameID, playerID, x, y)
	case "yard-load", "yard-hit", "yard-take", "yard-remove", "yard-cancel":
		return s.workYard(ctx, gameID, playerID, x, y, kind)
	}
	if fieldAction(kind) {
		return s.farm(ctx, gameID, playerID, x, y, kind)
	}
	if !mapstate.IsFlower(kind) && kind != "berries" {
		return Result{}, ErrInvalidKind
	}
	base, _, _, _, err := s.actionCell(ctx, gameID, playerID, x, y)
	if err != nil {
		return Result{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	clear, err := mapstate.Exposed(ctx, tx, gameID, x, y)
	if err != nil {
		return Result{}, err
	}
	if !clear {
		return Result{}, ErrBlocked
	}
	cell := clearedFlora(x, y)
	if kind == "berries" {
		err = tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM map_cells WHERE game_id=$1 AND x=$2 AND y=$3 AND layer IN ('feature','floor','torch') AND value IS NOT NULL)`, gameID, x, y).Scan(&clear)
		if err != nil {
			return Result{}, err
		}
		if !clear {
			return Result{}, ErrBlocked
		}
		if !mapstate.Berries(base.Flora, x, y) {
			return Result{}, ErrAlreadyTaken
		}
		var now time.Duration
		if s.Elapsed != nil {
			now = s.Elapsed(gameID)
			if now < 0 {
				return Result{}, ErrNotInReach
			}
		}
		picked, err := mapstate.PickBerries(ctx, tx, gameID, x, y, now)
		if err != nil {
			return Result{}, err
		}
		if !picked {
			return Result{}, ErrAlreadyTaken
		}
		empty := mapstate.EmptyBush
		cell.Layers[mapstate.LayerFlora] = &empty
	} else {
		claim, err := s.cells.ClaimFlora(ctx, tx, gameID, x, y)
		if err != nil {
			return Result{}, err
		}
		if claim.Taken || claim.Inserted && base.Flora != kind {
			return Result{}, ErrAlreadyTaken
		}
		slug := claim.Held
		if claim.Inserted {
			slug = base.Flora
		}
		if slug == "" {
			return Result{}, fmt.Errorf("claim flora %s %d,%d", gameID, x, y)
		}
		if err := s.bags.Grant(ctx, tx, gameID, playerID, slug, 1); err != nil {
			if errors.Is(err, inventory.ErrBagFull) {
				return Result{}, ErrBagFull
			}
			return Result{}, err
		}
	}
	bag, err := s.bags.Changed(ctx, tx, gameID, playerID)
	if err != nil {
		return Result{}, err
	}

	if err := mapstate.Commit(ctx, tx, gameID, &cell); err != nil {
		return Result{}, err
	}
	if kind == "berries" {
		s.Vitals.Feed(gameID, playerID)
	}
	return Result{
		Inventory: bag,
		Cell:      cell,
	}, nil
}

func clearedFlora(x, y int) mapstate.Cell {
	return mapstate.Cell{
		X:      x,
		Y:      y,
		Layers: map[string]*string{mapstate.LayerFlora: nil},
	}
}

// Strike applies one blow with the equipped item on a destructible node.
// The cell lock inside Hit is taken before the bag lock inside Grant.
// A full bag rolls the blow back and leaves the recorded durability in place.
func (s *Service) Strike(ctx context.Context, gameID, playerID string, x, y int, kind string) (StrikeResult, error) {
	node, ok := breakable(kind)
	if !ok {
		return StrikeResult{}, ErrInvalidKind
	}
	base, g, dx, dy, err := s.actionCell(ctx, gameID, playerID, x, y)
	if err != nil {
		return StrikeResult{}, err
	}
	if kind == "torch" && dy >= 0 {
		// The back of a wall is inaccessible. Recheck the mount under the hit lock.
		node.Target.FromBehind = true
	}
	node.Target.Generated = (kind == "tree" && base.Tree) || (kind == "stone" && base.Terrain == "stone")
	// Routine damage uses the same local shared lock as gathering. Retry
	// only a potentially destructive strike, re-reading the cell under all
	// affected chunks' exclusive locks before writing anything.
	result, err := s.strikeOnce(ctx, gameID, playerID, x, y, node, g)
	if errors.Is(err, mapstate.ErrRegionLockRequired) {
		node.Target.RegionLocked = true
		result, err = s.strikeOnce(ctx, gameID, playerID, x, y, node, g)
	}
	result.DX, result.DY = dx, dy
	return result, err
}

func (s *Service) strikeOnce(ctx context.Context, gameID, playerID string, x, y int, node node, g game.Game) (StrikeResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return StrikeResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if err := inventory.LockHand(ctx, tx, gameID, playerID); err != nil {
		return StrikeResult{}, err
	}
	hand, err := inventory.Hand(ctx, tx, gameID, playerID)
	if err != nil {
		return StrikeResult{}, err
	}
	power := damage.Strike(equipment.Find(hand).Bonus, node.Effective...)
	cost, fatigue := StrikeCost(node.Target.PresentValue, power)
	finish, err := s.Vitals.Begin(gameID, playerID, cost, fatigue)
	if err != nil {
		return StrikeResult{}, err
	}
	paid := false
	defer func() { finish(paid) }()
	if node.Target.RegionLocked {
		if err := mapstate.LockStrike(ctx, tx, gameID, x, y, node.Target.PresentValue); err != nil {
			return StrikeResult{}, err
		}
	}
	clear, err := mapstate.Exposed(ctx, tx, gameID, x, y)
	if err != nil {
		return StrikeResult{}, err
	}
	if !clear {
		return StrikeResult{}, ErrBlocked
	}
	hit, err := s.cells.Hit(ctx, tx, gameID, x, y, node.Max, power, node.Target)
	if err != nil {
		return StrikeResult{}, err
	}
	if hit.Gone {
		return StrikeResult{}, ErrAlreadyTaken
	}

	var extra []mapstate.Cell

	if hit.Broken && node.Target.RegionLocked {
		if mapstate.IsBridgePart(node.Target.PresentValue) {
			extra, err = mapstate.SinkBridge(ctx, tx, gameID, x, y, g.GeneratorVersion, g.WorldSeed)
		} else {
			extra, err = mapstate.Collapse(ctx, tx, gameID, x, y, node.Target.PresentValue)
		}
		if err != nil {
			return StrikeResult{}, err
		}
	}

	var bag inventory.Inventory
	if hit.Broken {
		if mapstate.Bed(node.Target.PresentValue) {
			if _, err = tx.Exec(ctx, "DELETE FROM bed_access WHERE game_id=$1 AND x=$2 AND y=$3", gameID, x, y); err != nil {
				return StrikeResult{}, err
			}
		}
		for _, piece := range node.Loot {
			if err := s.bags.Grant(ctx, tx, gameID, playerID, piece.Slug, piece.Quantity); err != nil {
				if errors.Is(err, inventory.ErrBagFull) {
					return StrikeResult{}, ErrBagFull
				}
				return StrikeResult{}, err
			}
		}
		bag, err = s.bags.Changed(ctx, tx, gameID, playerID)
		if err != nil {
			return StrikeResult{}, err
		}
	}
	cell := brokenNode(x, y, node.Target)
	if len(extra) > 0 && extra[0].X == x && extra[0].Y == y {
		// A post may occupy the first roof or bridge cell. Publish its changes together.
		for layer, value := range extra[0].Layers {
			cell.Layers[layer] = value
		}
		extra = extra[1:]
	}
	if !hit.Broken {
		cell = damagedNode(x, y, hit.Remaining, node.Target)
	}
	if err := s.commitChange(ctx, tx, gameID, &cell); err != nil {
		return StrikeResult{}, err
	}

	paid = true
	result := StrikeResult{MainHand: hand, Broken: hit.Broken, Cell: cell, Cells: extra}
	if hit.Broken {
		result.Inventory = bag
	}
	return result, nil
}

func damagedNode(x, y, remaining int, target mapstate.Node) mapstate.Cell {
	text := strconv.Itoa(remaining)
	return mapstate.Cell{
		X:      x,
		Y:      y,
		Layers: map[string]*string{target.DamageLayer(): &text},
	}
}

func brokenNode(x, y int, target mapstate.Node) mapstate.Cell {
	layers := map[string]*string{target.Layer: target.ClearedValue, target.DamageLayer(): nil}
	if target.Layer == mapstate.LayerTorch {
		delete(layers, target.DamageLayer())
	}
	return mapstate.Cell{X: x, Y: y, Layers: layers}
}

func StrikeCost(kind string, power int) (float64, float64) {
	if kind == "torch" {
		return 0, 0
	}
	if power >= 4 {
		return 2, .1
	}
	if power > 1 {
		return 3, .1
	}
	if kind == "stone" {
		return 4, .2
	}
	return 4, .15
}
