package simulation

import (
	"math/rand/v2"
	"time"
)

const humanSpeed = 160 // px/s, matching the default player

// A role, not a home territory. The spawn chunk only identifies the
// temporary population slot while the human travels across the active map.
type wanderer struct {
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
		h.path = stroll(start, g, h.rng)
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
	if g.swimming(h.pos.tile()) {
		speed *= 0.5
	}
	from := h.pos.tile()
	h.pos, h.facing, h.path = travel(h.pos, h.facing, h.path, speed*dt.Seconds(), func(t tile) bool {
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
