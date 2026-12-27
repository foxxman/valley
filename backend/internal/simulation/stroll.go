package simulation

import (
	"math/rand/v2"
	"slices"
)

var cardinal = [...]tile{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}

// Bounded Dijkstra with integer travel-time buckets. One pass selects
// a reachable resting place uniformly and finds its fastest route. Water
// costs two steps; a shorter crossing can still beat a long detour.
func stroll(start tile, g grid, rng *rand.Rand) []tile {
	const budget = 20
	const width = 2*budget + 1
	const root = width*budget + budget
	var parent [width * width]int16
	var bucket [budget + 1][]int
	bucket[0] = append(bucket[0], root)
	parent[root] = -1
	goal, count := 0, 0
	at := func(i int) tile { return tile{start.x + i%width - budget, start.y + i/width - budget} }
	for cost := 0; cost <= budget; cost++ {
		for _, i := range bucket[cost] {
			t := at(i)
			if distance(t.center(), start.center()) >= 5 && !g.swimming(t) {
				count++
				if rng.IntN(count) == 0 {
					goal = i
				}
			}
			if cost == budget {
				continue
			}
			for _, d := range cardinal {
				j := i + d.x + d.y*width
				next := at(j)
				if parent[j] != 0 || !g.passable(next, true) {
					continue
				}
				arrival := cost + 1
				if g.swimming(next) {
					arrival++
				}
				if arrival > budget {
					continue
				}
				// All incoming edges to this tile have the same cost. Its first
				// predecessor popped in time order is therefore optimal.
				parent[j] = int16(i)
				bucket[arrival] = append(bucket[arrival], j)
			}
		}
	}
	if count == 0 {
		return nil
	}
	var path []tile
	for i := goal; i != root; i = int(parent[i]) {
		path = append(path, at(i))
	}
	slices.Reverse(path)
	return path
}
