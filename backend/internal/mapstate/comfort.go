package mapstate

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RestSite reads the target and its surroundings in the same statement.
func RestSite(ctx context.Context, db *pgxpool.Pool, game string, x, y int) (string, int, error) {
	rows, err := db.Query(ctx, `SELECT x,y,layer,value FROM map_cells WHERE game_id=$1
 AND x BETWEEN $2 AND $3 AND y BETWEEN $4 AND $5 AND value IS NOT NULL
 AND layer IN ('feature','roof','floor','torch','rubble')`, game, x-roomSpan, x+roomSpan, y-roomSpan, y+roomSpan)
	if err != nil {
		return "", 0, err
	}
	defer rows.Close()
	cells := make(interior)
	for rows.Next() {
		var p point
		var layer, value string
		if err := rows.Scan(&p.x, &p.y, &layer, &value); err != nil {
			return "", 0, err
		}
		if cells[p] == nil {
			cells[p] = map[string]string{}
		}
		cells[p][layer] = value
	}
	if err := rows.Err(); err != nil {
		return "", 0, err
	}
	at := point{x, y}
	if cells[at][LayerRubble] != "" {
		return "", 0, nil
	}
	return cells[at][LayerFeature], cells.comfort(at), nil
}

type interior map[point]map[string]string

func (c interior) comfort(start point) int {
	plan := roofPlan{supports: map[point]string{}}
	for p, v := range c {
		if k := v[LayerFeature]; IsSupport(k) {
			plan.supports[p] = k
		}
	}
	room, err := plan.enclosed(start)
	if err != nil {
		return 0
	}
	score, space := 15, 0
	roof, floor := true, true
	seen := map[string]bool{}
	for _, p := range room {
		v := c[p]
		roof = roof && v[LayerRoof] != ""
		floor = floor && v[LayerFloor] != ""
		if v[LayerRubble] != "" {
			continue
		}
		k := v[LayerFeature]
		if k == "" && v[LayerTorch] == "" {
			space++
		}
		seen[k] = true
		seen[v[LayerFloor]] = true
		if v[LayerTorch] != "" || k == "campfire" || k == "stove" {
			seen["light"] = true
		}
		for _, n := range p.adjacent() {
			w := c[n]
			if boundary(w[LayerFeature]) {
				seen[w[LayerFeature]] = true
				if w[LayerTorch] != "" && n.y < p.y {
					seen["light"] = true
				}
			}
		}
	}
	if roof {
		score += 15
	}
	if floor {
		score += 10
	}
	if space >= 4 {
		score += 5
	}
	if seen["stove"] {
		score += 10
	}
	for _, k := range []string{"window", "light", "table", "chair", "wardrobe", "rug", "nightstand", "planter", "painting"} {
		if seen[k] {
			score += 5
		}
	}
	return score
}
