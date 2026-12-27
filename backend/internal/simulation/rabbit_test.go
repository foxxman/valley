package simulation

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

func openField(tile) bool { return true }

func TestRabbitImmediateDangerAndRecovery(t *testing.T) {
	const tick = 50 * time.Millisecond
	r := newRabbit("r", tile{}, 42)
	r.wait("graze", time.Second, 3)
	p := []point{tile{7, 0}.center()}
	r.step(time.Second, tick, p, nil, openField)
	if r.state != "alert" || r.facing != "right" {
		t.Fatal(r.view())
	}
	p[0] = tile{4, 0}.center()
	r.step(time.Second+tick, tick, p, nil, openField)
	if r.state != "flee" || r.pos.X >= r.home.center().X {
		t.Fatal(r.view())
	}
	for i := 2; i < 50 && r.state == "flee"; i++ {
		if d := distance(p[0], r.pos); d > 12 {
			t.Fatalf("didn't stop at safety: %v", d)
		}
		r.step(time.Second+time.Duration(i)*tick, tick, p, nil, openField)
	}
	if r.state != "cautious" || distance(r.pos, p[0]) < safeRadius {
		t.Fatal(r.view())
	}
	r.step(4*time.Second, tick, nil, nil, openField)
	if r.state != "cautious" {
		t.Fatal(r.view())
	}
	p[0] = r.pos
	r.step(4*time.Second+tick, tick, p, nil, openField)
	if r.state != "flee" {
		t.Fatal(r.view())
	}
}

func TestRabbitHearsStrikeDuringRest(t *testing.T) {
	r := newRabbit("r", tile{}, 55)
	for i, noise := range []tile{{16, 0}, {12, 0}} {
		r.step(time.Duration(i)*time.Second, 50*time.Millisecond, nil, []point{noise.center()}, openField)
		if i == 0 && r.state != "idle" || i == 1 && (r.state != "flee" || r.facing != "left") {
			t.Fatal(r.view())
		}
	}
	r.step(2*time.Second, 50*time.Millisecond, nil, nil, openField)
	if r.state != "cautious" {
		t.Fatal(r.view())
	}
}

func TestRabbitEscapeBetweenPlayers(t *testing.T) {
	r := newRabbit("r", tile{}, 91)
	players := []point{tile{-3, 0}.center(), tile{3, 0}.center()}
	r.step(time.Second, 50*time.Millisecond, players, nil, openField)
	dest := r.view().Target
	if dest == nil || dest.X != r.pos.X || dest.Y == r.pos.Y {
		t.Fatal(r.view())
	}
	for _, p := range players {
		if distance(r.pos, p) <= 3 {
			t.Fatal(r.view())
		}
	}
}

func TestRabbitTrappedRetriesAfterDelay(t *testing.T) {
	r := newRabbit("r", tile{}, 42)
	calls := 0
	blocked := func(tile) bool { calls++; return false }
	p := []point{tile{4, 0}.center()}
	r.step(time.Second, 50*time.Millisecond, p, nil, blocked)
	r.step(time.Second+50*time.Millisecond, 50*time.Millisecond, p, nil, blocked)
	if calls != 4 || r.pos != r.home.center() {
		t.Fatal(calls, r.view())
	}
	r.step(2*time.Second, 50*time.Millisecond, p, nil, openField)
	if r.pos == r.home.center() {
		t.Fatal(r.view())
	}
}

func TestRabbitComesHomeAndWanders(t *testing.T) {
	r := newRabbit("r", tile{-2, -3}, 10)
	r.pos = tile{-35, -12}.center()
	r.wait("cautious", 0, 3)
	r.step(10*time.Second, 100*time.Millisecond, nil, nil, openField)
	if r.state != "return" || len(r.path) == 0 {
		t.Fatal(r.view())
	}
	observed := map[string]bool{}
	for i := 101; i <= 3000; i++ {
		r.step(time.Duration(i)*100*time.Millisecond, 100*time.Millisecond, nil, nil, openField)
		observed[r.state] = true
		if i > 500 && distance(r.pos, r.home.center()) > homeRadius {
			t.Fatal(r.view())
		}
	}
	for _, state := range []string{"idle", "wander", "graze"} {
		if !observed[state] {
			t.Errorf("missed %s", state)
		}
	}
}

func TestRabbitJSONCoordinates(t *testing.T) {
	r := newRabbit("r", tile{0, -1}, 12)
	data, err := json.Marshal(r.view())
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil || got["x"] != 16.0 || got["y"] != -16.0 || got["kind"] != "rabbit" {
		t.Fatal(string(data), err)
	}
}

func TestRouteDetourAndChangedMap(t *testing.T) {
	from := tile{-2, -3}.center()
	goal := tile{1, -3}
	blocked := map[tile]bool{{-1, -3}: true}
	walk := func(a tile) bool { return !blocked[a] }
	path := route(from, 10000, walk, func(dest tile, _ int) float64 { return -distance(dest.center(), goal.center()) })
	if len(path) != 5 || path[4] != goal || slices.Contains(path, tile{-1, -3}) {
		t.Fatal(path)
	}
	blocked[path[2]] = true
	pos, _, left := travel(from, "down", path, 1000, walk)
	if len(left) != 0 || pos != path[1].center() {
		t.Fatal(pos, left)
	}
}

func BenchmarkRabbitEscapePlan(b *testing.B) {
	home := tile{-3, -3}
	players := []point{tile{-5, -3}.center(), tile{-1, -3}.center()}
	r := newRabbit("r", home, 5)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.pos = home.center()
		r.state = "idle"
		r.step(time.Second, 50*time.Millisecond, players, nil, openField)
	}
}
