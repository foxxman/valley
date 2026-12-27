package mapstate

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrRegionLockRequired = errors.New("final strike requires region locks")

var ErrChestNotEmpty = errors.New("chest not empty")

// Hit is one durability change for a destructible cell.
// Gone means the node was already removed.
// Broken means this hit wrote the clear layer and emptied durability.
type Hit struct {
	Remaining int
	Broken    bool
	Gone      bool
}

// Node identifies a breakable object on one layer. A journal row replaces
// the generator's answer, including a NULL row for an already removed tree.
type Node struct {
	FromBehind   bool
	Layer        string
	Generated    bool
	PresentValue string
	ClearedValue *string
	RegionLocked bool
}

// DamageLayer keeps floor wear independent of anything placed on top.
func (n Node) DamageLayer() string {
	if n.Layer == LayerFloor {
		return LayerFloorDurability
	}
	return LayerDurability
}

// FloraClaim is the result of trying to take the flora layer inside a transaction.
// Inserted means this transaction created the clear row and must validate the seed.
// Held is a flower slug that was already stored and is now cleared; grant Held, not the request.
// Taken means the cell is not a flower anymore.
type FloraClaim struct {
	Inserted bool
	Held     string
	Taken    bool
}

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

type Snapshot struct {
	Revision int64
	Cells    []Cell
}

// Snapshot reads the clock and the selected window from one MVCC snapshot,
// even when the window is empty or a writer commits between the queries.
func (r *Repository) Snapshot(ctx context.Context, gameID string, window Window) (Snapshot, error) {
	var snapshot Snapshot
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, r.pool, opts, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT revision FROM map_revisions WHERE game_id=$1),0)`, gameID).Scan(&snapshot.Revision); err != nil {
			return err
		}
		cells, err := listCells(ctx, tx, gameID, window)
		snapshot.Cells = cells
		return err
	})
	return snapshot, err
}

func listCells(ctx context.Context, tx pgx.Tx, gameID string, window Window) ([]Cell, error) {
	minX, maxX, minY, maxY := window.bounds()
	rows, err := tx.Query(ctx, `
		SELECT x, y, layer, value
		FROM map_cells
		WHERE game_id = $1::uuid AND x >= $2 AND x < $3 AND y >= $4 AND y < $5
		ORDER BY x, y, layer
	`, gameID, minX, maxX, minY, maxY)
	if err != nil {
		return nil, fmt.Errorf("list map cells: %w", err)
	}
	defer rows.Close()

	found := []cellRow{}
	for rows.Next() {
		var row cellRow
		if err := rows.Scan(&row.X, &row.Y, &row.Layer, &row.Value); err != nil {
			return nil, fmt.Errorf("list map cells: %w", err)
		}
		found = append(found, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list map cells: %w", err)
	}
	return groupRows(found), nil
}

// ClaimFlora runs inside the caller's transaction.
// The INSERT is the mutex: ON CONFLICT DO NOTHING waits on the in-progress
// unique index row, then either inserts (the other transaction rolled back)
// or conflicts (the other transaction committed).
func (r *Repository) ClaimFlora(ctx context.Context, tx pgx.Tx, gameID string, x, y int) (FloraClaim, error) {
	var id string
	err := tx.QueryRow(ctx, `
		INSERT INTO map_cells (game_id, x, y, layer, value)
		VALUES ($1::uuid, $2, $3, $4, NULL)
		ON CONFLICT (game_id, x, y, layer) DO NOTHING
		RETURNING game_id::text
	`, gameID, x, y, LayerFlora).Scan(&id)
	if err == nil {
		return FloraClaim{Inserted: true}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return FloraClaim{}, fmt.Errorf("claim flora: %w", err)
	}

	var value *string
	err = tx.QueryRow(ctx, `
		SELECT value
		FROM map_cells
		WHERE game_id = $1::uuid AND x = $2 AND y = $3 AND layer = $4
		FOR UPDATE
	`, gameID, x, y, LayerFlora).Scan(&value)
	if err != nil {
		return FloraClaim{}, fmt.Errorf("lock flora: %w", err)
	}
	if value != nil && IsFlower(*value) {
		slug := *value
		if _, err := tx.Exec(ctx, `
			UPDATE map_cells
			SET value = NULL
			WHERE game_id = $1::uuid AND x = $2 AND y = $3 AND layer = $4
		`, gameID, x, y, LayerFlora); err != nil {
			return FloraClaim{}, fmt.Errorf("clear flora: %w", err)
		}
		return FloraClaim{Held: slug}, nil
	}
	return FloraClaim{Taken: true}, nil
}

// Hit applies damage inside the caller's transaction.
// An advisory lock covers the first blow, when neither row exists yet and
// FOR UPDATE would lock nothing. Callers lock the bag only after this returns.
func (r *Repository) Hit(ctx context.Context, tx pgx.Tx, gameID string, x, y, maxDurability, damage int, node Node) (Hit, error) {
	if maxDurability < 1 || damage < 1 || node.Layer == "" {
		return Hit{}, fmt.Errorf("hit durability %d damage %d layer %q", maxDurability, damage, node.Layer)
	}
	if err := lockCell(ctx, tx, gameID, x, y); err != nil {
		return Hit{}, fmt.Errorf("lock cell: %w", err)
	}

	rows, err := tx.Query(ctx, `
		SELECT layer, value
		FROM map_cells
		WHERE game_id = $1::uuid AND x = $2 AND y = $3
			AND layer IN ($4, $5, $6, 'torch')
		FOR UPDATE
	`, gameID, x, y, node.Layer, node.DamageLayer(), LayerFeature)
	if err != nil {
		return Hit{}, fmt.Errorf("lock node: %w", err)
	}
	defer rows.Close()

	present := node.Generated
	var durability *string
	var durabilitySeen bool
	for rows.Next() {
		var layer string
		var value *string
		if err := rows.Scan(&layer, &value); err != nil {
			return Hit{}, fmt.Errorf("lock node: %w", err)
		}
		if node.FromBehind && layer == LayerFeature && value != nil {
			return Hit{Gone: true}, nil
		}
		if layer == LayerTorch && value != nil && node.Layer != LayerTorch {
			return Hit{Gone: true}, nil
		}
		if layer == node.Layer {
			present = value != nil && *value == node.PresentValue
		}
		if node.Layer == LayerFloor && layer == LayerFeature && value != nil {
			return Hit{Gone: true}, nil
		}
		if layer == node.DamageLayer() {
			durability = value
			durabilitySeen = true
		}
	}
	if err := rows.Err(); err != nil {
		return Hit{}, fmt.Errorf("lock node: %w", err)
	}
	if !present {
		return Hit{Gone: true}, nil
	}
	// A torch has no durability of its own and never touches its support's wear.
	if node.Layer == LayerTorch {
		err := upsertCell(ctx, tx, gameID, x, y, LayerTorch, nil)
		return Hit{Broken: err == nil}, err
	}
	// Transfers take the same feature row lock. Read contents after acquiring it.
	if node.Layer == LayerFeature && node.PresentValue == "chest" {
		var occupied bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM chest_slots
			WHERE game_id=$1 AND x=$2 AND y=$3)`, gameID, x, y).Scan(&occupied); err != nil {
			return Hit{}, err
		}
		if occupied {
			return Hit{}, ErrChestNotEmpty
		}
	}
	// A new construction can reuse a cell with a cleared damage row.
	if durabilitySeen && durability == nil && node.Layer != LayerFeature && node.Layer != LayerFloor {
		return Hit{Gone: true}, nil
	}

	current := maxDurability
	if durabilitySeen && durability != nil {
		parsed, err := strconv.Atoi(*durability)
		if err != nil || parsed < 1 {
			return Hit{}, fmt.Errorf("durability %q at %d,%d", *durability, x, y)
		}
		current = parsed
	}
	next := current - damage
	if next > 0 {
		text := strconv.Itoa(next)
		if err := upsertCell(ctx, tx, gameID, x, y, node.DamageLayer(), &text); err != nil {
			return Hit{}, err
		}
		return Hit{Remaining: next}, nil
	}
	// Never upgrade a shared chunk lock in place. Two simultaneous final
	// hits would otherwise wait on each other's shared locks.
	if (IsSupport(node.PresentValue) || IsBridgePart(node.PresentValue)) && !node.RegionLocked {
		return Hit{}, ErrRegionLockRequired
	}
	if err := upsertCell(ctx, tx, gameID, x, y, node.Layer, node.ClearedValue); err != nil {
		return Hit{}, err
	}
	if err := upsertCell(ctx, tx, gameID, x, y, node.DamageLayer(), nil); err != nil {
		return Hit{}, err
	}
	return Hit{Broken: true}, nil
}

func upsertCell(ctx context.Context, tx pgx.Tx, gameID string, x, y int, layer string, value *string) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO map_cells (game_id, x, y, layer, value)
		VALUES ($1::uuid, $2, $3, $4, $5)
		ON CONFLICT (game_id, x, y, layer) DO UPDATE SET value = EXCLUDED.value
	`, gameID, x, y, layer, value); err != nil {
		return fmt.Errorf("upsert %s: %w", layer, err)
	}
	return nil
}
