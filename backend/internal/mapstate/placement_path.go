package mapstate

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// PlacementClear tests the ray from one tile centre to the other while the
// placement area is locked. The destination itself may contain a wall if
// the player is putting a floor under it.
func PlacementClear(ctx context.Context, tx pgx.Tx, gameID string, fromX, fromY, x, y int) (bool, error) {
	if max(fromX-x, x-fromX)+max(fromY-y, y-fromY) <= 1 {
		return true, nil
	}
	rows, err := tx.Query(ctx, `SELECT x,y FROM map_cells WHERE game_id=$1
 AND x BETWEEN $2 AND $3 AND y BETWEEN $4 AND $5
 AND layer='feature' AND value IN ('wood-wall','wood-wall-v','window','wood-door','wood-door-v')`,
		gameID, min(x, fromX), max(x, fromX), min(y, fromY), max(y, fromY))
	if err != nil {
		return false, err
	}
	defer rows.Close()
	blocked := make(map[point]bool)
	for rows.Next() {
		var p point
		if err := rows.Scan(&p.x, &p.y); err != nil {
			return false, err
		}
		blocked[p] = true
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	return clearRay(point{fromX, fromY}, point{x, y}, blocked), nil
}

// Traverse grid edges in order of increasing distance along the ray. At
// an exact corner one free side suffices, two touching walls seal the gap.
func clearRay(from, to point, blocked map[point]bool) bool {
	dx, dy := to.x-from.x, to.y-from.y
	sx, sy := 1, 1
	if dx < 0 {
		sx = -1
		dx = -dx
	}
	if dy < 0 {
		sy = -1
		dy = -dy
	}
	p := from
	for ix, iy := 0, 0; p != to; {
		xCross := (2*ix + 1) * dy
		yCross := (2*iy + 1) * dx
		if xCross == yCross && blocked[point{p.x + sx, p.y}] && blocked[point{p.x, p.y + sy}] {
			return false
		}
		if xCross <= yCross {
			p.x += sx
			ix++
		}
		if yCross <= xCross {
			p.y += sy
			iy++
		}
		if p != to && blocked[p] {
			return false
		}
	}
	return true
}
