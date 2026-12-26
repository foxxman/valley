package mapstate

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	RoofTile     = "roof-tile"
	roomLimit    = 256
	roomSpan     = 45 // Keep every boundary visible within the 11×11 journal window.
	supportReach = 3
)

var (
	ErrRoofChanged     = errors.New("roof plan changed")
	ErrRoofOpen        = errors.New("roof needs enclosed room")
	ErrRoofLarge       = errors.New("room exceeds roof area limit")
	ErrRoofDoor        = errors.New("room has no door")
	ErrRoofCovered     = errors.New("room already roofed")
	ErrRoofUnsupported = errors.New("roof span exceeds support reach")
)

func door(kind string) bool {
	switch kind {
	case "wood-door", "wood-door-v", "wood-door-open", "wood-door-v-open":
		return true
	}
	return false
}

func boundary(kind string) bool {
	return kind == "wood-wall" || kind == "wood-wall-v" || door(kind)
}

func IsSupport(kind string) bool {
	return kind == "wood-post" || boundary(kind)
}

// roofPlan models only the layers relevant to structural integrity.
// A post supports a roof but does not partition its room.
type roofPlan struct {
	supports map[point]string
	covered  map[point]bool
}

func (p point) adjacent() [4]point {
	return [4]point{{p.x, p.y - 1}, {p.x + 1, p.y}, {p.x, p.y + 1}, {p.x - 1, p.y}}
}

// room walks the interior only. The queue starts at the selected cell, which
// is also the primary patch sent to the player.
func (r roofPlan) room(start point) ([]point, error) {
	if boundary(r.supports[start]) {
		return nil, ErrRoofOpen
	}
	if r.covered[start] {
		return nil, ErrRoofCovered
	}
	left, right, top, bottom := start.x, start.x, start.y, start.y
	for p, kind := range r.supports {
		if !boundary(kind) {
			continue
		}
		left, right = min(left, p.x), max(right, p.x)
		top, bottom = min(top, p.y), max(bottom, p.y)
	}
	seen := map[point]bool{start: true}
	queue := []point{start}
	minX, maxX, minY, maxY := start.x, start.x, start.y, start.y
	hasDoor := false
	for i := 0; i < len(queue); i++ {
		p := queue[i]
		if p.x <= left || p.x >= right || p.y <= top || p.y >= bottom {
			return nil, ErrRoofOpen
		}
		for _, n := range p.adjacent() {
			if seen[n] {
				continue
			}
			seen[n] = true
			if kind := r.supports[n]; boundary(kind) {
				hasDoor = hasDoor || door(kind)
				continue
			}
			if r.covered[n] {
				return nil, ErrRoofCovered
			}
			minX, maxX = min(minX, n.x), max(maxX, n.x)
			minY, maxY = min(minY, n.y), max(maxY, n.y)
			if len(queue) == roomLimit || maxX-minX >= roomSpan || maxY-minY >= roomSpan {
				return nil, ErrRoofLarge
			}
			queue = append(queue, n)
		}
	}
	if !hasDoor {
		return nil, ErrRoofDoor
	}
	if !r.supported(queue) {
		return nil, ErrRoofUnsupported
	}
	return queue, nil
}

// Only the 25 positions within Manhattan distance three can support a tile.
func (r roofPlan) supported(tiles []point) bool {
nextTile:
	for _, p := range tiles {
		for dx := -supportReach; dx <= supportReach; dx++ {
			reach := supportReach - max(dx, -dx)
			for dy := -reach; dy <= reach; dy++ {
				if r.supports[point{p.x + dx, p.y + dy}] != "" {
					continue nextTile
				}
			}
		}
		return false
	}
	return true
}

// Each connected component of covered interior cells is a single roof.
// Removing a partition exposes a gap in both adjoining rooms. A missing post
// only matters when another support cannot take over the whole span.
func (r roofPlan) fallen(at point, kind string) []point {
	post := kind == "wood-post"
	starts := []point{at}
	if !post {
		neighbors := at.adjacent()
		starts = neighbors[:]
	}
	queue := r.connectedRoof(starts...)
	if post && r.supported(queue) {
		return nil
	}
	return queue
}

func (r roofPlan) connectedRoof(starts ...point) []point {
	var queue []point
	seen := make(map[point]bool)
	add := func(p point) {
		if r.covered[p] && !seen[p] {
			seen[p] = true
			queue = append(queue, p)
		}
	}
	for _, p := range starts {
		add(p)
	}
	for i := 0; i < len(queue); i++ {
		for _, n := range queue[i].adjacent() {
			add(n)
		}
	}
	return queue
}

// One paid tile per relative coordinate. Compare the canonical footprint,
// not just its price: an equally sized room may have a different shape.
// Relative offsets stay within ±44, fitting the 4 KiB HTTP body limit.
func roofConfirmation(origin point, cells []point) string {
	sorted := slices.Clone(cells)
	slices.SortFunc(sorted, func(a, b point) int {
		if a.x != b.x {
			return a.x - b.x
		}
		return a.y - b.y
	})
	var plan strings.Builder
	for i, c := range sorted {
		if i > 0 {
			plan.WriteByte(';')
		}
		fmt.Fprintf(&plan, "%d,%d", c.x-origin.x, c.y-origin.y)
	}
	return plan.String()
}
