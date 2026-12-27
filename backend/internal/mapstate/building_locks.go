package mapstate

import (
	"context"
	"fmt"

	"game/backend/internal/worldgen"

	"github.com/jackc/pgx/v5"
)

// The far wall of a room can be roomSpan+1 tiles from a broken support.
const roofRadius = roomSpan + 1

func chunkIndex(v int) int {
	q := v / worldgen.ChunkSize
	if v%worldgen.ChunkSize < 0 {
		q--
	}
	return q
}

// CellLockLess orders multi-chest transfers by chunk before ordering rows.
// This matches the order in which a collapse acquires its region locks.
func CellLockLess(ax, ay, bx, by int) bool {
	if a, b := chunkIndex(ax), chunkIndex(bx); a != b {
		return a < b
	}
	if a, b := chunkIndex(ay), chunkIndex(by); a != b {
		return a < b
	}
	return ax < bx || ax == bx && ay < by
}

func chunkKey(cx, cy int) string { return fmt.Sprintf("building:%d,%d", cx, cy) }

// Lock the full read footprint, including absent rows, before cells and bags.
// Always visit signed chunk coordinates in lexicographic order. unnest reads
// the prepared keys in array order, so this costs one round trip per region.
func lockRegion(ctx context.Context, tx pgx.Tx, gameID string, x, y, radius int) error {
	var keys []string
	for cx := chunkIndex(x - radius); cx <= chunkIndex(x+radius); cx++ {
		for cy := chunkIndex(y - radius); cy <= chunkIndex(y+radius); cy++ {
			keys = append(keys, chunkKey(cx, cy))
		}
	}
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1),hashtext(k)) FROM unnest($2::text[]) AS locks(k)`, gameID, keys)
	return err
}

func LockStrike(ctx context.Context, tx pgx.Tx, gameID string, x, y int, kind string) error {
	if IsBridgePart(kind) {
		return lockRegion(ctx, tx, gameID, x, y, bridgeRadius)
	}
	return LockBuilding(ctx, tx, gameID, x, y)
}

func LockBuilding(ctx context.Context, tx pgx.Tx, gameID string, x, y int) error {
	return lockRegion(ctx, tx, gameID, x, y, roofRadius)
}

func lockPlacement(ctx context.Context, tx pgx.Tx, gameID string, x, y int) error {
	return lockRegion(ctx, tx, gameID, x, y, 2)
}
