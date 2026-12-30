package simulation

import (
	"game/backend/internal/craft"
	"game/backend/internal/mapstate"
	"time"
)

type part struct {
	x, y int
	kind string
}

var cabin = func() []part {
	plan := []part{{-1, 0, "workbench"}}
	for y := -1; y <= 1; y++ {
		for x := -1; x <= 1; x++ {
			plan = append(plan, part{x, y, "wood-floor"})
		}
	}
	for x := -2; x <= 2; x++ {
		kind := "wood-wall"
		if x == 0 {
			kind = "window"
		}
		plan = append(plan, part{x, -2, kind})
		if x != 0 {
			plan = append(plan, part{x, 2, "wood-wall"})
		}
	}
	for y := -1; y <= 1; y++ {
		plan = append(plan, part{-2, y, "wood-wall-v"}, part{2, y, "wood-wall-v"})
	}
	return append(plan, part{0, 2, "wood-door"}, part{0, 0, "roof-tile"}, part{-1, -1, "bed"}, part{1, -1, "stove"}, part{1, 0, "table"}, part{1, 1, "chair"}, part{-1, 1, "wardrobe"})
}()

const cabinRoof = "-1,-1;-1,0;-1,1;0,-1;0,0;0,1;1,-1;1,0;1,1"

func (w *world) site(t tile) bool {
	for y := -3; y <= 3; y++ {
		for x := -3; x <= 3; x++ {
			c := t.plus(x, y)
			if w.grid.crop(c) != "" || w.grid.prop(c) != "" || w.grid.has(c, covered) || w.grid.has(c, lit) || w.grid.has(c, floored) || w.grid.has(c, buried) {
				return false
			}
			if x >= -2 && x <= 2 && y >= -2 && y <= 2 && (!w.grid.walkable(c) || w.grid.has(c, bloom) || w.grid.has(c, berries)) {
				return false
			}
		}
	}
	if !w.grid.walkable(t.plus(0, 3)) {
		return false
	}
	for _, h := range w.population.people {
		if h.mind.Home != nil && distance(h.mind.Home.tile().center(), t.center()) < 9 {
			return false
		}
	}
	return true
}
func (w *world) approach(h *wanderer, target tile, now time.Duration, o order) bool {
	path, ok := w.grid.find(h.pos.tile(), 9000, func(t tile) bool {
		if o.kind == "roof-tile" && o.action == "place" {
			return t == target
		}
		return distance(t.center(), target.center()) == 1 && w.grid.walkable(t)
	})
	if !ok {
		return false
	}
	if len(path) > 0 {
		h.setPath(path)
	} else {
		w.population.perform(h, o, now)
	}
	return true
}
func (w *world) harvest(h *wanderer, material string, now time.Duration) bool {
	v := h.mind
	flag, kind, tool := tree, "tree", "wood-axe"
	v.Task = "Заготавливает древесину"
	if material == "stone" {
		flag, kind, tool = solid, "stone", "wood-pickaxe"
		v.Task = "Добывает камень"
	}
	if v.bag.MainHand != tool && v.slot(tool) >= 0 {
		w.population.perform(h, order{action: "equip", kind: tool}, now)
		return true
	}
	var target tile
	path, ok := w.grid.find(h.pos.tile(), 9000, func(t tile) bool {
		if !w.grid.walkable(t) {
			return false
		}
		for _, n := range t.neighbours() {
			if w.grid.has(n, flag) && !w.grid.has(n, buried) {
				target = n
				return true
			}
		}
		return false
	})
	if !ok {
		return false
	}
	if len(path) > 0 {
		h.setPath(path)
	} else {
		w.population.perform(h, order{action: "strike", kind: kind, target: target}, now)
	}
	return true
}
func (w *world) build(h *wanderer, now time.Duration) bool {
	h.mind.project = nil
	v := h.mind
	if v.Invited {
		return false
	}
	if v.Home == nil {
		v.Task = "Ищет место для дома"
		path, ok := w.grid.find(h.pos.tile(), 1400, w.site)
		if !ok {
			return false
		}
		at := h.pos.tile()
		if len(path) > 0 {
			at = path[len(path)-1]
		}
		home := coord(at)
		v.Home = &home
		h.setPath(path)
		return true
	}
	home := v.Home.tile()
	if w.grid[region(home)] == nil {
		return false
	}
	for _, part := range cabin {
		target := home.plus(part.x, part.y)
		if w.grid[region(target)] == nil {
			return false
		}
		actual := w.grid.prop(target)
		kind := part.kind
		if actual == kind || kind == "wood-door" && w.grid.has(target, doorway) || kind == "wood-floor" && w.grid.has(target, floored) || kind == "roof-tile" && w.grid.has(target, covered) {
			if kind == "bed" && v.Bed == nil {
				b := coord(target)
				v.Bed = &b
			}
			continue
		}
		if actual != "" && kind != "wood-floor" && kind != "roof-tile" || w.grid.has(target, buried) || w.grid.has(target, lit) {
			v.Task = "Стройка заблокирована"
			v.think = now + 10*time.Second
			return true
		}
		slug, need := kind, 1
		if kind == "wood-wall-v" {
			slug = "wood-wall"
		}
		if kind == "roof-tile" {
			need = 9
		}
		v.project = offer{slug: need}
		if v.count(slug) >= need {
			v.Task = "Строит дом"
			if mapstate.Furniture(kind) && kind != "window" {
				v.Task = "Обустраивает дом"
			}
			o := order{action: "place", kind: kind, target: target}
			if kind == "roof-tile" {
				o.plan = cabinRoof
			}
			return w.approach(h, target, now, o)
		}
		// Craft tools from real wood before the first long harvest.
		if v.bag.MainHand != "wood-axe" && v.slot("wood-axe") < 0 {
			slug = "wood-axe"
		}
		if kind == "roof-tile" && v.bag.MainHand != "wood-pickaxe" && v.slot("wood-pickaxe") < 0 {
			slug = "wood-pickaxe"
		}
		recipe, ok := craft.Find(slug)
		if !ok {
			return false
		}
		v.project[slug] = max(1, v.project[slug])
		for _, i := range recipe.Ingredients {
			v.project[i.Slug] = i.Quantity
		}
		for _, i := range recipe.Ingredients {
			if v.count(i.Slug) < i.Quantity {
				return w.harvest(h, i.Slug, now)
			}
		}
		v.Task = "Мастерит"
		o := order{action: "craft", kind: slug, target: h.pos.tile()}
		if recipe.RequiredStation == "" {
			w.population.perform(h, o, now)
			return true
		}
		bench := home.plus(-1, 0)
		o.station = &craft.Station{X: bench.x, Y: bench.y}
		return w.approach(h, bench, now, o)
	}
	return false
}
