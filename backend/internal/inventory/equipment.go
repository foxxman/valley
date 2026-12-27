package inventory

import (
	"context"
	"errors"

	"game/backend/internal/equipment"
	"github.com/jackc/pgx/v5"
)

var ErrEquipment = errors.New("invalid or stale equipment selection")

// LockHand precedes all map and bag locks. A separate key allows a strike
// to keep its tool through roof collapse without taking the bag lock early.
func LockHand(ctx context.Context, tx pgx.Tx, gameID, playerID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('hand:' || $1::text || ':' || $2::text, 0))`, gameID, playerID)
	return err
}

func Hand(ctx context.Context, tx pgx.Tx, gameID, playerID string) (string, error) {
	var slug string
	err := tx.QueryRow(ctx, `SELECT i.slug FROM player_equipment e JOIN items i ON i.id=e.item_id
 WHERE game_id=$1 AND player_id=$2 AND slot=$3`, gameID, playerID, equipment.MainHand).Scan(&slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return slug, err
}

// Equip swaps the selected slot with the hand, or stows the tool at index -1.
func (r *Repository) Equip(ctx context.Context, gameID, playerID string, index int, version int64) (Inventory, error) {
	if index < -1 || index >= Capacity {
		return Inventory{}, ErrEquipment
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Inventory{}, err
	}
	defer tx.Rollback(ctx)
	if err = LockHand(ctx, tx, gameID, playerID); err != nil {
		return Inventory{}, err
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1),hashtext($2))`, gameID, playerID); err != nil {
		return Inventory{}, err
	}
	current, err := bagVersion(ctx, tx, gameID, playerID)
	if err != nil {
		return Inventory{}, err
	}
	if version != current {
		return Inventory{}, ErrEquipment
	}
	old, err := Hand(ctx, tx, gameID, playerID)
	if err != nil {
		return Inventory{}, err
	}
	if index == -1 {
		if old == "" {
			return Inventory{}, ErrEquipment
		}
		if err = r.Grant(ctx, tx, gameID, playerID, old, 1); err != nil {
			return Inventory{}, err
		}
		_, err = tx.Exec(ctx, `DELETE FROM player_equipment WHERE game_id=$1 AND player_id=$2 AND slot=$3`, gameID, playerID, equipment.MainHand)
	} else {
		var slug, id string
		var quantity int
		err = tx.QueryRow(ctx, `SELECT i.slug,i.id::text,s.quantity FROM inventory_slots s JOIN items i ON s.item_id=i.id
    WHERE s.game_id=$1 AND s.player_id=$2 AND s.slot_index=$3 FOR UPDATE OF s`, gameID, playerID, index).Scan(&slug, &id, &quantity)
		if errors.Is(err, pgx.ErrNoRows) {
			return Inventory{}, ErrEquipment
		}
		if err != nil {
			return Inventory{}, err
		}
		if equipment.Find(slug).Slot != equipment.MainHand {
			return Inventory{}, ErrEquipment
		}
		var used bool
		used, err = ConsumeOne(ctx, tx, gameID, playerID, index, slug)
		if err != nil {
			return Inventory{}, err
		}
		if !used {
			return Inventory{}, ErrEquipment
		}
		if old != "" {
			if quantity == 1 {
				// Swapping a single item preserves the selected slot.
				_, err = tx.Exec(ctx, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
    SELECT $1,$2,$3,id,1 FROM items WHERE slug=$4`, gameID, playerID, index, old)
			} else {
				err = r.Grant(ctx, tx, gameID, playerID, old, 1)
			}
			if err != nil {
				return Inventory{}, err
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO player_equipment(game_id,player_id,slot,item_id) VALUES($1,$2,$3,$4)
    ON CONFLICT(game_id,player_id,slot) DO UPDATE SET item_id=excluded.item_id`, gameID, playerID, equipment.MainHand, id)
	}
	if err != nil {
		return Inventory{}, err
	}
	bag, err := r.Changed(ctx, tx, gameID, playerID)
	if err != nil {
		return Inventory{}, err
	}
	return bag, tx.Commit(ctx)
}
