package simulation

import (
	"math"
	"slices"
)

const pixelsPerTile = 32

type point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type tile struct{ x, y int }

func (p point) tile() tile {
	return tile{int(math.Floor(p.X / pixelsPerTile)), int(math.Floor(p.Y / pixelsPerTile))}
}

func (t tile) center() point {
	return point{float64(t.x*pixelsPerTile + pixelsPerTile/2), float64(t.y*pixelsPerTile + pixelsPerTile/2)}
}

func distance(a, b point) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) / pixelsPerTile }

// A local action can have many suitable destinations. A single four-way BFS
// scores all reachable candidates instead of searching separately for each.
// Equal edge costs give shortest routes within the window.
const maxSteps = 12

func route(from point, steps int, walkable func(tile) bool, score func(tile, int) float64) []tile {
	const width = 2*maxSteps + 1
	const middle = width*maxSteps + maxSteps
	var seen [width * width]bool
	type node struct {
		at            tile
		parent, depth int
	}
	var queue [1 + 2*maxSteps*(maxSteps+1)]node // Manhattan ball
	origin := from.tile()
	queue[0] = node{at: origin}
	seen[middle] = true
	best, highest := 0, math.Inf(-1)
	for head, end := 0, 1; head < end; head++ {
		cur := queue[head]
		if cur.depth >= min(steps, maxSteps) {
			continue
		}
		for _, d := range [...]tile{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			next := tile{cur.at.x + d.x, cur.at.y + d.y}
			i := middle + (next.y-origin.y)*width + next.x - origin.x
			if seen[i] {
				continue
			}
			seen[i] = true
			if !walkable(next) {
				continue
			}
			depth := cur.depth + 1
			if value := score(next, depth); value > highest {
				best, highest = end, value
			}
			queue[end] = node{next, head, depth}
			end++
		}
	}
	if best == 0 {
		return nil
	}
	path := make([]tile, 0, queue[best].depth+1)
	for i := best; i > 0; i = queue[i].parent {
		path = append(path, queue[i].at)
	}
	// A new decision can interrupt a step halfway through a cell. Return
	// to its centre before turning to avoid cutting through a blocked corner.
	if next := path[len(path)-1].center(); next.X != from.X && next.Y != from.Y {
		path = append(path, origin)
	}
	slices.Reverse(path)
	return path
}

func direction(from, to point) string {
	dx, dy := to.X-from.X, to.Y-from.Y
	if math.Abs(dx) > math.Abs(dy) {
		if dx < 0 {
			return "left"
		}
		return "right"
	}
	if dy < 0 {
		return "up"
	}
	return "down"
}

// Check every crossed tile even if a delayed tick covers several steps.
func travel(pos point, facing string, path []tile, pixels float64, walkable func(tile) bool) (point, string, []tile) {
	for pixels > 0 && len(path) > 0 {
		if !walkable(path[0]) {
			return pos, facing, nil
		}
		dest := path[0].center()
		length := math.Hypot(dest.X-pos.X, dest.Y-pos.Y)
		if length > 0 {
			facing = direction(pos, dest)
		}
		if pixels < length {
			pos.X += (dest.X - pos.X) * pixels / length
			pos.Y += (dest.Y - pos.Y) * pixels / length
			break
		}
		pos = dest
		pixels -= length
		path = path[1:]
	}
	return pos, facing, path
}
