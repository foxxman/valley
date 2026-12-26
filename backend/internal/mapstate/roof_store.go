package mapstate

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// LockBuilding serializes structural edits and salvage in one game. Acquire
// it before any individual cell or bag lock. A room scan also depends on
// absent rows, so individual SELECT FOR UPDATE locks would not suffice.
func LockBuilding(ctx context.Context, tx pgx.Tx, gameID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1), hashtext('building'))`, gameID)
	return err
}

func readRoofPlan(ctx context.Context, tx pgx.Tx, gameID string, at point) (roofPlan, error) {
	// Also include the far edge when starting on a broken boundary wall.
	const radius = roomSpan + 1
	rows, err := tx.Query(ctx, `SELECT x,y,layer,value FROM map_cells
		WHERE game_id=$1 AND x BETWEEN $2 AND $3 AND y BETWEEN $4 AND $5
		AND layer IN ('feature','roof') AND value IS NOT NULL`, gameID,
		at.x-radius, at.x+radius, at.y-radius, at.y+radius)
	if err != nil {
		return roofPlan{}, err
	}
	defer rows.Close()
	r := roofPlan{supports: make(map[point]string), covered: make(map[point]bool)}
	for rows.Next() {
		var p point
		var layer, value string
		if err := rows.Scan(&p.x, &p.y, &layer, &value); err != nil {
			return roofPlan{}, err
		}
		if layer == LayerRoof {
			r.covered[p] = true
		} else if IsSupport(value) {
			r.supports[p] = value
		}
	}
	return r, rows.Err()
}

func roofCoordinates(tiles []point) ([]int32, []int32) {
	xs, ys := make([]int32, len(tiles)), make([]int32, len(tiles))
	for i, p := range tiles {
		xs[i], ys[i] = int32(p.x), int32(p.y)
	}
	return xs, ys
}

// writeRoof uses one statement for the entire connected area. A NULL is a
// persistent clear, as on other map layers. Return patches in BFS order.
func writeRoof(ctx context.Context, tx pgx.Tx, gameID string, tiles []point, value *string) ([]Cell, error) {
	xs, ys := roofCoordinates(tiles)
	changes := make([]Cell, len(tiles))
	for i, p := range tiles {

		changes[i] = Cell{X: p.x, Y: p.y, Layers: map[string]*string{LayerRoof: value}}
	}
	_, err := tx.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value)
		SELECT $1, x,y,'roof',$4 FROM unnest($2::integer[], $3::integer[]) AS t(x,y)
		ON CONFLICT (game_id,x,y,layer) DO UPDATE SET value=excluded.value`, gameID, xs, ys, value)
	if err != nil {
		return nil, err
	}
	return changes, nil
}

// CoverRoom is committed by the caller only after paying for every cell.
func CoverRoom(ctx context.Context, tx pgx.Tx, gameID string, x, y int) ([]Cell, error) {
	if err := LockBuilding(ctx, tx, gameID); err != nil {
		return nil, err
	}
	start := point{x, y}
	r, err := readRoofPlan(ctx, tx, gameID, start)
	if err != nil {
		return nil, err
	}
	tiles, err := r.room(start)
	if err != nil {
		return nil, err
	}
	value := RoofTile
	return writeRoof(ctx, tx, gameID, tiles, &value)
}

// Collapse leaves a separate layer over each fallen tile. Repeated
// collapses add to the existing pile without overwriting buried objects.
func Collapse(ctx context.Context, tx pgx.Tx, gameID string, x, y int, kind string) ([]Cell, error) {
	at := point{x, y}
	r, err := readRoofPlan(ctx, tx, gameID, at)
	if err != nil {
		return nil, err
	}
	tiles := r.fallen(at, kind)
	if len(tiles) == 0 {
		return nil, nil
	}
	cells, err := writeRoof(ctx, tx, gameID, tiles, nil)
	if err != nil {
		return nil, err
	}
	xs, ys := roofCoordinates(tiles)
	rows, err := tx.Query(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value)
 SELECT $1,x,y,'rubble','1' FROM unnest($2::integer[], $3::integer[]) AS t(x,y)
 ON CONFLICT (game_id,x,y,layer) DO UPDATE
 SET value=(coalesce(map_cells.value::bigint,0)+1)::text
 RETURNING x,y,value`, gameID, xs, ys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	piles := make(map[point]string, len(tiles))
	for rows.Next() {
		var p point
		var count string
		if err := rows.Scan(&p.x, &p.y, &count); err != nil {
			return nil, err
		}
		piles[p] = count
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, p := range tiles {
		count := piles[p]
		cells[i].Layers[LayerRubble] = &count
	}
	return cells, nil
}

// RemoveRoof clears only the connected component above the player.
func RemoveRoof(ctx context.Context, tx pgx.Tx, gameID string, x, y int) ([]Cell, error) {
	if err := LockBuilding(ctx, tx, gameID); err != nil {
		return nil, err
	}
	at := point{x, y}
	r, err := readRoofPlan(ctx, tx, gameID, at)
	if err != nil {
		return nil, err
	}
	tiles := r.connectedRoof(at)
	if len(tiles) == 0 {
		return nil, nil
	}
	return writeRoof(ctx, tx, gameID, tiles, nil)
}
