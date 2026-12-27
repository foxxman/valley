package worldgen

import (
	"math"
	"slices"
)

func generateV3(seed uint32, cx, cy int) [ChunkSize * ChunkSize]Cell {
	return generateWetWorld(seed, cx, cy, true)
}

func rockiness(seed uint32, cx, cy int) int {
	return noise(seed^0x51d7348d, float64(cx)+0.5, float64(cy)+0.5, 8)
}

func abs(n int) int { return max(n, -n) }

// Mirror generate-chunk/rocks.ts. Each 2x2 block agrees on how to pair
// chunks so a long outcrop can cross an edge without reading its neighbor.
func (g *generator) rocks(seed uint32, cx, cy int) {
	land := 0
	for _, c := range g.cells {
		if c.Terrain == "grass" {
			land++
		}
	}
	budget := land * 12 / 100
	if budget < 6 {
		return
	}
	region := rockiness(seed, cx, cy)
	vertical := sample(seed^0x83af, cx>>1, cy>>1) < 0
	a, b := cx, cy
	if vertical {
		a, b = cy, cx
	}
	pair := a >> 1
	shared := sample(seed^0x750ab2, pair, b)
	pairRegion := rockiness(seed, pair*2, b)
	if vertical {
		pairRegion = rockiness(seed, b, pair*2)
	}
	massif := shared > 925 && pairRegion > 100
	roll := func(salt, n int) int { return (sample(seed^uint32(salt), cx, cy) + 1024) % n }
	if !massif && roll(101, 100) >= 68+int(math.Floor(float64(region)/22)) {
		return
	}
	tier := roll(102, 100) + (region >> 5)
	target := 30
	switch {
	case massif:
	case tier < 40:
		target = 6 + roll(103, 5)
	case tier < 90:
		target = 12 + roll(103, 9)
	default:
		target = 24 + roll(103, 7)
	}
	shape, rotation := roll(104, 5), roll(105, 4)
	ox, oy := 4+roll(106, 8), 4+roll(107, 8)
	type candidate struct{ index, score int }
	var candidates []candidate
	for i, c := range g.cells {
		x, y := i%ChunkSize, i/ChunkSize
		if c.Terrain != "grass" || g.spawn(point{x, y}, 3) {
			continue
		}
		if (!massif || vertical) && (x == 0 || x == ChunkSize-1) {
			continue
		}
		if (!massif || !vertical) && (y == 0 || y == ChunkSize-1) {
			continue
		}
		u, v := x-ox, y-oy
		for range rotation {
			u, v = -v, u
		}
		var score int
		if massif {
			along, across := x, y
			if vertical {
				along, across = y, x
			}
			along += (a - 2*pair - 1) * ChunkSize
			if abs(along) > 12 {
				continue
			}
			axis := 5 + shared%6 + ((along * (shared%3 - 1)) >> 2)
			score = 12*abs(across-axis) + abs(along)
		} else {
			length := abs(u)
			switch shape {
			case 0:
				score = 2 * (u*u + v*v)
			case 1:
				score = length*3 + abs(4*v-u)*3
			case 2:
				score = length*3 + abs(8*v-u*u)*2
			case 3:
				score = length*3 + abs(2*abs(v)-max(0, u))*6
			default:
				if u == 0 || u == -1 {
					continue
				}
				score = length*3 + abs(v)*10
			}
		}
		if score <= 38 {
			candidates = append(candidates, candidate{i, score + roll(500+i, 8)})
		}
	}
	slices.SortFunc(candidates, func(a, b candidate) int {
		if a.score == b.score {
			return a.index - b.index
		}
		return a.score - b.score
	})
	core := candidates[:min(len(candidates), budget, target)]
	if len(core) < 6 {
		return
	}
	for _, p := range core {
		g.cells[p.index].Terrain = "stone"
	}
	// Trim the lowest-ranked stones until there is no enclosed pocket.
	for !g.connected(len(core)) {
		g.cells[core[len(core)-1].index].Terrain = "grass"
		core = core[:len(core)-1]
		if len(core) < 6 {
			for _, p := range core {
				g.cells[p.index].Terrain = "grass"
			}
			return
		}
	}
	remaining := land/4 - len(core)
	for _, p := range core {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				x, y := p.index%ChunkSize+dx, p.index/ChunkSize+dy
				q := point{x, y}
				if x < 0 || x >= ChunkSize || y < 0 || y >= ChunkSize || g.spawn(q, 3) {
					continue
				}
				i := q.index()
				if g.cells[i].Terrain != "grass" || roll(900+i, 4) == 0 {
					continue
				}
				g.cells[i].Terrain = "stone-shards"
				remaining--
				if remaining == 0 {
					return
				}
			}
		}
	}
}

func (g *generator) connected(stones int) bool {
	var seen [ChunkSize * ChunkSize]bool
	var queue [ChunkSize * ChunkSize]int
	seen[0] = true
	count := 1
	visit := func(i int) {
		if !seen[i] && g.cells[i].Terrain != "stone" {
			seen[i] = true
			queue[count] = i
			count++
		}
	}
	for n := 0; n < count; n++ {
		i := queue[n]
		if i%ChunkSize > 0 {
			visit(i - 1)
		}
		if i%ChunkSize < ChunkSize-1 {
			visit(i + 1)
		}
		if i >= ChunkSize {
			visit(i - ChunkSize)
		}
		if i+ChunkSize < len(g.cells) {
			visit(i + ChunkSize)
		}
	}
	return count+stones == len(g.cells)
}
