package simulation

import (
	"game/backend/internal/game"
	"math/rand/v2"
	"testing"
	"time"
)

func TestForecast(t *testing.T) {
	seen := map[string]bool{}
	for n := 0; n < 24*60*10; n++ {
		now := time.Duration(n) * time.Second
		c := weatherAt(48, now)
		hour := (8 + n/60) % 24
		if c != weatherAt(48, now) || c.night != (hour >= 21 || hour < 5) || c.Since > now.Milliseconds() {
			t.Fatal(n, c)
		}
		if c.Kind == "storm" && c.Previous != "rain" {
			t.Fatal("storm before rain")
		}
		if n > 0 && c.Since == now.Milliseconds() && c.Previous != weatherAt(48, now-time.Second).Kind {
			t.Fatal("discontinuity", n, c)
		}
		seen[c.Kind] = true
	}
	if len(seen) != 6 {
		t.Fatal(seen)
	}
}

func TestWandererUsesDoorBothWays(t *testing.T) {
	w := newWorld(game.Game{})
	w.grid = corridor()
	cells := &w.grid[chunk{}].cells
	cells[2] = doorway | vertical | feature
	for i := 3; i <= 5; i++ {
		cells[i] = covered
	}
	h := &wanderer{pos: tile{1, 0}.center(), rng: rand.New(rand.NewPCG(1, 2))}
	w.actors["h"] = &resident{actor: h}
	for _, seek := range []bool{true, false} {
		h.sky.night = seek
		h.until = time.Millisecond
		now := time.Minute
		h.update(now, time.Millisecond*100, nil, nil, w.grid)
		a, ok := w.nextDoor(now)
		if !ok || !a.open || a.kind != "wood-door-v" || a.at != (tile{2, 0}) || h.pos.tile() == a.at {
			t.Fatal(a, h.path)
		}
		cells[2] &^= feature
		w.doors[a.at] = now
		for i := 0; i < 4; i++ {
			if _, ok := w.nextDoor(now); ok {
				t.Fatal("closing on traveller", i)
			}
			h.update(now, time.Millisecond*100, nil, nil, w.grid)
		}
		close, ok := w.nextDoor(now)
		if !ok || close.open || close.kind != "wood-door-v-open" || w.grid.has(h.pos.tile(), covered) != seek {
			t.Fatal(close, h.pos, h.path)
		}
		delete(w.doors, a.at)
		if _, ok := w.nextDoor(now); ok {
			t.Fatal("player-opened door")
		}
		cells[2] |= feature
	}
	cells[2] |= buried
	if p := refuge(h.pos, w.grid, true, true); len(p) > 0 {
		t.Fatal("buried door", p)
	}
}

func TestRabbitShelter(t *testing.T) {
	g := corridor()
	g[chunk{}].cells[4] = tree
	r := newRabbit("r", tile{}, 1)
	r.until = time.Millisecond
	r.sky.Kind = "rain"
	r.update(time.Second, time.Millisecond*100, nil, nil, g)
	if len(r.path) != 3 || r.path[2] != (tile{3, 0}) {
		t.Fatal(r.path)
	}
	r.update(2*time.Second, time.Millisecond*100, []point{tile{2, 0}.center()}, nil, g)
	if r.state != "flee" {
		t.Fatal(r.state)
	}
}
