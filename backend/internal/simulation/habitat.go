package simulation

import (
	"fmt"
	"math/rand/v2"
)

// Actor identity belongs to its habitat, even after crossing a chunk boundary.
func (w *world) populate(p chunk) {
	w.populateWanderer(p)
	seed := uint64(w.game.WorldSeed)
	rng := rand.New(rand.NewPCG(seed, uint64(uint32(p.x))<<32|uint64(uint32(p.y))))
	// Always offer a first encounter in the starting clearing.
	if rng.IntN(100) >= 15 && p != (chunk{}) {
		return
	}
	used := map[tile]bool{}
	for slot, n := 0, 1+rng.IntN(2); slot < n; slot++ {
		id := fmt.Sprintf("rabbit:%d:%d:%d", p.x, p.y, slot)
		start := rng.IntN(size * size)
		if w.actors[id] != nil {
			continue
		}
		for i := 0; i < size*size; i++ {
			j := (start + 73*i) % (size * size)
			t := tile{p.x*size + j%size, p.y*size + j/size}
			if used[t] || !w.grid.walkable(t) {
				continue
			}
			if !w.grid.walkable(tile{t.x + 1, t.y}) && !w.grid.walkable(tile{t.x - 1, t.y}) && !w.grid.walkable(tile{t.x, t.y + 1}) && !w.grid.walkable(tile{t.x, t.y - 1}) {
				continue
			}
			used[t] = true
			w.actors[id] = &resident{actor: newRabbit(id, t, int64(seed)+int64(slot)), origin: p}
			break
		}
	}
}

// Rabbits average 0.15 * 1.5 per chunk. Roll humans independently so
// introducing a new species never shifts the rabbit sequence.
func (w *world) populateWanderer(p chunk) {
	if w.population != nil && (!w.population.loaded || len(w.population.people) >= populationLimit) {
		return
	}
	rng := rand.New(rand.NewPCG(uint64(w.game.WorldSeed)^0xb77d21de, uint64(uint32(p.x))<<32|uint64(uint32(p.y))))
	if rng.IntN(400) >= 9 {
		return
	}
	id := fmt.Sprintf("human:%d:%d", p.x, p.y)
	if w.actors[id] != nil {
		return
	}
	start := rng.IntN(size * size)
	for i := 0; i < size*size; i++ {
		j := (start + 73*i) % (size * size)
		t := tile{p.x*size + j%size, p.y*size + j/size}
		if !w.grid.walkable(t) {
			continue
		}
		for _, offset := range cardinal {
			if w.grid.passable(tile{t.x + offset.x, t.y + offset.y}, true) {
				h := &wanderer{id: id, pos: t.center(), facing: "down", state: "idle", rng: rng}
				if w.population != nil {
					w.population.add(w, h)
				} else {
					w.actors[id] = &resident{actor: h, origin: p}
				}
				return
			}
		}
	}
}
