package simulation

import (
	"game/backend/internal/mapstate"
	"time"
)

func (c *terrain) plant(i int, name string) {
	if name == "" {
		return
	}
	if !mapstate.Field(name) {
		c.cells[i] |= vegetation
	}
	if name == "wild-wheat" || mapstate.Field(name) {
		if c.fields == nil {
			c.fields = map[int]string{}
		}
		c.fields[i] = name
	}
}
func (g grid) crop(t tile) string {
	if c := g[region(t)]; c != nil {
		return c.fields[index(t)]
	}
	return ""
}
func (g grid) arable(t tile) bool {
	if !g.walkable(t) || g.crop(t) != "" {
		return false
	}
	for y := -1; y <= 1; y++ {
		for x := -1; x <= 1; x++ {
			n := t.plus(x, y)
			c := g[region(n)]
			if c == nil || c.cells[index(n)]&(solid|tree|vegetation|shards|covered|floored|buried|lit|deck) != 0 || g.prop(n) != "" {
				return false
			}
		}
	}
	return true
}

// Keep a four-grain seed reserve plus twelve free grains and six straw.
func (w *world) farm(h *wanderer, now time.Duration) bool {
	v := h.mind
	if now < v.farmRetry || v.Body.Food <= 55 {
		return false
	}
	if w.processHarvest(h, now) {
		return true
	}
	if v.count("wheat-grain") >= 16 && v.count("straw") >= 6 {
		return false
	}
	at := h.pos.tile()
	act := func(t tile, kind, task string) bool {
		v.Task = task
		if at == t || distance(at.center(), t.center()) == 1 {
			w.population.perform(h, order{action: "gather", kind: kind, target: t}, now)
			return true
		}
		return w.approach(h, t, now, order{action: "gather", kind: kind, target: t})
	}
	var state string
	if v.Plot != nil {
		t := v.Plot.tile()
		if w.grid[region(t)] == nil {
			return false
		}
		state = w.grid.crop(t)
		switch state {
		case "wheat-ripe":
			return act(t, "reap", "Жнёт пшеницу")
		case "wheat-sown", "wheat-sprout", "wheat-heading":
			if v.Home == nil {
				v.Task = "Присматривает за посевом"
				path, _ := w.grid.find(at, 2000, func(n tile) bool { return distance(n.center(), t.center()) <= 3 && w.grid.walkable(n) })
				h.setPath(path)
				v.think = now + 5*time.Second
				return true
			}
			return false
		case "tilled", "stubble":
		default:
			if !w.grid.arable(t) {
				v.Plot = nil
				return false
			}
		}
	}
	if v.count("wheat-grain") == 0 {
		path, ok := w.grid.find(at, 3000, func(n tile) bool {
			return w.grid.crop(n) == "wild-wheat" && w.grid.walkable(n) && w.grid.prop(n) == "" && !w.grid.has(n, floored) && !w.grid.has(n, buried)
		})
		if !ok {
			v.farmRetry = now + 30*time.Second
			return false
		}
		if len(path) == 0 {
			return act(at, "wild-wheat", "Собирает зерно")
		}
		v.Task = "Идёт за дикой пшеницей"
		h.setPath(path)
		return true
	}
	if state == "tilled" {
		return act(v.Plot.tile(), "sow", "Сеет пшеницу")
	}
	if v.bag.MainHand != "wood-hoe" && v.bag.MainHand != "stone-hoe" {
		o := order{action: "equip", kind: "wood-hoe"}
		if v.slot(o.kind) < 0 {
			if v.count("wood") < 3 {
				return w.harvest(h, "wood", now)
			}
			o.action = "craft"
		}
		v.Task = "Готовит мотыгу"
		w.population.perform(h, o, now)
		return true
	}
	if v.Plot == nil {
		path, ok := w.grid.find(at, 2500, func(n tile) bool {
			return (v.Home == nil || distance(n.center(), v.Home.tile().center()) <= 14) && w.grid.arable(n)
		})
		if !ok {
			v.farmRetry = now + 30*time.Second
			return false
		}
		plot := coord(at)
		if len(path) > 0 {
			plot = coord(path[len(path)-1])
		}
		v.Plot = &plot
	}
	if state == "stubble" {
		return act(v.Plot.tile(), "clear-stubble", "Убирает стерню")
	}
	return act(v.Plot.tile(), "till", "Вспахивает землю")
}
