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
