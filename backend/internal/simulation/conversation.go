package simulation

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"game/backend/internal/inventory"
	"game/backend/internal/realtime"
	"maps"
	"slices"
	"time"
)

type tradeCommand struct {
	ID, Action string
	Revision   int
	Give, Take offer
}
type conversation struct {
	wishes                     []line
	id                         string
	keys, users, names         [2]string
	viewers                    [2]observer
	bags                       [2]inventory.Inventory
	stock, offers              [2]offer
	needs                      offer
	revision                   int
	ready                      [2]bool
	invited, loading, settling bool
	deadline                   time.Duration
}

func sendTrade(o observer, kind string, data any) {
	if o.client != nil {
		env, _ := realtime.NewEnvelope(kind, o.room, data)
		o.client.Send(env)
	}
}

type line struct {
	Slug, Name, Icon string
	Count            int
}

func lines(b inventory.Inventory, items offer) []line {
	out := []line{}
	seen := map[string]bool{}
	for _, s := range b.Slots {
		k := s.Item.Slug
		if !seen[k] && items[k] > 0 {
			out = append(out, line{k, s.Item.Name, s.Item.IconKey, items[k]})
			seen[k] = true
		}
	}
	return out
}
func (t *conversation) notify(msg string) {
	for i, o := range t.viewers {
		if o.client == nil {
			continue
		}
		j := 1 - i
		view := map[string]any{"id": t.id, "revision": t.revision, "peer": t.keys[j], "name": t.names[j], "message": msg, "ready": t.ready[i], "otherReady": t.ready[j]}
		if t.invited {
			view["waiting"] = i == 0
			view["invitation"] = i == 1
		} else {
			view["stock"] = lines(t.bags[i], t.stock[i])
			view["give"] = lines(t.bags[i], t.offers[i])
			view["take"] = lines(t.bags[j], t.offers[j])
			if t.viewers[j].client == nil {
				view["goods"] = lines(t.bags[j], t.stock[j])
				view["needs"] = t.wishes
				view["agrees"] = value(t.offers[i], t.needs) >= cost(t.offers[j])
				view["counter"] = lines(t.bags[j], counter(t.offers[i], t.offers[j], t.needs))
			}
		}
		sendTrade(o, "trade", view)
	}
}

func (p *population) begin(keys [2]string, viewers [2]observer, now time.Duration) *conversation {
	var id [16]byte
	rand.Read(id[:])
	t := &conversation{id: hex.EncodeToString(id[:]), keys: keys, users: keys, viewers: viewers, deadline: now + 90*time.Second}
	if p.talks == nil {
		p.talks = map[string]*conversation{}
	}
	p.announce = 0
	for i, k := range keys {
		p.talks[k] = t
		if c := viewers[i].client; c != nil {
			t.names[i] = c.Login()
			continue
		}
		h := p.people[k]
		v := h.mind
		h.state, h.path = "idle", nil
		target := viewers[1-i].point
		if peer := p.people[keys[1-i]]; peer != nil {
			target = peer.pos
		}
		h.facing = direction(h.pos, target)
		v.busy, v.Task = true, "Разговаривает"
		v.nextTrade = now + 30*time.Second
		t.users[i], t.names[i], t.bags[i] = v.uid, v.Name, v.bag
		t.stock[i], t.needs = v.market()
	}
	return t
}
func (p *population) end(t *conversation, msg string) {
	if p.talks[t.keys[0]] != t {
		return
	}
	p.announce = 0
	for i, k := range t.keys {
		delete(p.talks, k)
		if h := p.people[k]; h != nil {
			h.mind.busy = false
			h.mind.Task = "Осматривается"
			h.mind.think = 0
		} else {
			sendTrade(t.viewers[i], "trade", map[string]any{"closed": true, "message": msg})
		}
	}
}
func (w *world) startConversation(owner, key string, players map[string]observer, now time.Duration, reply func(string)) {
	p := w.population
	a, b := players[owner], players[key]
	if owner == key || p.talks[owner] != nil || p.talks[key] != nil {
		reply("Собеседник занят")
		return
	}
	pos := b.point
	if h := p.people[key]; h != nil {
		if !w.available(h, now) {
			reply("Сейчас поговорить не получится")
			return
		}
		pos = h.pos
	} else if b.client == nil {
		return
	}
	if distance(a.tile().center(), pos.tile().center()) > 2 {
		reply("Подойдите ближе")
		return
	}
	if b.client != nil {
		if p.inviteAfter[owner] > now {
			reply("Подождите перед следующим приглашением")
			return
		}
		if p.inviteAfter == nil {
			p.inviteAfter = map[string]time.Duration{}
		}
		p.inviteAfter[owner] = now + 10*time.Second
	}
	t := p.begin([2]string{owner, key}, [2]observer{a, b}, now)
	if b.client != nil {
		t.invited = true
		t.deadline = now + 15*time.Second
		t.notify("")
	} else {
		p.loadTrade(t)
	}
}

func (p *population) loadTrade(t *conversation) {
	t.loading = true
	p.tasks <- func(ctx context.Context) completion {
		var bags [2]inventory.Inventory
		wishes := []line{}
		items, err := p.Bags.FindBySlugs(ctx, slices.Sorted(maps.Keys(t.needs)))
		for _, item := range items {
			wishes = append(wishes, line{item.Slug, item.Name, item.IconKey, t.needs[item.Slug]})
		}
		for i, o := range t.viewers {
			if err != nil || o.client == nil {
				continue
			}
			bags[i], err = p.Bags.List(ctx, p.game, t.users[i])
			if err != nil {
				break
			}
		}
		return func() {
			if p.talks[t.keys[0]] != t {
				return
			}
			if err != nil {
				p.end(t, "Не удалось открыть рюкзак")
				return
			}
			for i, o := range t.viewers {
				if o.client != nil {
					t.bags[i] = bags[i]
					t.stock[i] = contents(bags[i])
				}
			}
			t.wishes = wishes
			t.loading = false
			t.revision++
			t.notify("")
		}
	}
}

func valid(items, stock, opposite offer) bool {
	for k, n := range items {
		if n <= 0 || n > stock[k] || opposite[k] != 0 {
			return false
		}
	}
	return true
}
func (p *population) command(owner string, c tradeCommand, now time.Duration) {
	t := p.talks[owner]
	if t == nil || t.id != c.ID || t.settling {
		return
	}
	if c.Action == "cancel" {
		p.end(t, "Разговор завершён")
		return
	}
	if t.loading {
		return
	}
	i := 0
	if owner == t.keys[1] {
		i = 1
	}
	if c.Revision != t.revision {
		t.notify("Условия изменились. Проверьте предложение")
		return
	}
	if t.invited {
		if i == 1 && c.Action == "join" {
			t.invited = false
			t.deadline = now + 90*time.Second
			p.loadTrade(t)
		}
		return
	}
	npc := t.viewers[1].client == nil
	switch c.Action {
	case "edit":
		other := t.offers[1-i]
		if npc {
			other = c.Take
		}
		if !valid(c.Give, t.stock[i], other) || !valid(other, t.stock[1-i], c.Give) {
			t.notify("Проверьте количество и состав")
			return
		}
		t.offers[i], t.offers[1-i] = c.Give, other
		t.ready = [2]bool{}
		t.revision++
		t.notify("")
	case "accept":
		if len(t.offers[0])+len(t.offers[1]) == 0 {
			return
		}
		if npc && value(t.offers[0], t.needs) < cost(t.offers[1]) {
			t.notify("Предложите больше")
			return
		}
		t.ready[i] = true
		if npc || t.ready[1-i] {
			p.settle(t)
		} else {
			t.notify("")
		}
	}
}

func (p *population) settle(t *conversation) {
	if len(p.tasks) > 70 {
		p.end(t, "Мир занят. Попробуйте ещё раз")
		return
	}
	t.settling = true
	versions := [2]int64{t.bags[0].BagVersion, t.bags[1].BagVersion}
	p.tasks <- func(ctx context.Context) completion {
		bags, err := p.Bags.Settle(ctx, p.game, t.id, t.users, versions, t.offers)
		return func() {
			if errors.Is(err, inventory.ErrBagFull) && t.viewers[0].client != nil {
				t.settling = false
				t.ready = [2]bool{}
				t.revision++
				t.notify("Не хватает места. Измените предложение")
				return
			}
			if err != nil {
				p.end(t, "Обмен не выполнен. Откройте разговор заново")
				return
			}
			for i, k := range t.keys {
				if h := p.people[k]; h != nil {
					h.mind.bag = bags[i]
				}
			}
			p.end(t, "Предметы переданы")
		}
	}
}

func (w *world) checkTalks(players map[string]observer, now time.Duration) {
	p := w.population
	for k, t := range p.talks {
		if t.keys[0] != k || t.settling {
			continue
		}
		var pos [2]point
		gone := false
		for i, id := range t.keys {
			if h := p.people[id]; h != nil {
				pos[i] = h.pos
				continue
			}
			o := players[id]
			gone = gone || o.client != t.viewers[i].client
			pos[i] = o.point
		}
		if gone || distance(pos[0].tile().center(), pos[1].tile().center()) > 2 {
			p.end(t, "Разговор прерван")
			continue
		}
		if now >= t.deadline {
			if t.viewers[0].client == nil {
				p.settle(t)
			} else {
				p.end(t, "Время разговора истекло")
			}
		}
	}
}
func (w *world) announceTalks(players map[string]observer, now time.Duration) {
	p := w.population
	if now < p.announce {
		return
	}
	p.announce = now + 2*time.Second
	ids := make([]string, 0, len(p.talks))
	for id := range p.talks {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for id, until := range p.inviteAfter {
		if until <= now {
			delete(p.inviteAfter, id)
		}
	}
	for _, o := range players {
		sendTrade(o, "talking", ids)
	}
}
