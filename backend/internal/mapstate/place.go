package mapstate

import (
	"context"
	"fmt"
	"game/backend/internal/worldgen"
	"github.com/jackc/pgx/v5"
)

func lockCell(ctx context.Context, tx pgx.Tx, gameID string, x, y int) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1), hashtext($2))`, gameID, fmt.Sprintf("cell:%d,%d", x, y))
	return err
}

func PlaceFeature(ctx context.Context, tx pgx.Tx, gameID string, x, y int, kind string, base worldgen.Cell) (bool, error) {
	return PlaceFacing(ctx, tx, gameID, x, y, kind, base, y)
}

func PlaceFacing(ctx context.Context, tx pgx.Tx, gameID string, x, y int, kind string, base worldgen.Cell, playerY int) (bool, error) {
	if err := lockPlacement(ctx, tx, gameID, x, y); err != nil {
		return false, err
	}
	if clear, err := Exposed(ctx, tx, gameID, x, y); err != nil || !clear {
		return false, err
	}
	if err := lockCell(ctx, tx, gameID, x, y); err != nil {
		return false, err
	}
	rows, err := tx.Query(ctx, `SELECT layer,value FROM map_cells WHERE game_id=$1 AND x=$2 AND y=$3 FOR UPDATE`, gameID, x, y)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	var feature, floor, torch, mount, boards, yard bool
	for rows.Next() {
		var layer string
		var value *string
		if err := rows.Scan(&layer, &value); err != nil {
			return false, err
		}
		switch layer {
		case BatchLayer:
			yard = value != nil
		case LayerTorch:
			torch = value != nil
		case LayerFeature:
			mount = value != nil && (*value == "window" || *value == "wood-wall" || *value == "wood-wall-v" || *value == "wood-post")
			feature = value != nil
		case LayerFloor:
			floor = value != nil
			boards = floor && (*value == "wood-floor" || *value == "wood-floor-v")
		case LayerRoof:
			// A room may be reinforced, but a new partition would split a live roof.
			if value != nil && boundary(kind) {
				return false, nil
			}
		case LayerTerrain:
			if value != nil {
				base.Terrain = *value
			}
		case LayerTree:
			base.Tree = value != nil
		case LayerFlora:
			base.Flora = ""
			if value != nil {
				base.Flora = *value
			}
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	if yard || kind == Thresher && !boards || kind == Stook && (floor || base.Terrain != "grass") {
		return false, nil
	}
	if kind == Stook && base.Flora == "stubble" {
		base.Flora = ""
	}
	layer := PlacementLayer(kind)
	occupied := (layer == LayerFloor && floor) || (layer == LayerFeature && feature)
	ground := base.Terrain == "grass" || base.Terrain == "stone-shards"
	if torch && (layer == LayerTorch || layer == LayerFeature) {
		return false, nil
	}
	if layer == LayerTorch {
		if feature && (!mount || playerY <= y) {
			return false, nil
		}
	}
	if kind == BridgePost {
		if base.Terrain != "water" || feature || floor {
			return false, nil
		}
		err = upsertCell(ctx, tx, gameID, x, y, layer, &kind)
		return err == nil, err
	}
	if occupied || base.Tree || !ground || (base.Flora != "" && base.Flora != "grass-1" && base.Flora != EmptyBush) {
		return false, nil
	}
	if kind == "wood-door" || kind == "wood-door-v" {
		dx, dy := 1, 0
		if kind == "wood-door-v" {
			dx, dy = 0, 1
		}
		var supported bool
		err = tx.QueryRow(ctx, `SELECT count(*)=2 FROM map_cells
 WHERE game_id=$1 AND layer='feature' AND value IN ('wood-wall','wood-wall-v','window')
 AND (x,y) IN (($2::int,$3::int),($4::int,$5::int))`, gameID, x-dx, y-dy, x+dx, y+dy).Scan(&supported)
		if err != nil || !supported {
			return false, err
		}
	}
	err = upsertCell(ctx, tx, gameID, x, y, layer, &kind)
	return err == nil, err
}

func PlacementLayer(kind string) string {
	if kind == "torch" {
		return LayerTorch
	}
	if kind == "rug" || kind == "wood-floor" || kind == "wood-floor-v" {
		return LayerFloor
	}
	return LayerFeature
}

// ChangeDoor compares the observed state under the same cell lock as placement.
// Two players opening a door concurrently cannot accidentally close it.
func ChangeDoor(ctx context.Context, tx pgx.Tx, gameID string, x, y int, before, after string) (bool, error) {
	if err := lockPlacement(ctx, tx, gameID, x, y); err != nil {
		return false, err
	}
	if clear, err := Exposed(ctx, tx, gameID, x, y); err != nil || !clear {
		return false, err
	}
	if err := lockCell(ctx, tx, gameID, x, y); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `UPDATE map_cells SET value=$5 WHERE game_id=$1 AND x=$2 AND y=$3 AND layer='feature' AND value=$4`, gameID, x, y, before, after)
	return tag.RowsAffected() == 1, err
}
