package simulation

import (
	"context"
	"game/backend/internal/mapstate"
	"game/backend/internal/vitals"
	"math"
	"slices"
	"time"
)

// The public card is rounded to avoid broadcasting subpixel changes at rest.
type profile struct {
	Name    string `json:"name"`
	Task    string `json:"task"`
	Color   int    `json:"color"`
	Hand    string `json:"hand"`
	HP      int    `json:"health"`
	Food    int    `json:"food"`
	Fatigue int    `json:"fatigue"`
	Stamina int    `json:"stamina"`
	Max     int    `json:"max"`
	Wood    int    `json:"wood"`
	Stone   int    `json:"stone"`
	HasHome bool   `json:"hasHome"`
	Rest    string `json:"rest"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
}

func (v *person) profile() *profile {
	b := v.Body
	return &profile{v.Name, v.Task, v.Color, v.bag.MainHand, int(math.Round(b.Health)), int(math.Round(b.Food)), int(math.Round(b.Fatigue)), int(math.Round(b.Stamina)), int(b.Capacity()), v.count("wood"), v.count("stone"), v.Home != nil, v.Rest.Kind, v.Rest.X, v.Rest.Y}
}

func (g grid) prop(t tile) string {
	if c := g[region(t)]; c != nil {
		return c.props[index(t)]
	}
	return ""
}
func (t tile) plus(dx, dy int) tile { return tile{t.x + dx, t.y + dy} }
func (t tile) neighbours() [4]tile {
	return [4]tile{t.plus(1, 0), t.plus(-1, 0), t.plus(0, 1), t.plus(0, -1)}
}

// Bounded search for a reachable interaction cell, never the solid object.
// Doors use the simulation's existing open/close protocol.
func (g grid) find(start tile, limit int, match func(tile) bool) ([]tile, bool) {
	if match(start) {
		return nil, true
	}
	prev := map[tile]tile{start: start}
	q := []tile{start}
	for i := 0; i < len(q) && i < limit; i++ {
		t := q[i]
		for _, n := range t.neighbours() {
			if _, ok := prev[n]; ok || (!g.canStep(t, n) && !g.closed(n)) {
				continue
			}
			prev[n] = t
			if match(n) {
				path := []tile{}
				for a := n; a != start; a = prev[a] {
					path = append(path, a)
				}
				slices.Reverse(path)
				return path, true
			}
			q = append(q, n)
		}
	}
	return nil, false
}
func (h *wanderer) setPath(path []tile) {
	if len(path) > 0 && h.pos != h.pos.tile().center() {
		path = append([]tile{h.pos.tile()}, path...)
	}
	h.path = path
}
func (v *person) night(now time.Duration) (bool, time.Duration) {
	const day = 24 * time.Minute
	local := (now + 8*time.Minute - time.Duration(v.Offset)*time.Second) % day
	if local >= 22*time.Minute {
		return true, now + day - local + 6*time.Minute
	}
	if local < 6*time.Minute {
		return true, now + 6*time.Minute - local
	}
	return false, 0
}
func (w *world) wake(h *wanderer) {
	v := h.mind
	w.population.Needs.Release(w.game.ID, h.id)
	v.Rest = vitals.Rest{}
	v.Wake = 0
	v.reserved = nil
	v.think = 0
	h.state = "idle"
}
func (w *world) rest(h *wanderer, kind string, t tile, comfort int, now time.Duration) {
	v := h.mind
	h.path = nil
	h.state = "idle"
	v.Rest = vitals.Rest{Kind: kind, X: t.x, Y: t.y, Comfort: comfort, Start: v.Body.Fatigue}
	v.Task = "Отдыхает"
	if kind != "sit" && kind != "chair" && kind != "campfire" {
		v.Task = "Спит"
		if night, morning := v.night(now); night {
			v.Wake = morning
		} else {
			v.Wake = now + 2*time.Minute
		}
	}
}
func (w *world) metabolism(h *wanderer, now time.Duration) {
	v := h.mind
	if v.updated == 0 {
		v.updated = now
		return
	}
	elapsed := now - v.updated
	v.updated = now
	at := h.pos.tile()
	if v.Rest.Kind != "" {
		if night, morning := v.night(now); night && v.Wake > 0 {
			v.Wake = morning
		}
		if v.Wake > 0 && now >= v.Wake || v.Wake == 0 && v.Body.Stamina >= v.Body.Capacity()*.8 || v.Wake > 0 && v.Body.Fatigue <= 30 && v.Wake-now <= 2*time.Minute && !isNight(v, now) {
			w.wake(h)
		}
	}
	for left := elapsed.Seconds(); left > 0; left -= .25 {
		v.Body.Advance(min(left, .25), &v.Rest, h.state == "walk" || h.state == "swim", false, w.grid.swimming(at))
	}
}
func isNight(v *person, now time.Duration) bool { night, _ := v.night(now); return night }

func (w *world) background(h *wanderer, now time.Duration) {
	v := h.mind
	if v.busy || now-v.updated < 2*time.Second {
		return
	}
	h.state = "idle"
	h.path = nil
	if v.reserved != nil {
		w.wake(h)
	}
	w.metabolism(h, now)
	if v.Rest.Kind == "" && (isNight(v, now) || v.Body.Fatigue >= 85) {
		w.rest(h, "sleep", h.pos.tile(), 0, now)
	}
}
func (w *world) livePerson(h *wanderer, now, dt time.Duration) {
	v := h.mind
	if v.uid == "" {
		if !v.busy && now >= v.think {
			v.think = now + 5*time.Second
			w.population.initialize(h)
		}
		return
	}
	w.metabolism(h, now)
	if v.busy {
		return
	}
	at := h.pos.tile()
	if v.Rest.Kind != "" {
		if v.reserved != nil && (w.grid.prop(*v.reserved) != v.Rest.Kind || w.grid.has(*v.reserved, buried)) {
			w.wake(h)
		} else {
			return
		}
	}
	if v.reserved != nil && now > v.arrival {
		w.wake(h)
		h.path = nil
	}
	if len(h.path) > 0 {
		if v.Body.Stamina < 12 && !w.grid.swimming(at) {
			w.wake(h)
			w.rest(h, "sit", at, 0, now)
			return
		}
		if w.grid.closed(h.path[0]) {
			if v.blocked == 0 {
				v.blocked = now
			}
			if now-v.blocked > 4*time.Second {
				h.path = nil
				v.blocked = 0
				w.wake(h)
			}
			return
		}
		v.blocked = 0
		h.update(now, dt, nil, nil, w.grid)
		h.until = 0
		if len(h.path) == 0 && v.Task == "Путешествует" {
			v.think = now + 2*time.Second
		}
		return
	}
	if now < v.think && !isNight(v, now) {
		return
	}
	v.think = now + time.Second
	if v.Bed != nil && w.grid[region(v.Bed.tile())] != nil && !mapstate.Bed(w.grid.prop(v.Bed.tile())) {
		v.Bed = nil
		if v.Invited {
			v.Invited = false
			v.Home = nil
			v.Role = "wanderer"
		}
	}
	if w.grid.swimming(at) {
		path, ok := w.grid.find(at, 5000, w.grid.walkable)
		if ok {
			h.setPath(path)
			v.Task = "Плывёт к берегу"
		}
		return
	}
	if v.reserved != nil {
		w.arrive(h, now)
		return
	}
	if !isNight(v, now) && v.Body.Food <= 55 && w.forage(h, now) {
		return
	}
	if isNight(v, now) || v.Body.Fatigue >= 80 || v.Body.Stamina < 15 {
		w.seekRest(h, now)
		return
	}
	if v.Role == "resident" && w.build(h, now) {
		return
	}
	if !h.sky.shelter() && w.farm(h, now) {
		return
	}
	if h.sky.shelter() && !w.grid.has(at, covered) {
		if path := refuge(h.pos, w.grid, true, true); len(path) > 0 {
			h.setPath(path)
			v.Task = "Ищет укрытие"
			return
		}
	}
	if v.Home != nil {
		v.Task = "Рядом с домом"
		path, _ := w.grid.find(at, 6000, func(t tile) bool { return distance(t.center(), v.Home.tile().center()) <= 2 && w.grid.walkable(t) })
		h.setPath(path)
		v.think = now + 4*time.Second
		return
	}
	w.roam(h)
}

func (w *world) roam(h *wanderer) {
	v := h.mind
	at := h.pos.tile()
	// Keep a distant bearing over several shorter legs.
	if v.Destination == nil || distance(at.center(), v.Destination.tile().center()) < 6 {
		dx, dy := h.rng.IntN(141)-70, h.rng.IntN(141)-70
		if dx*dx+dy*dy < 40*40 {
			if dx < 0 {
				dx -= 40
			} else {
				dx += 40
			}
		}
		goal := coord(at.plus(dx, dy))
		v.Destination = &goal
	}
	dest := v.Destination.tile()
	remaining := distance(at.center(), dest.center())
	path, ok := w.grid.find(at, 3600, func(t tile) bool {
		return w.grid.walkable(t) && distance(t.center(), dest.center()) <= max(2, remaining-20)
	})
	if !ok {
		v.Destination = nil
		path = stroll(at, w.grid, h.rng)
	}
	h.setPath(path[:min(32, len(path))])
	v.Task = "Путешествует"
}

func (w *world) forage(h *wanderer, now time.Duration) bool {
	at := h.pos.tile()
	path, ok := w.grid.find(at, 3000, func(t tile) bool {
		return w.grid.has(t, berries) && w.grid.walkable(t) && w.grid.prop(t) == "" && !w.grid.has(t, lit) && !w.grid.has(t, floored) && !w.grid.has(t, buried)
	})
	if !ok {
		return false
	}
	h.mind.Task = "Собирает ягоды"
	if len(path) > 0 {
		h.setPath(path)
	} else {
		w.population.perform(h, order{action: "gather", kind: "berries", target: at}, now)
	}
	return true
}

func (w *world) seekRest(h *wanderer, now time.Duration) {
	v := h.mind
	at := h.pos.tile()
	if now >= v.retrySeat && (isNight(v, now) || v.Body.Fatigue >= 80) {
		for y := -14; y <= 14; y++ {
			for x := -14; x <= 14; x++ {
				if !mapstate.Bed(w.grid.prop(at.plus(x, y))) {
					continue
				}
				p := w.population
				v.busy = true
				uid := v.uid
				p.tasks <- func(ctx context.Context) completion {
					allowed := map[tile]bool{}
					rows, err := p.Pool.Query(ctx, `SELECT x,y FROM bed_access WHERE game_id=$1 AND x BETWEEN $2 AND $3 AND y BETWEEN $4 AND $5 AND (occupant=$6 OR occupant IS NULL AND (public OR owner_id=$6))`, p.game, at.x-14, at.x+14, at.y-14, at.y+14, uid)
					if err == nil {
						for rows.Next() {
							var t tile
							if rows.Scan(&t.x, &t.y) == nil {
								allowed[t] = true
							}
						}
						rows.Close()
					}
					return func() {
						v.busy = false
						if w.grid[region(h.pos.tile())] != nil {
							w.chooseRest(h, now, allowed)
						}
					}
				}
				return
			}
		}
	}
	w.chooseRest(h, now, nil)
}

func (w *world) chooseRest(h *wanderer, now time.Duration, allowed map[tile]bool) {
	v := h.mind
	at := h.pos.tile()
	sleep := isNight(v, now) || v.Body.Fatigue >= 80
	try := func(t tile) bool {
		path, ok := w.grid.find(at, 7000, func(a tile) bool { return distance(a.center(), t.center()) == 1 && w.grid.walkable(a) })
		// Unverified beds can only be reserved after checking access on arrival.
		if !ok || (!mapstate.Bed(w.grid.prop(t)) || allowed[t]) && !w.population.Needs.Reserve(w.game.ID, h.id, t.x, t.y) {
			return false
		}
		v.reserved = &t
		v.arrival = now + 40*time.Second
		v.Task = "Идёт отдыхать"
		h.setPath(path)
		return true
	}
	if sleep && v.Bed != nil && now >= v.retrySeat && mapstate.Bed(w.grid.prop(v.Bed.tile())) && try(v.Bed.tile()) {
		return
	}
	if now >= v.retrySeat {
		var choices []tile
		for y := -14; y <= 14; y++ {
			for x := -14; x <= 14; x++ {
				t := at.plus(x, y)
				k := w.grid.prop(t)
				if w.grid.has(t, buried) {
					continue
				}
				if sleep && (allowed[t] && mapstate.Bed(k) || k == "sleeping-bag" || k == "straw-mat") || !sleep && (k == "chair" || k == "campfire") {
					choices = append(choices, t)
				}
			}
		}
		score := func(t tile) float64 {
			n := distance(at.center(), t.center())
			if mapstate.Bed(w.grid.prop(t)) {
				n -= 6
			}
			return n
		}
		slices.SortFunc(choices, func(a, b tile) int {
			if score(a) < score(b) {
				return -1
			}
			if score(a) > score(b) {
				return 1
			}
			return 0
		})
		for _, t := range choices[:min(len(choices), 8)] {
			if try(t) {
				return
			}
		}
	}
	if sleep {
		if !w.grid.has(at, covered) && v.Task != "Ищет ночлег" {
			if path := refuge(h.pos, w.grid, true, true); len(path) > 0 {
				h.setPath(path)
				v.Task = "Ищет ночлег"
				return
			}
		}
		w.rest(h, "sleep", at, 0, now)
	} else {
		w.rest(h, "sit", at, 0, now)
	}
}
func (w *world) arrive(h *wanderer, now time.Duration) {
	p := w.population
	v := h.mind
	t := *v.reserved
	if distance(h.pos.tile().center(), t.center()) != 1 {
		w.wake(h)
		return
	}
	v.busy = true
	uid := v.uid
	p.tasks <- func(ctx context.Context) completion {
		kind, comfort, err := mapstate.RestSite(ctx, p.Pool, p.game, t.x, t.y)
		allowed := true
		if err == nil && mapstate.Bed(kind) {
			err = p.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM bed_access WHERE game_id=$1 AND x=$2 AND y=$3 AND (occupant=$4 OR (owner_id=$4 OR public) AND occupant IS NULL))`, p.game, t.x, t.y, uid).Scan(&allowed)
		}
		return func() {
			v.busy = false
			if v.reserved == nil || err != nil || !allowed || kind == "" || w.grid.prop(t) != kind || distance(h.pos.tile().center(), t.center()) != 1 || !p.Needs.Reserve(p.game, h.id, t.x, t.y) {
				w.wake(h)
				v.retrySeat = now + time.Minute
				return
			}
			w.rest(h, kind, t, comfort, now)
		}
	}
}
