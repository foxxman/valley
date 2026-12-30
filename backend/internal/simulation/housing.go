package simulation

import (
	"cmp"
	"context"
	"encoding/json"
	"game/backend/internal/mapstate"
	"game/backend/internal/realtime"
	"slices"
	"strings"
	"time"
)

func (m *Manager) RegisterPeople(router *realtime.Router) {
	router.Handle("housing", func(_ context.Context, c *realtime.Client, e realtime.Envelope) error {
		var body struct {
			Kind, ID string
			Command  tradeCommand
			X, Y     int
		}
		if json.Unmarshal(e.Payload, &body) != nil {
			return nil
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		s := m.worlds[strings.ToLower(strings.TrimPrefix(e.Room, "game:"))]
		if s != nil && s.players[c.PlayerID()].client == c && len(s.requests) < 16 {
			s.requests = append(s.requests, interaction{body.Command, c, body.Kind, body.ID, body.X, body.Y})
		}
		return nil
	})
}

func (w *world) interact(r interaction, players map[string]observer, now time.Duration) {
	p := w.population
	owner := r.client.PlayerID()
	actor := players[owner]
	if actor.client != r.client {
		return
	}
	reply := func(msg string) { env, _ := realtime.NewEnvelope("housing", actor.room, msg); r.client.Send(env) }
	if r.kind == "trade" && r.command.Action == "cancel" {
		p.command(owner, r.command, now)
		return
	}
	if len(p.tasks) > 70 {
		if t := p.talks[owner]; t != nil && !t.settling {
			p.end(t, "Мир занят. Повторите через секунду")
			return
		}
		reply("Повторите через секунду")
		return
	}
	pos := actor.tile()
	if r.kind == "toggle" {
		at := tile{r.x, r.y}
		if !mapstate.Bed(w.grid.prop(at)) || distance(pos.center(), at.center()) != 1 {
			reply("Подойдите к кровати")
			return
		}
		p.tasks <- func(ctx context.Context) completion {
			var public bool
			err := p.Pool.QueryRow(ctx, `UPDATE bed_access SET public=NOT public WHERE game_id=$1 AND x=$2 AND y=$3 AND owner_id=$4 AND occupant IS NULL RETURNING public`, p.game, r.x, r.y, owner).Scan(&public)
			return func() {
				if err != nil {
					reply("Нужна своя незакреплённая кровать")
					return
				}
				if public {
					reply("Кровать общедоступна")
				} else {
					for _, h := range p.people {
						if t := h.mind.reserved; t != nil && *t == at {
							w.wake(h)
						}
					}
					reply("Кровать личная")
				}
			}
		}
		return
	}
	h := p.people[r.id]
	if r.kind == "talk" {
		w.startConversation(owner, r.id, players, now, reply)
		return
	}
	if r.kind == "trade" {
		p.command(owner, r.command, now)
		return
	}
	if t := p.talks[owner]; t != nil || p.talks[r.id] != nil {
		if r.kind != "invite" || t == nil || t.keys[1] != r.id || t.id != r.command.ID || t.settling || h == nil {
			reply("Собеседник занят")
			return
		}
		p.end(t, "")
	}
	if r.kind != "invite" || h == nil || h.mind.Role != "wanderer" || h.mind.busy || h.mind.uid == "" || distance(pos.center(), h.pos.tile().center()) > 2 {
		reply("Подойдите к свободному страннику")
		return
	}
	v := h.mind
	v.busy = true
	uid := v.uid
	// Resolve reachable beds on the simulation thread. SQL claims only
	// the caller's own unassigned bed, even if two offers race.
	var candidates []tile
	seen := map[tile]bool{}
	// Visit each reachable square once, even in a densely furnished room.
	w.grid.find(h.pos.tile(), 1600, func(a tile) bool {
		if w.grid.walkable(a) {
			for _, t := range a.neighbours() {
				if !seen[t] && distance(pos.center(), t.center()) <= 12 && mapstate.Bed(w.grid.prop(t)) && w.grid.has(t, covered) && !w.grid.has(t, buried) {
					candidates = append(candidates, t)
					seen[t] = true
				}
			}
		}
		return false
	})
	slices.SortFunc(candidates, func(a, b tile) int {
		return cmp.Compare(distance(a.center(), pos.center()), distance(b.center(), pos.center()))
	})
	p.tasks <- func(ctx context.Context) completion {
		var bed *coordinate
		claim := "offer:" + uid
		defer p.Needs.Release(p.game, claim)
		for _, t := range candidates {
			if !p.Needs.Reserve(p.game, claim, t.x, t.y) {
				continue
			}
			tag, err := p.Pool.Exec(ctx, `UPDATE bed_access SET public=false,occupant=$5 WHERE game_id=$1 AND x=$2 AND y=$3 AND owner_id=$4 AND occupant IS NULL`, p.game, t.x, t.y, owner, uid)
			if err != nil {
				break
			}
			if tag.RowsAffected() == 0 {
				p.Needs.Release(p.game, claim)
				continue
			}
			b := coord(t)
			bed = &b
			break
		}
		return func() {
			v.busy = false
			if bed == nil {
				reply("Нужна своя свободная кровать под крышей в 12 клетках")
				return
			}
			if v.Wake == 0 {
				w.wake(h)
			}
			h.path = nil
			v.Role = "resident"
			v.Invited = true
			v.Home = bed
			v.Bed = bed
			if v.Wake == 0 {
				v.Task = "Идёт домой"
			}
			v.think = now
			reply(v.Name + " теперь живёт у вас")
		}
	}
}
