package gather

import (
	"context"
	"errors"
	"time"

	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"
	"github.com/jackc/pgx/v5"
)

func fieldAction(kind string) bool {
	switch kind {
	case "wild-wheat", "till", "sow", "uproot", "reap", "clear-stubble", "restore":
		return true
	}
	return false
}

func (s *Service) farm(ctx context.Context, id, uid string, x, y int, kind string) (Result, error) {
	var out Result
	g, err := s.games.Find(ctx, id)
	if err != nil {
		return out, err
	}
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
	hand, err := inventory.Hand(ctx, tx, id, uid)
	if err != nil {
		return out, err
	}
	p, err := mapstate.ReadPlot(ctx, tx, g, x, y)
	if err != nil {
		return out, err
	}
	if !p.Free || s.PersonalFields && mapstate.Field(p.Flora) && p.Farmer != uid {
		return out, ErrBlocked
	}
	var now time.Duration
	if s.Elapsed != nil {
		now = s.Elapsed(id)
		if now < 0 {
			return out, ErrNotInReach
		}
	}
	crop := mapstate.Wheat
	hoe := hand == "wood-hoe" || hand == "stone-hoe"
	next, owner, hits := p.Flora, p.Farmer, 0
	var deadline any
	var loot string
	quantity := 1
	switch kind {
	case "wild-wheat":
		if p.Flora != crop.Wild {
			return out, ErrAlreadyTaken
		}
		next, loot = crop.Picked, crop.Seed
		quantity += int((g.WorldSeed ^ int64(x) ^ int64(y)) & 1)
		deadline = (now + crop.Regrowth).Milliseconds()
	case "till", "clear-stubble":
		if !hoe {
			return out, ErrInvalidKind
		}
		need := 2
		if kind == "till" {
			if !p.Clear || p.Flora != "" {
				return out, ErrBlocked
			}
			need = 3
		} else if p.Flora != "stubble" {
			return out, ErrAlreadyTaken
		}
		if hand == "wood-hoe" && p.Hits+1 < need {
			hits = p.Hits + 1
		} else {
			next, owner = "tilled", uid
		}
	case "restore":
		if p.Flora != "tilled" || hand != "stone-shovel" {
			return out, ErrBlocked
		}
		next, owner = "", ""
	case "sow":
		if !p.Clear || p.Flora != "tilled" {
			return out, ErrBlocked
		}
		var slot int
		err = tx.QueryRow(ctx, `SELECT slot_index FROM inventory_slots s JOIN items i ON i.id=s.item_id
   WHERE s.game_id=$1 AND s.player_id=$2 AND i.slug=$3 ORDER BY slot_index LIMIT 1`, id, uid, crop.Seed).Scan(&slot)
		if errors.Is(err, pgx.ErrNoRows) {
			return out, ErrMissingItem
		}
		if err != nil {
			return out, err
		}
		paid, err := inventory.ConsumeOne(ctx, tx, id, uid, slot, crop.Seed)
		if err != nil {
			return out, err
		}
		if !paid {
			return out, ErrMissingItem
		}
		next, owner = crop.Phases[0].Name, uid
		deadline = (now + crop.Phases[0].Duration).Milliseconds()
	case "uproot":
		if !hoe || !immature(crop, p.Flora) {
			return out, ErrBlocked
		}
		next = "tilled"
	case "reap":
		if p.Flora != crop.Phases[len(crop.Phases)-1].Name {
			return out, ErrAlreadyTaken
		}
		if hand != "stone-sickle" && p.Hits < 2 {
			hits = p.Hits + 1
		} else {
			next, loot = "stubble", crop.Harvest
		}
	default:
		return out, ErrInvalidKind
	}
	if loot != "" {
		if err = s.bags.Grant(ctx, tx, id, uid, loot, quantity); errors.Is(err, inventory.ErrBagFull) {
			return out, ErrBagFull
		} else if err != nil {
			return out, err
		}
	}
	var value *string
	if next != "" {
		value = &next
	}
	_, err = tx.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value,ripe_at_ms,farmer_id,field_hits)
 VALUES($1,$2,$3,'flora',$4,$5,NULLIF($6,'')::uuid,$7)
 ON CONFLICT(game_id,x,y,layer) DO UPDATE SET value=excluded.value,ripe_at_ms=excluded.ripe_at_ms,
 farmer_id=excluded.farmer_id,field_hits=excluded.field_hits`, id, x, y, value, deadline, owner, hits)
	if err != nil {
		return out, err
	}
	// Also serialize snapshots for tool actions which do not spend or grant items.
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1),hashtext($2))", id, uid); err != nil {
		return out, err
	}
	out.Inventory, err = s.bags.Changed(ctx, tx, id, uid)
	if err != nil {
		return out, err
	}
	out.Cell = mapstate.Cell{X: x, Y: y, Layers: map[string]*string{mapstate.LayerFlora: value}}
	err = mapstate.Commit(ctx, tx, id, &out.Cell)
	return out, err
}

func immature(c mapstate.Crop, value string) bool {
	for _, p := range c.Phases {
		if p.Name == value && p.Duration > 0 {
			return true
		}
	}
	return false
}
