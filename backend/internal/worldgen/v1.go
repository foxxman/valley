package worldgen

// Keep the sequence of draws identical to frontend/src/game/world/generate-chunk.
// Even a decoration with only one possible sprite consumes a pickOne draw.
type generator struct {
	state  uint32
	origin bool
	cells  [ChunkSize * ChunkSize]Cell
}

func newGenerator(seed uint32, cx, cy int) generator {
	x, y := uint32(cx), uint32(cy)
	h := (seed^x)*0x9e3779b1 + y
	h = (h^y)*0x85ebca6b + x
	g := generator{state: h, origin: cx == 0 && cy == 0}
	for i := range g.cells {
		g.cells[i].Terrain = "grass"
	}
	return g
}

func generateV1(seed uint32, cx, cy int) [ChunkSize * ChunkSize]Cell {
	g := newGenerator(seed, cx, cy)
	if g.draw() < 0.4 {
		g.pond()
	}
	if g.draw() < 0.5 {
		g.ridge()
	}
	g.decorate(nil)
	return g.cells
}

func (g *generator) draw() float64 {
	g.state = g.state*1664525 + 1013904223
	return float64(g.state) / 4294967296
}

func (g *generator) pick(n int) int {
	return int(g.draw() * float64(n))
}

type point struct{ x, y int }

func (p point) index() int { return p.y*ChunkSize + p.x }

func (g *generator) spawn(p point, radius int) bool {
	const center = ChunkSize / 2
	return g.origin && p.x >= center-radius && p.x <= center+radius &&
		p.y >= center-radius && p.y <= center+radius
}

// Both features grow in insertion order. Removing a blocked frontier point
// must preserve the order because the next draw selects by index.
func (g *generator) grow(target, inset, spawnRadius int) []point {
	var used [ChunkSize * ChunkSize]bool
	available := func(p point) bool {
		return p.x >= inset && p.y >= inset && p.x < ChunkSize-inset && p.y < ChunkSize-inset &&
			!used[p.index()] && g.cells[p.index()].Terrain == "grass" && !g.spawn(p, spawnRadius)
	}
	usable := ChunkSize - 2*inset
	start := point{inset + g.pick(usable), inset + g.pick(usable)}
	if !available(start) {
		return nil
	}
	used[start.index()] = true
	points, frontier := []point{start}, []point{start}
	for len(points) < target && len(frontier) > 0 {
		i := g.pick(len(frontier))
		p := frontier[i]
		var choices [4]point
		n := 0
		for _, q := range [...]point{{p.x + 1, p.y}, {p.x - 1, p.y}, {p.x, p.y + 1}, {p.x, p.y - 1}} {
			if available(q) {
				choices[n] = q
				n++
			}
		}
		if n == 0 {
			frontier = append(frontier[:i], frontier[i+1:]...)
			continue
		}
		next := choices[g.pick(n)]
		used[next.index()] = true
		points = append(points, next)
		frontier = append(frontier, next)
	}
	return points
}

func (g *generator) pond() {
	target := 8 + g.pick(21)
	for range 8 {
		points := g.grow(target, 1, 2)
		var wet [ChunkSize * ChunkSize]bool
		for _, p := range points {
			wet[p.index()] = true
		}
		// Drop channels and dead ends until every water tile has a water
		// neighbor on each axis. The one-tile inset keeps all reads in bounds.
		for {
			kept := points[:0]
			for _, p := range points {
				i := p.index()
				if (!wet[i-1] && !wet[i+1]) || (!wet[i-ChunkSize] && !wet[i+ChunkSize]) {
					wet[i] = false
					continue
				}
				kept = append(kept, p)
			}
			if len(kept) == len(points) {
				break
			}
			points = kept
		}
		if len(points) < 8 {
			continue
		}
		for _, p := range points {
			g.cells[p.index()].Terrain = "water"
		}
		return
	}
}

func (g *generator) ridge() {
	border := 1
	if g.draw() < 0.5 {
		border = 2
	}
	target := 4 + g.pick(7)
	for range 10 {
		stones := g.grow(target, border, 1)
		if len(stones) < 4 {
			continue
		}
		for _, p := range stones {
			g.cells[p.index()].Terrain = "stone"
		}
		for _, p := range stones {
			for y := p.y - border; y <= p.y+border; y++ {
				for x := p.x - border; x <= p.x+border; x++ {
					q := point{x, y}
					if g.cells[q.index()].Terrain == "grass" && !g.spawn(q, 1) {
						g.cells[q.index()].Terrain = "stone-shards"
					}
				}
			}
		}
		return
	}
}

func (g *generator) decorate(interior *[ChunkSize * ChunkSize]bool) {
	const chance = 0.075
	for i := range g.cells {
		cell := &g.cells[i]
		switch cell.Terrain {
		case "water":
			if interior != nil {
				if interior[i] && g.draw() < 0.012 {
					cell.Flora = "lily"
				}
			} else if g.cells[i-1].Terrain == "water" && g.cells[i+1].Terrain == "water" &&
				g.cells[i-ChunkSize].Terrain == "water" && g.cells[i+ChunkSize].Terrain == "water" && g.draw() < 0.18 {
				g.draw()
				cell.Flora = "lily"
			}
		case "grass":
			if g.spawn(point{i % ChunkSize, i / ChunkSize}, 1) {
				continue
			}
			switch {
			case g.draw() < chance:
				cell.Tree = true
			case g.draw() < chance:
				cell.Flora = [...]string{"flower-0", "flower-1", "flower-2", "flower-3"}[g.pick(4)]
			case g.draw() < chance:
				g.draw()
				cell.Flora = "grass-1"
			}
		}
	}
}
