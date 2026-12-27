package simulation

import (
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"game/backend/internal/game"
	"game/backend/internal/mapstate"
	"game/backend/internal/realtime"
)

type View struct {
	Person   *profile `json:"person,omitempty"`
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Behavior string   `json:"behavior,omitempty"`
	point
	Facing string `json:"facing"`
	State  string `json:"state"`
	Target *point `json:"target,omitempty"`
}

type actor interface {
	kind() string
	update(time.Duration, time.Duration, []point, []point, grid)
	canSwim() bool
	sensesThreats() bool
	location() point
	relocate(tile)
	due(time.Duration) bool
	view() View
}

type resident struct {
	actor
	updated time.Duration
	origin  chunk
}

type world struct {
	population       *population
	game             game.Game
	forecast         climate
	weatherAt        time.Duration
	syncAt           time.Duration
	doors            map[tile]time.Duration
	grid             grid
	wanted           map[chunk]bool
	centers          map[chunk]bool
	actors           map[string]*resident
	loading, discard bool
	replay           []change
	revision         int64
	retryAt, sendAt  time.Duration
	last             map[*realtime.Client][]View
}

func newWorld(g game.Game) *world {
	return &world{game: g, doors: make(map[tile]time.Duration), grid: make(grid), actors: make(map[string]*resident), last: make(map[*realtime.Client][]View)}
}

const radius = mapstate.Radius

func around(center chunk, r int, visit func(chunk)) {
	for y := center.y - r; y <= center.y+r; y++ {
		for x := center.x - r; x <= center.x+r; x++ {
			visit(chunk{x, y})
		}
	}
}

func (w *world) advance(now time.Duration, players map[string]observer, edits []change, reset bool, ready *windowResult) *windowRequest {
	people := make(map[chunk][]point)
	centers := make(map[chunk]bool)
	for _, p := range players {
		c := region(p.tile())
		people[c] = append(people[c], p.point)
		centers[c] = true
	}
	if !maps.Equal(centers, w.centers) {
		w.centers = centers
		w.wanted = make(map[chunk]bool)
		for c := range centers {
			around(c, radius, func(k chunk) { w.wanted[k] = true })
		}
		for c := range w.grid {
			if !w.wanted[c] {
				delete(w.grid, c)
			}
		}
	}
	wanted := w.wanted
	sounds := make(map[chunk][]point)
	for _, e := range edits {
		if w.revision != 0 && e.cell.Revision != w.revision+1 {
			reset = true
		}
		w.revision = e.cell.Revision
		if e.strike {
			p := tile{e.cell.X, e.cell.Y}
			c := region(p)
			sounds[c] = append(sounds[c], p.center())
		}
		w.grid.apply(e)
		if w.loading {
			w.replay = append(w.replay, e)
		}
	}
	// Out-of-order commits or a full mailbox: reload from a fresh MVCC snapshot.
	if reset || len(w.replay) > 256 {
		clear(w.grid)
		w.discard = w.loading
		w.replay = nil
	}
	if ready != nil {
		if ready.err != nil {
			slog.Warn("simulation terrain", "game", w.game.ID, "err", ready.err)
			w.retryAt = now + time.Second
		} else if !w.discard {
			for _, e := range w.replay {
				ready.grid.apply(e)
			}
			for c, data := range ready.grid {
				if wanted[c] {
					w.grid[c] = data
				}
			}
			for c := range ready.grid {
				if wanted[c] {
					w.populate(c)
				}
			}
		}
		w.loading, w.discard, w.replay = false, false, nil
	}
	// Use one pre-movement snapshot for all rabbits. Only real players
	// determine which windows to load, even when a wanderer crosses chunks.
	for _, a := range w.actors {
		if a.kind() != "human" {
			continue
		}
		pos := a.location()
		if c := region(pos.tile()); w.grid.passable(pos.tile(), a.canSwim()) {
			people[c] = append(people[c], pos)
		}
	}
	w.update(now, people, sounds, wanted, players)
	if !w.loading && now >= w.retryAt && len(w.grid) < len(wanted) {
		for center := range centers {
			req := &windowRequest{window: mapstate.Window{CX: center.x, CY: center.y}}
			around(center, radius, func(c chunk) {
				if w.grid[c] == nil {
					req.missing = append(req.missing, c)
				}
			})
			if len(req.missing) > 0 {
				w.loading = true
				return req
			}
		}
	}
	return nil
}

func (w *world) update(now time.Duration, people, sounds map[chunk][]point, wanted map[chunk]bool, players map[string]observer) {
	if w.forecast.Kind == "" || now >= w.weatherAt {
		w.weatherAt = now.Truncate(time.Second) + time.Second
		w.forecast = weatherAt(w.game.WorldSeed, now)
	}
	visible := make([]actor, 0, len(w.actors))
	send := now >= w.sendAt
	var nearby, noises []point
	for id, a := range w.actors {
		pos := a.location()
		c := region(pos.tile())
		if h, ok := a.actor.(*wanderer); ok && h.mind != nil && w.grid[c] == nil {
			w.background(h, now)
			continue
		}
		if !wanted[c] && !wanted[a.origin] {
			delete(w.actors, id)
			continue
		}
		if w.grid[c] == nil && !wanted[c] && w.grid[a.origin] != nil {
			delete(w.actors, id)
			w.populate(a.origin)
			continue
		}
		if w.grid[c] == nil {
			continue
		}
		if !w.grid.passable(pos.tile(), a.canSwim()) {
			// A newly placed object wins. Find the closest free ring, never walk through it.
			found := false
			for r := 1; r <= 3 && !found; r++ {
				t := pos.tile()
				for x := -r; x <= r && !found; x++ {
					for y := -r; y <= r; y++ {
						to := tile{t.x + x, t.y + y}
						if w.grid.passable(to, a.canSwim()) {
							a.relocate(to)
							c = region(to)
							found = true
							break
						}
					}
				}
			}
			if !found {
				continue
			}
		}
		nearby, noises = nearby[:0], noises[:0]
		if a.sensesThreats() {
			around(c, 1, func(k chunk) { nearby = append(nearby, people[k]...); noises = append(noises, sounds[k]...) })
		}
		dt := now - a.updated
		// A stimulus interrupts a scheduled wait. Unobserved movement runs at 10 Hz.
		urgent := len(nearby)+len(noises) > 0
		if urgent || (a.due(now) && (a.updated == 0 || dt >= 95*time.Millisecond)) {
			switch v := a.actor.(type) {
			case *wanderer:
				v.sky = w.forecast
			case *rabbit:
				v.sky = w.forecast
			}
			before := a.view().State
			if h, ok := a.actor.(*wanderer); ok && h.mind != nil {
				w.livePerson(h, now, min(dt, 125*time.Millisecond))
			} else {
				a.update(now, min(dt, 125*time.Millisecond), nearby, noises, w.grid)
			}
			a.updated = now
			if urgent && before != a.view().State {
				send = true
			}
		}
		visible = append(visible, a.actor)
	}
	if send {
		views := make(map[chunk][]View)
		for _, a := range visible {
			v := a.view()
			k := region(v.tile())
			views[k] = append(views[k], v)
		}
		w.publish(now, views, players)
		w.sendAt = now + 95*time.Millisecond
	}
}

// Share a sorted view among clients in the same chunk. A full snapshot
// can be dropped under backpressure without losing spawns or removals.
func (w *world) publish(now time.Duration, views map[chunk][]View, players map[string]observer) {
	next := make(map[*realtime.Client][]View, len(players))
	lists := make(map[chunk][]View)
	packets := make(map[chunk]realtime.Envelope)
	for _, p := range players {
		center := region(p.tile())
		list, ok := lists[center]
		if !ok {
			list = make([]View, 0)
			around(center, radius, func(c chunk) { list = append(list, views[c]...) })
			slices.SortFunc(list, func(a, b View) int { return strings.Compare(a.ID, b.ID) })
			lists[center] = list
		}
		next[p.client] = list
		if prev, seen := w.last[p.client]; seen && now < w.syncAt && slices.EqualFunc(prev, list, sameView) {
			continue
		}
		env, ok := packets[center]
		if !ok {
			var err error
			env, err = realtime.NewEnvelope("npc_snapshot", p.room, struct {
				Sky  climate `json:"sky"`
				Tick int64   `json:"tick"`
				NPCs []View  `json:"npcs"`
			}{w.forecast, now.Milliseconds(), list})
			if err != nil {
				continue
			}
			packets[center] = env
		}
		env.Room = p.room
		p.client.Send(env)
	}
	if now >= w.syncAt {
		w.syncAt = now + 5*time.Second
	}
	w.last = next
}

func sameView(a, b View) bool {
	if a.Person != nil && b.Person != nil && *a.Person == *b.Person {
		a.Person = b.Person
	}
	if a.Target != nil && b.Target != nil && *a.Target == *b.Target {
		a.Target = b.Target
	}
	return a == b
}
