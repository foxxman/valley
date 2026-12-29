package gather

import (
	"context"
	"errors"
	"time"

	"game/backend/internal/game"
	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"
	"game/backend/internal/worldgen"
	"github.com/jackc/pgx/v5"
)

const HandThreshTime = 5 * time.Second
const HitsPerSheaf = 3

func ThreshCost(kind string) (float64, float64) {
	switch kind {
	case "hand-thresh":
		return 6, .3
	case "yard-hit":
		return 2, .1
	}
	return 0, 0
}
func (s *Service) yardTime(id string) (time.Duration, error) {
	if s.Elapsed == nil {
		return 0, nil
	}
	now := s.Elapsed(id)
	if now < 0 {
		return 0, ErrNotInReach
	}
	return now, nil
}

func (s *Service) placeYard(ctx context.Context, g game.Game, uid string, x, y, slot int, slug string) (Result, error) {
	var out Result
	b := mapstate.Batch{X: x, Y: y, Kind: slug}
	limit := 1
	if slug == "wheat-sheaf" {
		b.Kind = mapstate.Stook
		limit = 6
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(context.Background())
	if err = mapstate.LockYard(ctx, tx, g.ID, x, y); err != nil {
		return out, err
	}
	for _, c := range b.Cells() {
		if err = s.checkPlacementPath(ctx, tx, g.ID, uid, c.X, c.Y); err != nil {
			return out, err
		}
		base, err := worldgen.MeadowAt(g.GeneratorVersion, g.WorldSeed, c.X, c.Y)
		if err != nil {
			return out, err
		}
		placed, err := mapstate.PlaceFeature(ctx, tx, g.ID, c.X, c.Y, b.Kind, base)
		if err != nil {
			return out, err
		}
		if !placed {
			return out, ErrBlocked
		}
	}
	n, err := inventory.TakeBatch(ctx, tx, g.ID, uid, slug, slot, limit)
	if err != nil {
		return out, err
	}
	if n == 0 {
		return out, ErrMissingItem
	}
	if b.Kind == mapstate.Stook {
		now, err := s.yardTime(g.ID)
		if err != nil {
			return out, err
		}
		b.Count, b.Due = n, (now + 8*time.Minute).Milliseconds()
	}
	return s.saveYard(ctx, tx, g.ID, uid, uid, b, false, true)
}

func (s *Service) grantProduct(ctx context.Context, tx pgx.Tx, id, uid, slug string, n int) error {
	err := s.bags.Grant(ctx, tx, id, uid, slug, n)
	if errors.Is(err, inventory.ErrBagFull) {
		return ErrBagFull
	}
	return err
}

func (s *Service) products(ctx context.Context, tx pgx.Tx, id, uid string, grain, straw int) error {
	if err := s.grantProduct(ctx, tx, id, uid, "wheat-grain", grain); err != nil {
		return err
	}
	return s.grantProduct(ctx, tx, id, uid, "straw", straw)
}

func (s *Service) workYard(ctx context.Context, id, uid string, x, y int, kind string) (Result, error) {
	var out Result
	px, py, ok := s.presence.Position(id, uid)
	if !ok || !inReach(px, py, x, y) {
		return out, ErrNotInReach
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(context.Background())
	if err = inventory.LockHand(ctx, tx, id, uid); err != nil {
		return out, err
	}
	if err = mapstate.LockYard(ctx, tx, id, x, y); err != nil {
		return out, err
	}
	if px, py, ok = s.presence.Position(id, uid); !ok || !inReach(px, py, x, y) {
		return out, ErrNotInReach
	}
	b, owner, err := mapstate.ReadBatch(ctx, tx, id, x, y)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrAlreadyTaken
	}
	if err != nil {
		return out, err
	}
	if s.PersonalFields && uid != owner {
		return out, ErrBlocked
	}
	for _, c := range b.Cells() {
		clear, err := mapstate.Exposed(ctx, tx, id, c.X, c.Y)
		if err != nil {
			return out, err
		}
		if !clear {
			return out, ErrBlocked
		}
	}
	now, err := s.yardTime(id)
	if err != nil {
		return out, err
	}
	remove := false
	switch kind {
	case "yard-load":
		if b.Count != 0 || b.Done != 0 {
			return out, ErrBlocked
		}
		slug, limit := "dry-sheaf", 10
		if b.Kind == mapstate.Rack {
			slug, limit = "wheat-sheaf", 20
			b.Due = (now + 4*time.Minute).Milliseconds()
		} else if b.Kind != mapstate.Thresher {
			return out, ErrInvalidKind
		}
		b.Count, err = inventory.TakeBatch(ctx, tx, id, uid, slug, -1, limit)
		if err == nil && b.Count == 0 {
			return out, ErrMissingItem
		}
	case "yard-hit":
		if b.Kind != mapstate.Thresher || b.Count == 0 {
			return out, ErrBlocked
		}
		hand, e := inventory.Hand(ctx, tx, id, uid)
		if e != nil {
			return out, e
		}
		if hand != "flail" {
			return out, ErrInvalidKind
		}
		b.Hits++
		if b.Hits == HitsPerSheaf {
			b.Count--
			b.Done++
			b.Hits = 0
		}
	case "yard-take", "yard-cancel":
		if b.Kind == mapstate.Thresher {
			if kind != "yard-take" || b.Done == 0 {
				return out, ErrBlocked
			}
			err = s.products(ctx, tx, id, uid, b.Done*5, b.Done*2)
			b.Done = 0
		} else {
			if b.Count == 0 || b.Due == 0 {
				return out, ErrBlocked
			}
			slug := "dry-sheaf"
			if now.Milliseconds() < b.Due {
				if kind != "yard-cancel" {
					return out, ErrBlocked
				}
				slug = "wheat-sheaf"
			}
			err = s.grantProduct(ctx, tx, id, uid, slug, b.Count)
			b.Count, b.Due = 0, 0
			remove = b.Kind == mapstate.Stook
		}
	case "yard-remove":
		if b.Count > 0 || b.Done > 0 || b.Kind == mapstate.Stook {
			return out, ErrBlocked
		}
		err = s.grantProduct(ctx, tx, id, uid, b.Kind, 1)
		remove = true
	default:
		return out, ErrInvalidKind
	}
	if err != nil {
		return out, err
	}
	return s.saveYard(ctx, tx, id, uid, owner, b, remove, remove)
}

func (s *Service) saveYard(ctx context.Context, tx pgx.Tx, id, uid, owner string, b mapstate.Batch, remove, shapeChanged bool) (Result, error) {
	var out Result
	cells, err := mapstate.WriteBatch(ctx, tx, id, owner, b, remove)
	if err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1),hashtext($2))", id, uid); err != nil {
		return out, err
	}
	out.Inventory, err = s.bags.Changed(ctx, tx, id, uid)
	if err != nil {
		return out, err
	}
	out.Cell, out.Cells = cells[0], cells[1:]
	commit := func() error { return mapstate.Commit(ctx, tx, id, &out.Cell) }
	// Reserve every blocking cell until a single commit succeeds. An inner
	// conflict releases the outer reservations and rolls back the entire bag.
	if shapeChanged && b.Kind != mapstate.Thresher {
		for _, c := range cells {
			next := commit
			commit = func() error {
				ok, err := s.presence.CommitPassability(id, c.X, c.Y, !remove, next)
				if err != nil {
					return err
				}
				if !ok {
					return ErrBlocked
				}
				return nil
			}
		}
	}
	err = commit()
	return out, err
}

// Human work waits outside a transaction. The simulation waits in its own
// clock before queuing the same exchange, never sleeping on the world worker.
func (s *Service) handThresh(ctx context.Context, id, uid string, x, y int) (Result, error) {
	var out Result
	here := func() bool {
		px, py, ok := s.presence.Position(id, uid)
		return ok && tileOf(px) == x && tileOf(py) == y
	}
	if !here() {
		return out, ErrNotInReach
	}
	if !s.PersonalFields {
		timer := time.NewTimer(HandThreshTime)
		defer timer.Stop()
		check := time.NewTicker(250 * time.Millisecond)
		defer check.Stop()
	waiting:
		for {
			select {
			case <-ctx.Done():
				return out, ctx.Err()
			case <-timer.C:
				break waiting
			case <-check.C:
				if !here() {
					return out, ErrNotInReach
				}
			}
		}
		if !here() {
			return out, ErrNotInReach
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(context.Background())
	n, err := inventory.TakeBatch(ctx, tx, id, uid, "dry-sheaf", -1, 1)
	if err != nil {
		return out, err
	}
	if n != 1 {
		return out, ErrMissingItem
	}
	if err = s.products(ctx, tx, id, uid, 3, 1); err != nil {
		return out, err
	}
	out.Inventory, err = s.bags.Changed(ctx, tx, id, uid)
	if err != nil {
		return out, err
	}
	err = tx.Commit(ctx)
	return out, err
}
