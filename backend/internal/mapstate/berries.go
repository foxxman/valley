package mapstate

import (
	"context"
	"time"

	"game/backend/internal/game"
	"game/backend/internal/worldgen"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const EmptyBush = "berry-bush"
const BerryDelay = 3 * 24 * time.Minute // one game hour per active minute

// An unseen bush and a ripe journal entry are both harvestable. A competing
// gather waits on this row and rechecks the predicate after the winner commits.
func PickBerries(ctx context.Context, tx pgx.Tx, id string, x, y int, now time.Duration) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value,ripe_at_ms)
 VALUES($1,$2,$3,'flora',$4,$5)
 ON CONFLICT(game_id,x,y,layer) DO UPDATE
 SET value=excluded.value, ripe_at_ms=excluded.ripe_at_ms
 WHERE map_cells.value='grass-1'`, id, x, y, EmptyBush, (now + BerryDelay).Milliseconds())
	return tag.RowsAffected() == 1, err
}

// RipenFlora commits a bounded batch under one map revision. The index covers
// unloaded chunks too. A failed transaction leaves deadlines in place for retry.
func RipenFlora(ctx context.Context, pool *pgxpool.Pool, g game.Game, now time.Duration) ([]Cell, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.Background())
	rows, err := tx.Query(ctx, `SELECT x,y,ripe_at_ms,coalesce(value,'') FROM map_cells
 WHERE game_id=$1 AND ripe_at_ms <= $2 ORDER BY ripe_at_ms LIMIT 64 FOR UPDATE SKIP LOCKED`, g.ID, now.Milliseconds())
	if err != nil {
		return nil, err
	}
	type due struct {
		x, y     int
		deadline int64
		value    string
	}
	batch, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) {
		var d due
		err := r.Scan(&d.x, &d.y, &d.deadline, &d.value)
		return d, err
	})
	if err != nil || len(batch) == 0 {
		return nil, err
	}
	var cells []Cell
	updates := &pgx.Batch{}
	for _, d := range batch {
		if d.deadline == 0 {
			base, err := worldgen.At(g.GeneratorVersion, g.WorldSeed, d.x, d.y)
			if err != nil {
				return nil, err
			}
			if !Berries(base.Flora, d.x, d.y) {
				updates.Queue("UPDATE map_cells SET ripe_at_ms=NULL WHERE game_id=$1 AND x=$2 AND y=$3 AND layer='flora'", g.ID, d.x, d.y)
				continue
			}
		}
		ripe, next := advance(d.value, d.deadline, now.Milliseconds())
		updates.Queue("UPDATE map_cells SET value=$4,ripe_at_ms=$5 WHERE game_id=$1 AND x=$2 AND y=$3 AND layer='flora'", g.ID, d.x, d.y, ripe, next)
		cells = append(cells, Cell{X: d.x, Y: d.y, Layers: map[string]*string{LayerFlora: &ripe}})
	}
	if err := tx.SendBatch(ctx, updates).Close(); err != nil {
		return nil, err
	}
	if len(cells) == 0 {
		return nil, tx.Commit(ctx)
	}
	if err := Commit(ctx, tx, g.ID, &cells[0]); err != nil {
		return nil, err
	}
	return cells, nil
}
