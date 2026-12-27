package mapstate

import (
	"context"

	"game/backend/internal/worldgen"
	"github.com/jackc/pgx/v5"
)

const bridgeRadius = 4 // two affected tiles, plus two for their other possible support

func readBridge(ctx context.Context, tx pgx.Tx, id string, at point, version int, seed int64) (bridgeSite, error) {
	b := bridgeSite{map[point]bool{}, map[point]bool{}, map[point]bool{}, map[point]bool{}}
	x0, x1, y0, y1 := at.x-bridgeRadius, at.x+bridgeRadius, at.y-bridgeRadius, at.y+bridgeRadius
	const size = worldgen.ChunkSize
	for cx := chunkIndex(x0); cx <= chunkIndex(x1); cx++ {
		for cy := chunkIndex(y0); cy <= chunkIndex(y1); cy++ {
			chunk, err := worldgen.Chunk(version, seed, cx, cy)
			if err != nil {
				return b, err
			}
			for i, c := range chunk {
				if c.Terrain == "water" {
					b.water[point{cx*size + i%size, cy*size + i/size}] = true
				}
			}
		}
	}
	rows, err := tx.Query(ctx, `SELECT x,y,layer,value FROM map_cells WHERE game_id=$1 AND x BETWEEN $2 AND $3 AND y BETWEEN $4 AND $5
    AND layer IN ('feature','floor','rubble','roof') AND value IS NOT NULL`, id, x0, x1, y0, y1)
	if err != nil {
		return b, err
	}
	defer rows.Close()
	for rows.Next() {
		var p point
		var layer, value string
		if err := rows.Scan(&p.x, &p.y, &layer, &value); err != nil {
			return b, err
		}
		switch {
		case layer == LayerFeature && value == BridgePost:
			b.posts[p] = true
		case layer == LayerFloor && value == Bridge:
			b.deck[p] = true
		default:
			b.blocked[p] = true
		}
	}
	return b, rows.Err()
}

func BuildBridge(ctx context.Context, tx pgx.Tx, id string, x, y, version int, seed int64, kind, confirmed string) ([]Cell, error) {
	if err := lockRegion(ctx, tx, id, x, y, bridgeRadius); err != nil {
		return nil, err
	}
	at := point{x, y}
	b, err := readBridge(ctx, tx, id, at, version, seed)
	if err != nil {
		return nil, err
	}
	tiles := b.plan(at, kind == Bridge+"-v")
	if len(tiles) == 0 || footprint(at, tiles) != confirmed {
		return nil, nil
	}
	var out []Cell
	value := Bridge
	for _, p := range tiles {
		if err := upsertCell(ctx, tx, id, p.x, p.y, LayerFloor, &value); err != nil {
			return nil, err
		}
		out = append(out, Cell{X: p.x, Y: p.y, Layers: map[string]*string{LayerFloor: &value}})
	}
	return out, nil
}

// Called after Hit under the same exclusive region lock. No rubble or loot.
func SinkBridge(ctx context.Context, tx pgx.Tx, id string, x, y, version int, seed int64) ([]Cell, error) {
	at := point{x, y}
	b, err := readBridge(ctx, tx, id, at, version, seed)
	if err != nil {
		return nil, err
	}
	var out []Cell
	for _, p := range b.fallen(at) {
		for _, layer := range []string{LayerFloor, LayerFloorDurability} {
			if err := upsertCell(ctx, tx, id, p.x, p.y, layer, nil); err != nil {
				return nil, err
			}
		}
		out = append(out, Cell{X: p.x, Y: p.y, Layers: map[string]*string{LayerFloor: nil, LayerFloorDurability: nil}})
	}
	return out, nil
}
