package vitals

import (
	"game/backend/internal/realtime"
	"math"
	"testing"
	"time"
)

func TestLimitsAndHunger(t *testing.T) {
	for _, tc := range []struct{ f, cap float64 }{{0, 100}, {39.99, 100}, {40, 90}, {60, 75}, {80, 55}, {95, 30}, {100, 30}} {
		s := Fresh()
		s.effort(4, tc.f)
		if s.Capacity() != tc.cap || s.Stamina != min(96, tc.cap) || s.Food != 99.96 {
			t.Fatal(s)
		}
	}
	s := Fresh()
	s.effort(40, 0)
	s.advance(1.5, &Rest{}, false, false, false)
	if s.Stamina != 60 {
		t.Fatal(s)
	}
	s.advance(1, &Rest{}, false, false, false)
	if s.Stamina != 71 {
		t.Fatal(s)
	}
	s.Food = 0
	for range 6000 {
		s.advance(.25, &Rest{}, false, false, false)
	}
	if s.Health != 10 || s.Food != 0 {
		t.Fatal(s)
	}
}

func TestRestFloorsAndBonus(t *testing.T) {
	for kind, limit := range map[string]float64{"sit": 70, "sleep": 30, "chair": 55, "campfire": 40, "straw-mat": 15, "sleeping-bag": 10, "bed": 0, "soft-bed": 0, "royal-bed": 0} {
		s := Fresh()
		s.Fatigue = 100
		r := Rest{Kind: kind, start: 100}
		for range 500 {
			s.advance(.25, &r, false, false, false)
		}
		if s.Fatigue != limit || s.Bonus != 0 || s.Food >= 100 {
			t.Fatalf("%s %+v", kind, s)
		}
		s.Fatigue = 0
		s.advance(.25, &r, false, false, false)
		if s.Fatigue != 0 {
			t.Fatalf("%s worsened fatigue", kind)
		}
	}
	s := Fresh()
	s.Fatigue = 50
	s.Health = 60
	r := Rest{Kind: "bed", Comfort: 100, start: 50}
	for range 40 {
		s.advance(.25, &r, false, false, false)
	}
	if s.Fatigue != 10 || s.Bonus != .25 || s.Remaining != 1500 || math.Abs(s.Health-64) > 1e-6 {
		t.Fatal(s)
	}
	s.effort(0, 4)
	if s.Fatigue != 13 {
		t.Fatal(s)
	}
	s.Remaining = .1
	s.advance(.25, &r, false, false, false)
	if s.Bonus != 0 {
		t.Fatal("renewed bonus")
	}
}

func TestReservationMovementAndReplacement(t *testing.T) {
	hub := realtime.NewHub()
	c := hub.Add("p", "name")
	s := &Service{players: map[key]*live{}}
	s.Join("g", c, 0, 0)
	p := s.players[key{"g", "p"}]
	p.loaded = true
	p.State = Fresh()
	f, err := s.Begin("g", "p", 4, .15)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Begin("g", "p", 4, .15); err != ErrTired {
		t.Fatal(err)
	}
	f(false)
	if p.State != Fresh() {
		t.Fatal("failed action charged")
	}
	s.Move("g", c, 256, 0)
	s.Step("g", c, 256, 0, false, true, p.last.Add(time.Second))
	if p.Stamina != 95 {
		t.Fatal(p.State)
	}
	s.Move("g", c, 336, 0)
	s.Step("g", c, 336, 0, true, true, p.last.Add(time.Second))
	if p.Stamina != 92 {
		t.Fatal(p.State)
	}
	p.Rest = Rest{Kind: "sleep"}
	if _, err = s.Begin("g", "p", 1, 0); err != ErrTired {
		t.Fatal("building while sleeping")
	}
	next := hub.Add("p", "name")
	s.Join("g", next, 0, 0)
	s.Leave("g", c)
	if p.Rest.Kind != "" || p.client != next || p.Stamina != 92 {
		t.Fatal("reconnect")
	}
	p.Fatigue = 100
	if _, err = s.Begin("g", "p", 2, .1); err != ErrTired {
		t.Fatal("heavy work")
	}
}

func BenchmarkAdvance(b *testing.B) {
	s := Fresh()
	for i := 0; i < b.N; i++ {
		s.advance(.25, &Rest{}, true, false, false)
	}
}
