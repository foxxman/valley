package simulation

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"

	"game/backend/internal/game"
)

func corridor() grid {
	c := &terrain{}
	for i := range c.cells {
		c.cells[i] = solid
	}
	for x := 0; x <= 5; x++ {
		c.cells[index(tile{x, 0})] = 0
	}
	return grid{chunk{}: c}
}

func TestStrollCrossesWaterOrTakesFasterDetour(t *testing.T) {
	g := corridor()
	c := g[chunk{}]
	rng := rand.New(rand.NewPCG(1, 2))
	for x := 1; x <= 4; x++ {
		c.cells[x] = water
	}
	if g.walkable(tile{1, 0}) || !g.passable(tile{1, 0}, true) {
		t.Fatal("species passability")
	}
	if path := stroll(tile{}, g, rng); len(path) != 5 || path[4] != (tile{5, 0}) {
		t.Fatal("must swim", path)
	}
	// The only possible destination remains (5,0). Four water tiles
	// cost more than two extra steps on the bank.
	for x := 0; x <= 4; x++ {
		c.cells[index(tile{x, 1})] = 0
	}
	c.cells[4] = 0
	path := stroll(tile{}, g, rng)
	if len(path) != 7 || path[6] != (tile{5, 0}) {
		t.Fatal("expected seven steps", path)
	}
	for _, step := range path {
		if !g.walkable(step) {
			t.Fatal("should stay on land", path)
		}
	}
	c.cells[5] = feature
	if path := stroll(tile{}, g, rng); len(path) != 0 {
		t.Fatal("blocked destination", path)
	}
}

func TestWandererMovementIgnoresThreats(t *testing.T) {
	g := corridor()
	g[chunk{}].cells[2] = water
	h := &wanderer{id: "h", pos: tile{}.center(), facing: "down", rng: rand.New(rand.NewPCG(1, 2))}
	now := time.Second
	step := func() {
		others := []point{h.pos}
		h.update(now, 100*time.Millisecond, others, others, g)
		now += 100 * time.Millisecond
	}
	step()
	if h.sensesThreats() || h.due(time.Second) || h.until < 4*time.Second || h.until > 16*time.Second {
		t.Fatal("unexpected rest", h.until)
	}
	now = h.until
	step()
	v := h.view()
	if v.Kind != "human" || v.Behavior != "wanderer" || v.State != "walk" || v.X != 32 || v.Target == nil || v.Target.X != 176 {
		t.Fatal(v)
	}
	step()
	step()
	if h.state != "swim" || h.pos.X != 64 {
		t.Fatal(h.view())
	}
	step()
	if h.pos.X != 72 || h.state != "swim" {
		t.Fatal("half speed", h.view())
	}
	for i := 0; i < 15 && h.state != "idle"; i++ {
		step()
	}
	if h.pos != (tile{5, 0}).center() || h.state != "idle" || h.view().Target != nil {
		t.Fatal(h.view())
	}
	now = h.until
	step()
	g[chunk{}].cells[4] = tree
	step()
	if h.state != "idle" || h.pos.tile().x != 5 {
		t.Fatal("walked into a new tree", h.view())
	}
}

func TestWandererDensityAndIdentity(t *testing.T) {
	w := newWorld(game.Game{WorldSeed: 42})
	flat := &terrain{}
	humans, rabbits := 0, 0
	for x := -5000; x < 5000; x++ {
		c := chunk{x, 0}
		w.grid[c] = flat
		w.populate(c)
		before := len(w.actors)
		w.populate(c)
		if len(w.actors) != before {
			t.Fatal("duplicate spawn")
		}
		for _, a := range w.actors {
			if a.view().Kind == "human" {
				humans++
			} else {
				rabbits++
			}
		}
		clear(w.actors)
		delete(w.grid, c)
	}
	t.Log("humans", humans, "rabbits", rabbits)
	if humans < rabbits/13 || humans > rabbits/7 {
		t.Fatal("unexpected population ratio")
	}
}

func TestWandererCrossesChunkBoundary(t *testing.T) {
	g := grid{chunk{-1, 0}: {}, chunk{}: {}}
	h := &wanderer{pos: tile{-1, 0}.center(), state: "walk", path: []tile{{0, 0}, {1, 0}}, rng: rand.New(rand.NewPCG(1, 2))}
	for i := 1; i <= 4; i++ {
		h.update(time.Duration(i)*time.Second, time.Second/10, nil, nil, g)
	}
	if h.pos != (tile{1, 0}).center() || h.state != "idle" {
		t.Fatal(h.view())
	}
}

func TestWandererInStarterChunkV3(t *testing.T) {
	w := newWorld(game.Game{GeneratorVersion: 3, WorldSeed: 152})
	ready := loadWindow(context.Background(), emptyJournal{}, w.game, windowRequest{missing: []chunk{{}}})
	if ready.err != nil {
		t.Fatal(ready.err)
	}
	w.grid = ready.grid
	w.populate(chunk{})
	a := w.actors["human:0:0"]
	if a == nil || !w.grid.walkable(a.location().tile()) || distance(a.location(), tile{8, 8}.center()) > 6 {
		t.Fatal("missing starter encounter on seed 152")
	}
}
