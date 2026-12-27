package simulation

import (
	"context"
	"time"
)

type doorAction struct {
	at   tile
	kind string
	open bool
}

// Only close doors opened by this simulation. Keep the passage clear
// until the last actor has crossed. Player collision is checked at commit.
func (w *world) nextDoor(now time.Duration) (doorAction, bool) {
	action := func(at tile, open bool) doorAction {
		kind := "wood-door"
		if w.grid.has(at, vertical) {
			kind += "-v"
		}
		if !open {
			kind += "-open"
		}
		return doorAction{at, kind, open}
	}
	for t, after := range w.doors {
		if now < after {
			continue
		}
		if !w.grid.has(t, doorway) || w.grid.closed(t) {
			delete(w.doors, t)
			continue
		}
		occupied := false
		for _, a := range w.actors {
			if distance(a.location(), t.center()) < 0.95 {
				occupied = true
				break
			}
			if h, ok := a.actor.(*wanderer); ok && len(h.path) > 0 && h.path[0] == t {
				occupied = true
				break
			}
		}
		if !occupied {
			return action(t, false), true
		}
	}
	for _, a := range w.actors {
		if h, ok := a.actor.(*wanderer); ok && len(h.path) > 0 && w.grid.closed(h.path[0]) && distance(h.pos, h.path[0].center()) <= 1.01 {
			return action(h.path[0], true), true
		}
	}
	return doorAction{}, false
}

type doorHandler func(context.Context, string, int, int, string) bool
