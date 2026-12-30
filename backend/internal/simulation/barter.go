package simulation

import (
	"game/backend/internal/inventory"
	"maps"
	"slices"
	"time"
)

type offer = inventory.Offer

func contents(b inventory.Inventory) offer {
	out := offer{}
	for _, s := range b.Slots {
		out[s.Item.Slug] += s.Quantity
	}
	return out
}

// Only tradable surplus is disclosed. Unclassified goods stay in reserve.
var prices = offer{"wood": 4, "stone": 6, "wheat-grain": 2, "straw": 1, "wood-hoe": 14, "wood-axe": 16, "wood-pickaxe": 16, "flail": 14, "torch": 5, "stone-axe": 35, "stone-pickaxe": 35, "stone-hoe": 35}

func (v *person) market() (offer, offer) {
	stock := contents(v.bag)
	keep := offer{"wood": 3, "stone": 2, "wheat-grain": 16, "straw": 6, "wood-hoe": 1}
	if v.Role == "resident" && !v.Invited {
		keep["wood"] = 8
		keep["stone"] = 5
		keep["wood-axe"] = 1
		keep["wood-pickaxe"] = 1
	}
	for k, n := range v.project {
		keep[k] = max(keep[k], n)
	}
	for k := range prices {
		if _, ok := keep[k]; !ok {
			keep[k] = 1
		}
	}
	surplus, needs := offer{}, offer{}
	for k, n := range keep {
		have := stock[k]
		if k == v.bag.MainHand {
			have++
		}
		if have > n && prices[k] > 0 {
			surplus[k] = min(stock[k], have-n)
		}
		if have < n && (k == "wood" || k == "stone" || k == "straw" || k == "wheat-grain" || k == "wood-hoe" || v.project[k] > 0 || v.Role == "resident" && !v.Invited && (k == "wood-axe" || k == "wood-pickaxe")) {
			needs[k] = n - have
		}
	}
	return surplus, needs
}

func value(items, needs offer) int {
	total := 0
	for k, n := range items {
		wanted := min(n, needs[k])
		base := prices[k]
		if base == 0 && needs[k] > 0 {
			base = 8
		}
		total += base*2*wanted + base*(n-wanted)/4
	}
	return total
}
func cost(items offer) int {
	total := 0
	for k, n := range items {
		total += prices[k] * n
	}
	return total
}

// Reduce the requested bundle to an affordable counteroffer.
func counter(give, take, needs offer) offer {
	budget := value(give, needs)
	out := offer{}
	for _, k := range slices.Sorted(maps.Keys(take)) {
		if prices[k] > 0 {
			n := min(take[k], budget/prices[k])
			if n > 0 {
				out[k] = n
				budget -= n * prices[k]
			}
		}
	}
	return out
}

type trader struct {
	h            *wanderer
	goods, needs offer
	keys         []string
}

func match(a, b trader) ([2]offer, bool) {
	sa, na, sb, nb := a.goods, a.needs, b.goods, b.needs
	for _, x := range a.keys {
		if nb[x] == 0 {
			continue
		}
		for _, y := range b.keys {
			for i := 1; i <= min(sa[x], nb[x], 8); i++ {
				for j := 1; j <= min(sb[y], na[y], 8); j++ {
					left, right := offer{x: i}, offer{y: j}
					if value(left, nb) > cost(right) && value(right, na) > cost(left) {
						return [2]offer{left, right}, true
					}
				}
			}
		}
	}
	return [2]offer{}, false
}

func (w *world) available(h *wanderer, now time.Duration) bool {
	v := h.mind
	return v.uid != "" && !v.busy && v.Rest.Kind == "" && v.reserved == nil && !w.grid.swimming(h.pos.tile()) && !isNight(v, now) && (v.handDue == 0 || now > v.handDue+time.Second)
}

func (w *world) encounters(now time.Duration) {
	p := w.population
	if now < p.nextMeeting || len(p.tasks) > 70 {
		return
	}
	p.nextMeeting = now + 2*time.Second
	var free []trader
	for _, h := range p.people {
		v := h.mind
		if w.grid[region(h.pos.tile())] == nil || v.nextTrade > now || v.Body.Food <= 55 || v.Body.Fatigue >= 80 || v.Body.Stamina < 15 || !w.available(h, now) {
			continue
		}
		goods, needs := v.market()
		if len(goods) == 0 || len(needs) == 0 {
			continue
		}
		current := trader{h, goods, needs, slices.Sorted(maps.Keys(goods))}
		for _, other := range free {
			if other.h.mind.busy || distance(h.pos.tile().center(), other.h.pos.tile().center()) > 2 {
				continue
			}
			offers, ok := match(current, other)
			if !ok {
				continue
			}
			t := p.begin([2]string{h.id, other.h.id}, [2]observer{}, now)
			t.offers = offers
			t.deadline = now + 3*time.Second
			break
		}
		if !v.busy {
			free = append(free, current)
		}
	}
}
