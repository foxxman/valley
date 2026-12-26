package inventory

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// List reads slots and their revision from the same MVCC snapshot, including
// empty and pre-migration bags. No writer has to wait for a snapshot reader.
func (r *Repository) List(ctx context.Context, gameID, playerID string) (Inventory, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Inventory{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	version, err := bagVersion(ctx, tx, gameID, playerID)
	if err != nil {
		return Inventory{}, err
	}
	slots, err := listSlots(ctx, tx, gameID, playerID, false)
	if err != nil {
		return Inventory{}, err
	}
	hand, err := Hand(ctx, tx, gameID, playerID)
	if err != nil {
		return Inventory{}, err
	}
	return Inventory{MainHand: hand, Capacity: Capacity, Slots: slots, BagVersion: version}, tx.Commit(ctx)
}

// Changed completes one bag mutation while its advisory lock is still held.
// The version increments once per operation, regardless of the stack count.
func (r *Repository) Changed(ctx context.Context, tx pgx.Tx, gameID, playerID string) (Inventory, error) {
	slots, err := listSlots(ctx, tx, gameID, playerID, false)
	if err != nil {
		return Inventory{}, err
	}
	return versionedBag(ctx, tx, gameID, playerID, slots)
}

func versionedBag(ctx context.Context, tx pgx.Tx, gameID, playerID string, slots []Slot) (Inventory, error) {
	var version int64
	err := tx.QueryRow(ctx, `INSERT INTO inventory_versions(game_id,player_id,revision) VALUES ($1,$2,1)
 ON CONFLICT (game_id,player_id) DO UPDATE SET revision=inventory_versions.revision+1 RETURNING revision`, gameID, playerID).Scan(&version)
	if err != nil {
		return Inventory{}, err
	}
	hand, err := Hand(ctx, tx, gameID, playerID)
	if err != nil {
		return Inventory{}, err
	}
	return Inventory{MainHand: hand, Capacity: Capacity, Slots: slots, BagVersion: version}, nil
}

func bagVersion(ctx context.Context, tx pgx.Tx, gameID, playerID string) (int64, error) {
	var version int64
	err := tx.QueryRow(ctx, `SELECT coalesce((SELECT revision FROM inventory_versions WHERE game_id=$1 AND player_id=$2),0)`, gameID, playerID).Scan(&version)
	return version, err
}
