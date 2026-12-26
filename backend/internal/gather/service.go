package gather

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"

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
	List(ctx context.Context, gameID string, window mapstate.Window) ([]mapstate.Cell, error)
	ClaimFlora(ctx context.Context, tx pgx.Tx, gameID string, x, y int) (mapstate.FloraClaim, error)
	Hit(ctx context.Context, tx pgx.Tx, gameID string, x, y, maxDurability, damage int, target mapstate.Node) (mapstate.Hit, error)
}

type Bags interface {
	Grant(ctx context.Context, tx pgx.Tx, gameID, playerID, slug string, quantity int) error
	ListTx(ctx context.Context, tx pgx.Tx, gameID, playerID string) ([]inventory.Slot, error)
}

type Games interface {
	Find(ctx context.Context, id string) (game.Game, error)
}

type Presence interface {
	Occupied(gameID string, x, y int) bool
	Position(gameID, playerID string) (x, y float64, ok bool)
}

type Result struct {
	Inventory inventory.Inventory
	Cell      mapstate.Cell
	Cells     []mapstate.Cell // Further map patches committed by the same action.
}

// StrikeResult is one blow. Inventory is set only when Broken is true.
type StrikeResult struct {
	Broken    bool
	Inventory inventory.Inventory
	Cell      mapstate.Cell
	Cells     []mapstate.Cell // Further map patches committed by the same action.
}

type Service struct {
	pool     txBeginner
	cells    Cells
	bags     Bags
	games    Games
	presence Presence
}

func NewService(pool txBeginner, cells Cells, bags Bags, games Games, presence Presence) *Service {
	return &Service{pool: pool, cells: cells, bags: bags, games: games, presence: presence}
}

func (s *Service) List(ctx context.Context, gameID string, window mapstate.Window) ([]mapstate.Cell, error) {
	if _, err := s.games.Find(ctx, gameID); err != nil {
		return nil, err
	}
	cells, err := s.cells.List(ctx, gameID, window)
	if err != nil {
		return nil, err
	}
	if cells == nil {
		cells = []mapstate.Cell{}
	}
	return cells, nil
}

// actionCell checks the player's distance and resolves the base cell before
// opening a transaction. The journal itself must be checked under lock.
func (s *Service) actionCell(ctx context.Context, gameID, playerID string, x, y int) (worldgen.Cell, error) {
	g, err := s.games.Find(ctx, gameID)
	if err != nil {
		return worldgen.Cell{}, err
	}
	pixelX, pixelY, ok := s.presence.Position(gameID, playerID)
	if !ok || !inReach(pixelX, pixelY, x, y) {
		return worldgen.Cell{}, ErrNotInReach
	}
	return worldgen.At(g.GeneratorVersion, g.WorldSeed, x, y)
}

// Gather claims the flora cell and grants one item in a single transaction.
// The cell is locked before the bag so two players cannot deadlock.
// A full bag rolls the claim back and leaves the flower on the map.
func (s *Service) Gather(ctx context.Context, gameID, playerID string, x, y int, kind string) (Result, error) {
	if !mapstate.IsFlower(kind) {
		return Result{}, ErrInvalidKind
	}
	base, err := s.actionCell(ctx, gameID, playerID, x, y)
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
	claim, err := s.cells.ClaimFlora(ctx, tx, gameID, x, y)
	if err != nil {
		return Result{}, err
	}
	if claim.Taken {
		return Result{}, ErrAlreadyTaken
	}
	slug := claim.Held
	if claim.Inserted {
		if base.Flora != kind {
			return Result{}, ErrAlreadyTaken
		}
		slug = base.Flora
	} else if slug == "" {
		return Result{}, fmt.Errorf("claim flora %s %d,%d", gameID, x, y)
	}

	if err := s.bags.Grant(ctx, tx, gameID, playerID, slug, 1); err != nil {
		if errors.Is(err, inventory.ErrBagFull) {
			return Result{}, ErrBagFull
		}
		return Result{}, err
	}

	slots, err := s.bags.ListTx(ctx, tx, gameID, playerID)
	if err != nil {
		return Result{}, err
	}
	if slots == nil {
		slots = []inventory.Slot{}
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, err
	}
	return Result{
		Inventory: inventory.Inventory{Capacity: inventory.Capacity, Slots: slots},
		Cell:      clearedFlora(x, y),
	}, nil
}

func clearedFlora(x, y int) mapstate.Cell {
	return mapstate.Cell{
		X:      x,
		Y:      y,
		Layers: map[string]*string{mapstate.LayerFlora: nil},
	}
}

// Strike spends one bare-hand blow on a destructible node.
// The cell lock inside Hit is taken before the bag lock inside Grant.
// A full bag rolls the blow back and leaves the recorded durability in place.
func (s *Service) Strike(ctx context.Context, gameID, playerID string, x, y int, kind string) (StrikeResult, error) {
	node, ok := breakable(kind)
	if !ok {
		return StrikeResult{}, ErrInvalidKind
	}
	base, err := s.actionCell(ctx, gameID, playerID, x, y)
	if err != nil {
		return StrikeResult{}, err
	}
	node.Target.Generated = (kind == "tree" && base.Tree) || (kind == "stone" && base.Terrain == "stone")
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return StrikeResult{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	structural := mapstate.IsSupport(kind)
	if structural {
		if err := mapstate.LockBuilding(ctx, tx, gameID); err != nil {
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
	hit, err := s.cells.Hit(ctx, tx, gameID, x, y, node.Max, handDamage, node.Target)
	if err != nil {
		return StrikeResult{}, err
	}
	if hit.Gone {
		return StrikeResult{}, ErrAlreadyTaken
	}

	var extra []mapstate.Cell

	if hit.Broken && structural {
		extra, err = mapstate.Collapse(ctx, tx, gameID, x, y, kind)
		if err != nil {
			return StrikeResult{}, err
		}
	}

	var slots []inventory.Slot
	if hit.Broken {
		for _, piece := range node.Loot {
			if err := s.bags.Grant(ctx, tx, gameID, playerID, piece.Slug, piece.Quantity); err != nil {
				if errors.Is(err, inventory.ErrBagFull) {
					return StrikeResult{}, ErrBagFull
				}
				return StrikeResult{}, err
			}
		}
		slots, err = s.bags.ListTx(ctx, tx, gameID, playerID)
		if err != nil {
			return StrikeResult{}, err
		}
		if slots == nil {
			slots = []inventory.Slot{}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return StrikeResult{}, err
	}

	cell := brokenNode(x, y, node.Target)
	if len(extra) > 0 && extra[0].X == x && extra[0].Y == y {
		// A post may occupy the first roof cell. Publish its changes together.
		for layer, value := range extra[0].Layers {
			cell.Layers[layer] = value
		}
		extra = extra[1:]
	}
	if !hit.Broken {
		cell = damagedNode(x, y, hit.Remaining, node.Target)
	}
	result := StrikeResult{Broken: hit.Broken, Cell: cell, Cells: extra}
	if hit.Broken {
		result.Inventory = inventory.Inventory{Capacity: inventory.Capacity, Slots: slots}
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
	return mapstate.Cell{X: x, Y: y, Layers: layers}
}
