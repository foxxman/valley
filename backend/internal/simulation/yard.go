package simulation

import (
	"time"

	"game/backend/internal/craft"
	"game/backend/internal/gather"
	"game/backend/internal/mapstate"
)

func (g grid) batch(t tile) mapstate.Batch {
	if c := g[region(t)]; c != nil {
		return c.batches[index(t)]
	}
	return mapstate.Batch{}
}

// Choose a new site only on bare land. Do not adopt somebody else's floor,
// equipment, or a spot in the one-tile buffer around an existing field.
func (w *world) yardSite(h *wanderer, kind string) *coordinate {
	v := h.mind
	var found coordinate
	_, ok := w.grid.find(h.pos.tile(), 2200, func(t tile) bool {
		if !w.grid.walkable(t) {
			return false
		}
		for _, n := range t.neighbours() {
			if v.Home != nil && distance(n.center(), v.Home.tile().center()) > 12 {
				continue
			}
			b := mapstate.Batch{Kind: kind, X: n.x, Y: n.y}
			free := true
			for _, cell := range b.Cells() {
				at := tile{cell.X, cell.Y}
				if v.Home != nil && distance(v.Home.tile().center(), at.center()) < 4 {
					free = false
					break
				}
				c := w.grid[region(at)]
				if c == nil || !w.grid.walkable(at) || w.grid.prop(at) != "" || c.cells[index(at)]&(covered|floored|vegetation|lit|buried|shards) != 0 {
					free = false
					break
				}
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						p := at.plus(dx, dy)
						if w.grid[region(p)] == nil || w.grid.crop(p) != "" || v.Plot != nil && v.Plot.tile() == p {
							free = false
						}
					}
				}
			}
			if free {
				found = coord(n)
				return true
			}
		}
		return false
	})
	if !ok {
		return nil
	}
	return &found
}

func (w *world) makeEquipment(h *wanderer, kind string, now time.Duration) bool {
	v := h.mind
	recipe, ok := craft.Find(kind)
	if !ok || v.Home == nil || v.Invited {
		return false
	}
	for _, cost := range recipe.Ingredients {
		if v.count(cost.Slug) < cost.Quantity {
			return w.harvest(h, cost.Slug, now)
		}
	}
	bench := v.Home.tile().plus(-1, 0)
	v.Task = "Мастерит для хозяйства"
	return w.approach(h, bench, now, order{action: "craft", kind: kind, target: bench, station: &craft.Station{X: bench.x, Y: bench.y}})
}

func (w *world) processHarvest(h *wanderer, now time.Duration) bool {
	v := h.mind
	at := h.pos.tile()
	fresh, dry := v.count("wheat-sheaf"), v.count("dry-sheaf")
	if v.Dryer == nil && v.Mill == nil && fresh+dry == 0 {
		return false
	}
	settled := v.Home != nil && !v.Invited && v.Role == "resident" && w.grid.prop(v.Home.tile().plus(-1, 0)) == "workbench" && now >= v.yardRetry
	work := func(t tile, action, kind, task string) bool {
		v.Task = task
		o := order{action: action, kind: kind, target: t}
		if action == "gather" && at == t {
			w.population.perform(h, o, now)
			return true
		}
		return w.approach(h, t, now, o)
	}
	wait := func() bool {
		v.Task = "Ждёт высыхания снопов"
		v.think = now + 5*time.Second
		return true
	}
	if v.Mill != nil {
		t := v.Mill.tile()
		b := w.grid.batch(t)
		if b.Kind == mapstate.Thresher {
			if b.Count > 0 {
				if v.bag.MainHand != "flail" {
					if v.count("flail") == 0 {
						return w.makeEquipment(h, "flail", now)
					}
					w.population.perform(h, order{action: "equip", kind: "flail"}, now)
					return true
				}
				return work(t, "gather", "yard-hit", "Молотит цепом")
			}
			if b.Done > 0 {
				return work(t, "gather", "yard-take", "Забирает зерно и солому")
			}
			if dry > 0 {
				return work(t, "gather", "yard-load", "Раскладывает снопы на току")
			}
		}
	}
	if dry > 0 {
		if settled && w.prepareMill(h, now) {
			return true
		}
		// Wait on the world clock, not on the shared SQL worker.
		if v.handDue == 0 || v.handAt != at || now > v.handDue+time.Second {
			v.handAt, v.handDue = at, now+gather.HandThreshTime
			v.Task = "Молотит вручную"
			v.think = v.handDue
			return true
		}
		if now < v.handDue {
			return true
		}
		v.handDue = 0
		return work(at, "gather", "hand-thresh", "Молотит вручную")
	}
	if v.Dryer != nil {
		t := v.Dryer.tile()
		if w.grid[region(t)] == nil {
			return false
		}
		b := w.grid.batch(t)
		if b.Count > 0 {
			if now.Milliseconds() >= b.Due {
				return work(t, "gather", "yard-take", "Забирает сухие снопы")
			}
			if settled && w.prepareMill(h, now) {
				return true
			}
			// A stored seed can start a new crop while this batch dries.
			if v.count("wheat-grain") == 0 || fresh > 0 {
				return wait()
			}
			return false
		}
		if b.Kind == mapstate.Rack {
			if fresh > 0 {
				return work(t, "gather", "yard-load", "Развешивает снопы")
			}
			return false
		}
		if w.grid.prop(t) != "" || fresh == 0 {
			v.Dryer = nil
		}
	}
	if fresh == 0 {
		return false
	}
	kind := mapstate.Stook
	if settled {
		kind = mapstate.Rack
	}
	if v.Dryer == nil {
		v.Dryer = w.yardSite(h, kind)
	}
	if v.Dryer == nil {
		v.farmRetry = now + 15*time.Second
		return false
	}
	if settled {
		if v.count(kind) == 0 {
			if w.makeEquipment(h, kind, now) {
				return true
			}
		} else {
			return work(v.Dryer.tile(), "place", kind, "Ставит сушильную стойку")
		}
	}
	return work(v.Dryer.tile(), "place", "wheat-sheaf", "Ставит суслон")
}

func (w *world) prepareMill(h *wanderer, now time.Duration) bool {
	v := h.mind
	if v.Mill == nil {
		v.Mill = w.yardSite(h, mapstate.Thresher)
	}
	if v.Mill == nil {
		return false
	}
	t := v.Mill.tile()
	if w.grid[region(t)] == nil {
		return false
	}
	if v.bag.MainHand != "flail" && v.count("flail") == 0 {
		return w.makeEquipment(h, "flail", now)
	}
	if w.grid.prop(t) == mapstate.Thresher {
		return false
	}
	b := mapstate.Batch{Kind: mapstate.Thresher, X: t.x, Y: t.y}
	place := func(p tile, k string) bool {
		if v.count(k) == 0 {
			return w.makeEquipment(h, k, now)
		}
		v.Task = "Строит ток"
		return w.approach(h, p, now, order{action: "place", kind: k, target: p})
	}
	for _, c := range b.Cells() {
		p := tile{c.X, c.Y}
		if w.grid.prop(p) != "" || w.grid.has(p, buried) {
			v.Mill = nil
			v.yardRetry = now + time.Minute
			return false
		}
		if !w.grid.has(p, floored) {
			return place(p, "wood-floor")
		}
	}
	return place(t, mapstate.Thresher)
}
