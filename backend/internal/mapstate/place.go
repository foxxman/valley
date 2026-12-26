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
	if err := lockCell(ctx, tx, gameID, x, y); err != nil {
		return false, err
	}
	rows, err := tx.Query(ctx, `SELECT layer,value FROM map_cells WHERE game_id=$1 AND x=$2 AND y=$3 FOR UPDATE`, gameID, x, y)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	occupied := false
	for rows.Next() {
		var layer string
		var value *string
		if err := rows.Scan(&layer, &value); err != nil {
			return false, err
		}
		switch layer {
		case LayerFeature:
			occupied = value != nil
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
	if occupied || base.Tree || (base.Terrain != "grass" && base.Terrain != "stone-shards") || (base.Flora != "" && base.Flora != "grass-1") {
		return false, nil
	}
	err = upsertCell(ctx, tx, gameID, x, y, LayerFeature, &kind)
	return err == nil, err
}
