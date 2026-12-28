package mapstate

import (
	"context"
	"game/backend/internal/game"
	"game/backend/internal/worldgen"
	"github.com/jackc/pgx/v5"
)

type Plot struct {
	Flora       string
	Farmer      string
	Hits        int
	Clear, Free bool
}

// Protect absent rows against placement as well as existing crops against growth.
func ReadPlot(ctx context.Context, tx pgx.Tx, g game.Game, x, y int) (Plot, error) {
	var p Plot
	if err := lockRegion(ctx, tx, g.ID, x, y, 1); err != nil {
		return p, err
	}
	var area [9]worldgen.Cell
	chunks := map[point]*[worldgen.ChunkSize * worldgen.ChunkSize]worldgen.Cell{}
	for i := range area {
		a, b := x+i%3-1, y+i/3-1
		k := point{a >> 4, b >> 4}
		if chunks[k] == nil {
			c, err := worldgen.Meadow(g.GeneratorVersion, g.WorldSeed, k.x, k.y)
			if err != nil {
				return p, err
			}
			chunks[k] = &c
		}
		area[i] = chunks[k][(b&15)*16+(a&15)]
	}
	rows, err := tx.Query(ctx, `SELECT x,y,layer,value,coalesce(farmer_id::text,''),field_hits FROM map_cells
 WHERE game_id=$1 AND x BETWEEN $2 AND $3 AND y BETWEEN $4 AND $5 ORDER BY x,y,layer FOR UPDATE`, g.ID, x-1, x+1, y-1, y+1)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	p.Clear, p.Free = true, true
	for rows.Next() {
		var a, b, hits int
		var layer, owner string
		var val *string
		if err := rows.Scan(&a, &b, &layer, &val, &owner, &hits); err != nil {
			return p, err
		}
		i := (b-y+1)*3 + a - x + 1
		c := &area[i]
		switch layer {
		case LayerFlora:
			c.Flora = ""
			if val != nil {
				c.Flora = *val
			}
			if i == 4 {
				p.Farmer, p.Hits = owner, hits
			}
		case LayerTree:
			c.Tree = val != nil
		case LayerTerrain:
			if val != nil {
				c.Terrain = *val
			}
		case LayerFeature, LayerFloor, LayerRoof, LayerTorch, LayerRubble:
			if val != nil {
				p.Clear = false
				if i == 4 {
					p.Free = false
				}
			}
		}
	}
	for i, c := range area {
		blocked := c.Tree || c.Terrain == "stone" || c.Terrain == "stone-shards" || i == 4 && c.Terrain != "grass"
		if blocked || i != 4 && c.Flora != "" && !Field(c.Flora) {
			p.Clear = false
		}
		if i == 4 && blocked {
			p.Free = false
		}
	}
	p.Flora = area[4].Flora
	return p, rows.Err()
}
