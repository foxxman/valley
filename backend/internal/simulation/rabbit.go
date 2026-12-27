package simulation

import (
	"math"
	"math/rand/v2"
	"time"
)

const (
	alarmRadius   = 8
	panicRadius   = 5
	safeRadius    = 10
	hearingRadius = 15
	homeRadius    = 12
	walkSpeed     = 48
	fleeSpeed     = 224
)

type rabbit struct {
	sky           climate
	terrain       grid
	id            string
	home          tile
	pos           point
	state, facing string
	path          []tile
	rng           *rand.Rand
	until         time.Duration
	threat        point
	heard         point
	noiseUntil    time.Duration
	retryAt       time.Duration
}

func newRabbit(id string, home tile, seed int64) *rabbit {
	return &rabbit{id: id, home: home, pos: home.center(), state: "idle", facing: "down",
		rng: rand.New(rand.NewPCG(uint64(seed), uint64(home.x)<<32|uint64(uint32(home.y))))}
}

func (*rabbit) kind() string { return "rabbit" }

func (r *rabbit) view() View {
	v := View{ID: r.id, Kind: r.kind(), point: r.pos, Facing: r.facing, State: r.state}
	if len(r.path) > 0 {
		dest := r.path[len(r.path)-1].center()
		v.Target = &dest
	}
	return v
}

func nearest(pos point, others []point) (point, float64) {
	var best point
	closest := math.Inf(1)
	for _, p := range others {
		if d := distance(pos, p); d < closest {
			best, closest = p, d
		}
	}
	return best, closest
}

func (r *rabbit) wait(state string, now time.Duration, minimum int) {
	r.state = state
	r.path = nil
	r.until = now + time.Duration(minimum)*time.Second + time.Duration(r.rng.Int64N(int64(4*time.Second)))
}

// Perception always precedes scheduled work. A nearby human or strike
// interrupts even a long graze without waiting for its deadline.
func (r *rabbit) step(now, dt time.Duration, people, noises []point, walkable func(tile) bool) {
	human, d := nearest(r.pos, people)
	if noise, n := nearest(r.pos, noises); n <= hearingRadius {
		r.heard = noise
		r.noiseUntil = now + 750*time.Millisecond
	}
	noisy := now < r.noiseUntil
	if noisy || d <= panicRadius || (r.state == "flee" && d < safeRadius) {
		threat := human
		if noisy && distance(r.pos, r.heard) < d {
			threat = r.heard
		}
		r.escape(now, dt, threat, people, noisy, walkable)
		return
	}
	if r.state == "flee" {
		r.wait("cautious", now, 3)
		r.facing = direction(r.pos, r.threat)
		return
	}
	if d <= alarmRadius || r.sky.Kind == "fog" && d <= 10 {
		r.state, r.path, r.facing = "alert", nil, direction(r.pos, human)
		return
	}
	if r.state == "alert" || r.until == 0 {
		r.wait("idle", now, 2)
		return
	}
	if len(r.path) > 0 {
		r.pos, r.facing, r.path = travel(r.pos, r.facing, r.path, walkSpeed*dt.Seconds(), walkable)
		if len(r.path) > 0 {
			return
		}
		if r.state == "wander" {
			r.wait("idle", now, 2)
			return
		}
	}
	if now < r.until {
		return
	}
	if r.sky.shelter() {
		r.path = refuge(r.pos, r.terrain, true, false)
		if len(r.path) == 0 {
			r.wait("idle", now, 6)
		} else {
			r.state = "wander"
		}
		return
	}
	home := r.home.center()
	if current := distance(r.pos, home); current > homeRadius {
		r.state = "return"
		r.path = route(r.pos, maxSteps, walkable, func(t tile, depth int) float64 {
			return current - distance(t.center(), home) - 0.01*float64(depth)
		})
		if len(r.path) == 0 || distance(r.path[len(r.path)-1].center(), home) >= current {
			r.wait("idle", now, 2)
		}
		return
	}
	switch choice := r.rng.IntN(10); {
	case r.sky.crepuscular && choice < 6:
		r.wait("graze", now, 2)
	case choice < 5:
		r.state = "wander"
		r.path = route(r.pos, 5, walkable, func(t tile, depth int) float64 {
			if depth < 2 || distance(t.center(), home) > homeRadius {
				return math.Inf(-1)
			}
			return r.rng.Float64()
		})
		if len(r.path) == 0 {
			r.wait("idle", now, 2)
		}
	case choice < 8:
		r.wait("graze", now, 3)
	default:
		r.wait("idle", now, 2)
	}
}

func (r *rabbit) escape(now, dt time.Duration, threat point, people []point, noisy bool, walkable func(tile) bool) {
	clearance := func(p point) float64 {
		_, d := nearest(p, people)
		if noisy {
			d = min(d, distance(p, r.heard))
		}
		return d
	}
	// Keep a route while it remains safe. If another player intercepts
	// the rabbit, replan on this tick, even halfway through a hop.
	intercepted := len(r.path) > 0 && clearance(r.path[0].center()) < min(clearance(r.pos), panicRadius)-0.5
	if r.state != "flee" || distance(r.threat, threat) > 1 || intercepted {
		r.path = nil
		r.retryAt = now
	}
	r.state = "flee"
	if len(r.path) == 0 && now >= r.retryAt {
		r.threat = threat
		before := clearance(r.pos)
		r.path = route(r.pos, 10, func(t tile) bool {
			return walkable(t) && clearance(t.center()) >= min(before, panicRadius)-0.5
		}, func(t tile, depth int) float64 {
			return clearance(t.center()) - 0.05*float64(depth)
		})
		if len(r.path) == 0 {
			r.retryAt = now + 250*time.Millisecond
			return
		}
	}
	r.pos, r.facing, r.path = travel(r.pos, r.facing, r.path, fleeSpeed*dt.Seconds(), walkable)
}

func (r *rabbit) location() point { return r.pos }
func (r *rabbit) due(now time.Duration) bool {
	return now >= r.until || (r.state != "idle" && r.state != "graze" && r.state != "cautious")
}
func (r *rabbit) relocate(t tile) {
	r.pos = t.center()
	r.path = nil
	r.state = "idle"
	r.until = 0
}

func (*rabbit) canSwim() bool       { return false }
func (*rabbit) sensesThreats() bool { return true }
func (r *rabbit) update(now, dt time.Duration, people, noises []point, g grid) {
	r.terrain = g
	if r.sky.Kind == "storm" && now%(17*time.Second) < dt {
		noises = append(noises, point{r.pos.X + 64, r.pos.Y})
	}
	r.step(now, dt, people, noises, g.walkable)
	r.terrain = nil
}
