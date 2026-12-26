package inventory

import (
	"context"
	"errors"
	"sort"

	"game/backend/internal/mapstate"

	"github.com/jackc/pgx/v5"
)

var (
	ErrChestMissing = errors.New("chest missing")
	ErrSlotChanged  = errors.New("source slot changed")
)

type Chest struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Nil denotes the authenticated player's bag. No player ID comes from the request.
type Transfer struct {
	From, To                 *Chest
	Slot, Quantity, Expected int
	ItemID                   string
}

// Lock the feature itself, even for empty chests. All writers acquire these
// locks in coordinate order before touching the personal bag.
func LockChests(ctx context.Context, tx pgx.Tx, gameID string, chests ...*Chest) error {
	sort.Slice(chests, func(i, j int) bool {
		a, b := chests[i], chests[j]
		if a == nil || b == nil {
			return a != nil
		}
		return mapstate.CellLockLess(a.X, a.Y, b.X, b.Y)
	})
	for _, c := range chests {
		if c == nil {
			continue
		}
		clear, err := mapstate.Exposed(ctx, tx, gameID, c.X, c.Y)
		if err != nil {
			return err
		}
		if !clear {
			return ErrChestMissing
		}
		var ok bool
		err = tx.QueryRow(ctx, `SELECT TRUE FROM map_cells WHERE game_id=$1 AND x=$2 AND y=$3
    AND layer='feature' AND value='chest' FOR UPDATE`, gameID, c.X, c.Y).Scan(&ok)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrChestMissing
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func ChestSlots(ctx context.Context, tx pgx.Tx, gameID string, c Chest) ([]Slot, error) {
	rows, err := tx.Query(ctx, `SELECT s.slot_index,s.quantity,i.id::text,i.slug,i.name,i.icon_key,i.description,i.max_stack
 FROM chest_slots s JOIN items i ON i.id=s.item_id
 WHERE s.game_id=$1 AND s.x=$2 AND s.y=$3 ORDER BY s.slot_index`, gameID, c.X, c.Y)
	if err != nil {
		return nil, err
	}
	return scanSlots(rows)
}

func planTransfer(src, dst []Slot, move Transfer) ([]Slot, []Slot, error) {
	for i, slot := range src {
		if slot.Index != move.Slot {
			continue
		}
		if slot.Item.ID != move.ItemID || slot.Quantity != move.Expected || move.Quantity < 1 || move.Quantity > slot.Quantity {
			return nil, nil, ErrSlotChanged
		}
		next, err := planExchange(dst, nil, slot.Item, move.Quantity)
		if err != nil {
			return nil, nil, err
		}
		rest := append([]Slot(nil), src...)
		rest[i].Quantity -= move.Quantity
		if rest[i].Quantity == 0 {
			rest = append(rest[:i], rest[i+1:]...)
		}
		return rest, next, nil
	}
	return nil, nil, ErrSlotChanged
}

// Move acquires the same bag lock as crafting, gathering and placement.
// The entire transfer succeeds or the transaction is rolled back.
func Move(ctx context.Context, tx pgx.Tx, gameID, playerID string, move Transfer) (Inventory, error) {
	if err := LockChests(ctx, tx, gameID, move.From, move.To); err != nil {
		return Inventory{}, err
	}
	if move.From == nil || move.To == nil {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1),hashtext($2))`, gameID, playerID); err != nil {
			return Inventory{}, err
		}
	}
	read := func(c *Chest) ([]Slot, error) {
		if c == nil {
			return listSlots(ctx, tx, gameID, playerID, true)
		}
		return ChestSlots(ctx, tx, gameID, *c)
	}
	src, err := read(move.From)
	if err != nil {
		return Inventory{}, err
	}
	dst, err := read(move.To)
	if err != nil {
		return Inventory{}, err
	}
	rest, next, err := planTransfer(src, dst, move)
	if err != nil {
		return Inventory{}, err
	}
	var bag Inventory
	save := func(c *Chest, before, after []Slot) error {
		if c == nil {
			if err := applyExchange(ctx, tx, gameID, playerID, before, after); err != nil {
				return err
			}
			var err error
			bag, err = versionedBag(ctx, tx, gameID, playerID, after)
			return err
		}
		return saveChest(ctx, tx, gameID, *c, before, after)
	}
	if err := save(move.From, src, rest); err != nil {
		return Inventory{}, err
	}
	if err := save(move.To, dst, next); err != nil {
		return Inventory{}, err
	}
	return bag, nil
}

func saveChest(ctx context.Context, tx pgx.Tx, gameID string, c Chest, before, after []Slot) error {
	prev := make(map[int]Slot, len(before))
	for _, s := range before {
		prev[s.Index] = s
	}
	for _, s := range after {
		old := prev[s.Index]
		delete(prev, s.Index)
		if old == s {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO chest_slots(game_id,x,y,slot_index,item_id,quantity)
   VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (game_id,x,y,slot_index)
   DO UPDATE SET item_id=EXCLUDED.item_id,quantity=EXCLUDED.quantity`, gameID, c.X, c.Y, s.Index, s.Item.ID, s.Quantity); err != nil {
			return err
		}
	}
	for index := range prev {
		if _, err := tx.Exec(ctx, `DELETE FROM chest_slots WHERE game_id=$1 AND x=$2 AND y=$3 AND slot_index=$4`, gameID, c.X, c.Y, index); err != nil {
			return err
		}
	}
	return nil
}
