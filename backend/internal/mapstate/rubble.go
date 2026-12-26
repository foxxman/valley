package mapstate

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// LockRubble serializes pickups with collapses before locking a player's bag.
func LockRubble(ctx context.Context, tx pgx.Tx, gameID string, x, y int) (int, error) {
	if err := lockRegion(ctx, tx, gameID, x, y, 0); err != nil {
		return 0, err
	}
	if err := lockCell(ctx, tx, gameID, x, y); err != nil {
		return 0, err
	}
	var value string
	err := tx.QueryRow(ctx, `SELECT value FROM map_cells
		WHERE game_id=$1 AND x=$2 AND y=$3 AND layer=$4 AND value IS NOT NULL FOR UPDATE`,
		gameID, x, y, LayerRubble).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	tiles, err := strconv.Atoi(value)
	if err != nil || tiles < 1 {
		return 0, fmt.Errorf("invalid rubble count at %d,%d", x, y)
	}
	return tiles, nil
}

// SaveRubble returns the exact journal delta, including the explicit clear.
func SaveRubble(ctx context.Context, tx pgx.Tx, gameID string, x, y, remaining int) (Cell, error) {
	var value *string
	if remaining > 0 {
		count := strconv.Itoa(remaining)
		value = &count
	}
	if err := upsertCell(ctx, tx, gameID, x, y, LayerRubble, value); err != nil {
		return Cell{}, err
	}
	return Cell{X: x, Y: y, Layers: map[string]*string{LayerRubble: value}}, nil
}

// Exposed holds a shared lock until the caller finishes using the object.
// Other users can proceed concurrently, but a collapse cannot bury it mid-action.
func Exposed(ctx context.Context, tx pgx.Tx, gameID string, x, y int) (bool, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared(hashtext($1), hashtext($2))`, gameID, chunkKey(chunkIndex(x), chunkIndex(y))); err != nil {
		return false, err
	}
	var clear bool
	err := tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM map_cells WHERE game_id=$1 AND x=$2 AND y=$3 AND layer='rubble' AND value IS NOT NULL)`, gameID, x, y).Scan(&clear)
	return clear, err
}
