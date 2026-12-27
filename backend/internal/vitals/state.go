// Package vitals uses seconds of connected play. No wall timestamp is persisted.
package vitals

import "math"

type State struct {
	Health    float64 `json:"health"`
	Stamina   float64 `json:"stamina"`
	Food      float64 `json:"food"`
	Fatigue   float64 `json:"fatigue"`
	Delay     float64 `json:"delay"`
	Bonus     float64 `json:"bonus"`
	Remaining float64 `json:"remaining"`
}

func Fresh() State { return State{Health: 100, Stamina: 100, Food: 100} }

type restRule struct {
	rate, limit, regen, heal float64
	sleep                    bool
}

var rules = map[string]restRule{
	"sit":          {.3, 70, 15, 15, false},
	"sleep":        {.8, 30, 25, 8, true},
	"chair":        {.5, 55, 20, 15, false},
	"campfire":     {.8, 40, 20, 10, false},
	"straw-mat":    {1.2, 15, 25, 8, true},
	"sleeping-bag": {1.5, 10, 25, 8, true},
	"bed":          {2, 0, 25, 5, true},
	"soft-bed":     {2.5, 0, 25, 5, true},
	"royal-bed":    {3, 0, 25, 5, true},
}

type Rest struct {
	Kind    string `json:"kind"`
	Comfort int    `json:"comfort"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	start   float64
	awarded bool
}

func (s State) Capacity() float64 {
	switch {
	case s.Fatigue >= 95:
		return 30
	case s.Fatigue >= 80:
		return 55
	case s.Fatigue >= 60:
		return 75
	case s.Fatigue >= 40:
		return 90
	}
	return 100
}

func (s *State) effort(cost, fatigue float64) {
	s.Food = max(0, s.Food-cost/100)
	s.Fatigue = min(100, s.Fatigue+fatigue*(1-s.Bonus))
	s.Stamina = min(s.Capacity(), max(0, s.Stamina-cost))
	if cost > 0 {
		s.Delay = 1.5
	}
}

func (r Rest) speed() float64 {
	rule := rules[r.Kind]
	if rule.limit == 0 {
		return rule.rate * (1 + float64(r.Comfort)/100)
	}
	return rule.rate
}

// Called in small steps so crossing a threshold affects the next step.
func (s *State) advance(dt float64, r *Rest, moving, running, water bool) {
	s.Remaining = max(0, s.Remaining-dt)
	if s.Remaining == 0 {
		s.Bonus = 0
	}
	regen, heal, hunger, fatigue, cost := 10., 30., 1., 1.5, 0.
	rule, resting := rules[r.Kind]
	if resting {
		regen, heal = rule.regen, rule.heal
		if rule.sleep {
			hunger = .3
		}
		if rule.limit == 0 {
			heal /= 1 + float64(r.Comfort)/100
		}
		fatigue = 0
		if s.Fatigue > rule.limit {
			s.Fatigue = max(rule.limit, s.Fatigue-dt*r.speed())
		}
		if rule.sleep && !r.awarded && s.Fatigue <= 10 && r.start-s.Fatigue >= 30 && r.Comfort >= 20 {
			tier := float64(r.Comfort / 20)
			s.Bonus, s.Remaining = tier*.05, tier*300
			r.awarded = true
		}
	} else if moving {
		switch {
		case water:
			cost, fatigue, hunger = 3, 4.5, 2.5
		case running && s.Fatigue < 100 && s.Stamina > 0:
			cost, fatigue, hunger = 5, 3.5, 2.5
		default:
			regen, fatigue, hunger = 5, 2, 1.5
		}
	}
	s.Food = max(0, s.Food-hunger*dt/60)
	s.effort(min(s.Stamina, cost*dt), fatigue*dt/60)
	if cost > 0 {
		s.Delay = 1.5
	}
	if s.Food == 0 {
		s.Health = min(s.Health, max(10, s.Health-dt/15))
	} else if s.Food >= 25 {
		s.Health = min(100, s.Health+dt/heal)
	}
	switch {
	case s.Food >= 80:
		regen *= 1.1
	case s.Food < 25:
		regen *= .7
	case s.Food < 50:
		regen *= .9
	}
	regen *= math.Max(35, s.Capacity()) / 100
	s.Stamina = min(s.Capacity(), s.Stamina+regen*max(0, dt-s.Delay))
	s.Delay = max(0, s.Delay-dt)
}
