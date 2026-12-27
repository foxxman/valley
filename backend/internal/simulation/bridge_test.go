package simulation

import (
	"math/rand/v2"
	"testing"

	"game/backend/internal/mapstate"
)

func TestBridgeMovementAndRails(t *testing.T) {
	g := corridor()
	a, b := tile{1, 0}, tile{2, 0}
	g[chunk{}].cells[1] = water
	g[chunk{}].cells[2] = water
	kind := mapstate.Bridge
	patch := func(x int, value *string) {
		g.patch(mapstate.Cell{X: x, Layers: map[string]*string{mapstate.LayerFloor: value}}, 1)
	}
	patch(1, &kind)
	rng := rand.New(rand.NewPCG(1, 2))
	if g.swimming(a) || !g.walkable(a) || g.canStep(a, b) || g.canStep(b, a) || len(stroll(tile{}, g, rng)) != 0 {
		t.Fatal("crossed a rail")
	}
	patch(2, &kind)
	if !g.canStep(a, b) || !g.canStep(tile{}, a) || len(stroll(tile{}, g, rng)) != 5 {
		t.Fatal("bridge blocked")
	}
	patch(1, nil)
	if !g.swimming(a) || g.walkable(a) || g.canStep(a, b) {
		t.Fatal("stale deck after collapse")
	}
}
