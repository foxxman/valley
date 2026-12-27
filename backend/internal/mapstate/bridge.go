package mapstate

const (
	Bridge     = "wood-bridge"
	BridgePost = "bridge-post"
)

func IsBridge(kind string) bool { return kind == Bridge || kind == Bridge+"-v" }

// Banks are immutable: harvesting a rock changes land to grass, never to water.
// A post can support a span before its own walking surface is installed.
type bridgeSite struct {
	water   map[point]bool
	posts   map[point]bool
	deck    map[point]bool
	blocked map[point]bool
}

func (b bridgeSite) anchor(p point) bool { return !b.water[p] || b.posts[p] }

func (p point) shift(axis point, n int) point { return point{p.x + n*axis.x, p.y + n*axis.y} }

// Find the complete straight span containing p. Turns and junctions need
// no special item: neighbouring spans join on their common edges.
func (b bridgeSite) span(p, axis point) []point {
	if !b.water[p] {
		return nil
	}
	if b.posts[p] {
		return []point{p}
	}
	cells := []point{p}
	for _, sign := range []int{-1, 1} {
		q := p.shift(axis, sign)
		if b.anchor(q) {
			continue
		}
		if len(cells) == 2 || !b.anchor(p.shift(axis, 2*sign)) {
			return nil
		}
		cells = append(cells, q)
	}
	return cells
}

func (b bridgeSite) plan(p point, vertical bool) []point {
	axis := point{1, 0}
	if vertical {
		axis = point{0, 1}
	}
	if b.deck[p] {
		return nil
	}
	var add []point
	for _, q := range b.span(p, axis) {
		if b.blocked[q] {
			return nil
		}
		if !b.deck[q] {
			add = append(add, q)
		}
	}
	// Reject solid 2x2 platforms, including the square completed by two new planks.
	occupied := func(q point) bool { return b.deck[q] || q == p || len(add) == 2 && q == add[1] }
	for _, q := range add {
		for _, dx := range []int{-1, 1} {
			for _, dy := range []int{-1, 1} {
				if occupied(point{q.x + dx, q.y}) && occupied(point{q.x, q.y + dy}) && occupied(point{q.x + dx, q.y + dy}) {
					return nil
				}
			}
		}
	}
	return add
}

func (b bridgeSite) supported(p point) bool {
	for _, axis := range []point{{1, 0}, {0, 1}} {
		span := b.span(p, axis)
		if len(span) == 1 || len(span) == 2 && b.deck[span[1]] {
			return true
		}
	}
	return false
}

// After removing the support, only its own deck and the two tiles on
// each arm can have lost a span. A complete crossing span survives.
func (b bridgeSite) fallen(at point) []point {
	var out []point
	if b.deck[at] {
		out = append(out, at)
		delete(b.deck, at)
	}
	for _, axis := range (point{}).adjacent() {
		for n := 1; n <= 2; n++ {
			q := at.shift(axis, n)
			if b.anchor(q) {
				break
			}
			if b.deck[q] && !b.supported(q) {
				out = append(out, q)
			}
		}
	}
	return out
}

func IsBridgePart(kind string) bool { return kind == BridgePost || kind == Bridge }
