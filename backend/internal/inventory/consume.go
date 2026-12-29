package inventory

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ConsumeOne never substitutes another stack for the selected slot.
func ConsumeOne(ctx context.Context, tx pgx.Tx, gameID, playerID string, slot int, slug string) (bool, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1), hashtext($2))`, gameID, playerID); err != nil {
		return false, err
	}
	var quantity int
	err := tx.QueryRow(ctx, `SELECT s.quantity FROM inventory_slots s JOIN items i ON s.item_id=i.id
 WHERE s.game_id=$1 AND s.player_id=$2 AND s.slot_index=$3 AND i.slug=$4 FOR UPDATE OF s`, gameID, playerID, slot, slug).Scan(&quantity)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	query := `DELETE FROM inventory_slots WHERE game_id=$1 AND player_id=$2 AND slot_index=$3`
	if quantity > 1 {
		query = `UPDATE inventory_slots SET quantity=quantity-1 WHERE game_id=$1 AND player_id=$2 AND slot_index=$3`
	}
	tag, err := tx.Exec(ctx, query, gameID, playerID, slot)
	return tag.RowsAffected() == 1, err
}

// ConsumeStack spends the selected stack first, then matching stacks in slot
// order. A stale selection or insufficient total leaves the entire bag intact.
func ConsumeStack(ctx context.Context, tx pgx.Tx, gameID, playerID string, slot int, slug string, quantity int) (bool, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1), hashtext($2))`, gameID, playerID); err != nil {
		return false, err
	}
	before, err := listSlots(ctx, tx, gameID, playerID, true)
	if err != nil {
		return false, err
	}
	after, ok := planConsumeStack(before, slot, slug, quantity)
	if !ok {
		return false, nil
	}
	err = applyExchange(ctx, tx, gameID, playerID, before, after)
	return err == nil, err
}

func planConsumeStack(slots []Slot, selected int, slug string, quantity int) ([]Slot, bool) {
	if quantity < 1 {
		return nil, false
	}
	selectedTake := 0
	for _, slot := range slots {
		if slot.Index == selected && slot.Item.Slug == slug {
			selectedTake = min(slot.Quantity, quantity)
			break
		}
	}
	if selectedTake == 0 {
		return nil, false
	}
	remaining := quantity - selectedTake
	next := make([]Slot, 0, len(slots))
	for _, slot := range slots {
		if slot.Index == selected {
			slot.Quantity -= selectedTake
		} else if slot.Item.Slug == slug {
			take := min(remaining, slot.Quantity)
			slot.Quantity -= take
			remaining -= take
		}
		if slot.Quantity > 0 {
			next = append(next, slot)
		}
	}
	return next, remaining == 0
}

// TakeBatch uses the selected stack first, or the first matching stack for
// a station command. Keep the bag lock through the map commit.
func TakeBatch(ctx context.Context, tx pgx.Tx, id, uid, slug string, slot, limit int) (int, error) {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1),hashtext($2))", id, uid); err != nil {
		return 0, err
	}
	slots, err := listSlots(ctx, tx, id, uid, true)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, s := range slots {
		if s.Item.Slug == slug {
			total += s.Quantity
			if slot < 0 {
				slot = s.Index
			}
		}
	}
	n := min(total, limit)
	if n < 1 {
		return 0, nil
	}
	next, ok := planConsumeStack(slots, slot, slug, n)
	if !ok {
		return 0, nil
	}
	return n, applyExchange(ctx, tx, id, uid, slots, next)
}
