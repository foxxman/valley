package mapstate

import "testing"

func TestPlacementPath(t *testing.T) {
	for _, sx := range []int{-1, 1} {
		for _, sy := range []int{-1, 1} {
			start := point{-16, -1}
			at := func(x, y int) point { return point{start.x + sx*x, start.y + sy*y} }
			for _, tc := range []struct {
				to        point
				obstacles []point
				clear     bool
			}{
				{start, []point{start}, true},
				{at(2, 0), []point{at(1, 0)}, false},
				{at(0, 2), []point{at(0, 1)}, false},
				{at(2, 1), []point{at(1, 0)}, false},
				{at(2, 1), []point{at(1, 1)}, false},
				{at(1, 2), []point{at(0, 1)}, false},
				{at(1, 1), []point{at(1, 0)}, true},
				{at(1, 1), []point{at(1, 0), at(0, 1)}, false},
				{at(2, 2), []point{at(1, 1)}, false},
				{at(2, 2), []point{at(2, 1), at(1, 2)}, false},
				{at(2, 2), []point{at(2, 2)}, true},
			} {
				blocked := map[point]bool{}
				for _, p := range tc.obstacles {
					blocked[p] = true
				}
				if clearRay(start, tc.to, blocked) != tc.clear || clearRay(tc.to, start, blocked) != tc.clear {
					t.Fatal(tc)
				}
			}
		}
	}
}
