package simulation

import (
	"math/rand/v2"
	"time"
)

const humanSpeed = 160 // px/s, matching the default player

// The spawn chunk identifies the same person throughout their travels.
type wanderer struct {
	mind          *person
	sky           climate
	id            string
	pos           point
	facing, state string
	path          []tile
	until         time.Duration
	rng           *rand.Rand
}

func (*wanderer) canSwim() bool       { return true }
func (*wanderer) sensesThreats() bool { return false }

func (h *wanderer) location() point { return h.pos }

func (h *wanderer) relocate(t tile) {
	h.pos = t.center()
	h.path = nil
	h.state = "idle"
	h.until = 0
}

func (h *wanderer) due(now time.Duration) bool { return now >= h.until }

func (*wanderer) kind() string { return "human" }

func (h *wanderer) view() View {
	v := View{ID: h.id, Kind: h.kind(), Behavior: "wanderer", point: h.pos, Facing: h.facing, State: h.state}
	if len(h.path) > 0 {
		goal := h.path[len(h.path)-1].center()
		v.Target = &goal
	}
	if h.mind != nil {
		v.Behavior = h.mind.Role
		v.Person = h.mind.profile()
	}
	return v
}

func (h *wanderer) rest(now time.Duration) {
	h.state = "idle"
	h.until = now + time.Duration(3+h.rng.IntN(13))*time.Second
}

func (h *wanderer) update(now, dt time.Duration, _, _ []point, g grid) {
	if len(h.path) == 0 {
		if h.until == 0 {
			h.rest(now)
			return
		}
		if !h.due(now) {
			return
		}
		start := h.pos.tile()
		if h.sky.shelter() || g.has(start, covered) {
			h.path = refuge(h.pos, g, h.sky.shelter(), true)
		} else {
			h.path = stroll(start, g, h.rng)
		}
		// If a new obstacle interrupted a step, centre before changing axes.
		if len(h.path) > 0 && h.pos != start.center() {
			h.path = append([]tile{start}, h.path...)
		}
		if len(h.path) == 0 {
			h.rest(now)
			return
		}
	}
	speed := float64(humanSpeed)
	if g.closed(h.path[0]) {
		h.state = "idle"
		return
	}
	if h.sky.Kind == "fog" {
		speed *= 0.7
	}
	if g.swimming(h.pos.tile()) {
		speed *= 0.5
		if h.mind != nil && h.mind.Body.Stamina == 0 {
			speed *= .5
		}
	}
	// Stop on the approach tile until the door commit reaches the grid.
	pixels := speed * dt.Seconds()
	if len(h.path) > 1 && g.closed(h.path[1]) {
		remaining := distance(h.pos, h.path[0].center()) * pixelsPerTile
		if remaining == 0 {
			h.path = h.path[1:]
			h.state = "idle"
			return
		}
		pixels = min(pixels, remaining)
	}
	from := h.pos.tile()
	h.pos, h.facing, h.path = travel(h.pos, h.facing, h.path, pixels, func(t tile) bool {
		ok := g.canStep(from, t)
		from = t
		return ok
	})
	switch {
	case len(h.path) == 0:
		h.rest(now)
	case g.swimming(h.pos.tile()):
		h.state = "swim"
	default:
		h.state = "walk"
	}
}
