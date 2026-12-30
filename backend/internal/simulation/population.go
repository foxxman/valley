package simulation

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"math/rand/v2"
	"strings"
	"time"

	"game/backend/internal/craft"
	"game/backend/internal/gather"
	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"
	"game/backend/internal/realtime"
	"game/backend/internal/vitals"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const populationLimit = 64

type People struct {
	Pool     *pgxpool.Pool
	Bags     *inventory.Repository
	Games    gather.Games
	Presence gather.Presence
	Needs    *vitals.Service
	Publish  func(string, mapstate.Cell, ...mapstate.Cell)
}

type coordinate struct{ X, Y int }

func coord(t tile) coordinate   { return coordinate{t.x, t.y} }
func (c coordinate) tile() tile { return tile{c.X, c.Y} }

type biography struct {
	Name, Role, Task             string
	Color, Offset                int
	Pos                          point
	Body                         vitals.State
	Plot, Home, Bed, Destination *coordinate
	Dryer, Mill                  *coordinate
	Invited                      bool
	Rest                         vitals.Rest
	Wake                         time.Duration
	Facing                       string
}

type person struct {
	project   offer
	nextTrade time.Duration
	biography
	uid                                         string
	bag                                         inventory.Inventory
	busy                                        bool
	think, updated, blocked, arrival, retrySeat time.Duration
	farmRetry, yardRetry, handDue               time.Duration
	handAt                                      tile
	reserved                                    *tile
}
type completion func()
type work func(context.Context) completion
type population struct {
	talks                 map[string]*conversation
	nextMeeting, announce time.Duration
	inviteAfter           map[string]time.Duration
	nextRipening          time.Duration
	ripening              bool
	*People
	game                     string
	people                   map[string]*wanderer
	tasks                    chan work
	finished                 chan completion
	loaded, loading, closing bool
	nextSave                 time.Duration
}

func seedFor(id string, seed int64) uint64 {
	h := fnv.New64a()
	h.Write([]byte(id))
	return h.Sum64() ^ uint64(seed)
}
func newPerson(h *wanderer, seed int64) *person {
	n := seedFor(h.id, seed)
	names := []string{"Мирон", "Ива", "Рада", "Тихон", "Лада", "Глеб", "Вера", "Яр", "Олег", "Дарья", "Прохор", "Марта", "Савва", "Ника", "Лев", "Майя"}
	role := "wanderer"
	if n%3 == 0 {
		role = "resident"
	}
	return &person{biography: biography{Name: names[(n>>4)%uint64(len(names))], Color: int(n>>10) % 6, Offset: int((n>>20)%121) - 60, Role: role, Body: vitals.Fresh(), Pos: h.pos, Facing: "down", Task: "Осматривается"}}
}

// Only the simulation loop changes actor state. SQL runs on a bounded
// serial queue. Completions are applied in issue order, including at shutdown.
func (w *world) startPeople(ctx context.Context, service *People) {
	if service == nil {
		return
	}
	p := &population{People: service, game: w.game.ID, people: map[string]*wanderer{}, tasks: make(chan work, 96), finished: make(chan completion, 96)}
	w.population = p
	go func() {
		defer close(p.finished)
		for job := range p.tasks {
			dbctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			done := job(dbctx)
			cancel()
			if done != nil {
				p.finished <- done
			}
		}
	}()
	p.load(w, ctx)
}
func (p *population) load(w *world, ctx context.Context) {
	p.loading = true
	p.tasks <- func(read context.Context) completion {
		rows, err := p.Pool.Query(read, "SELECT p.id::text,p.npc_key,p.npc_state,b.x,b.y FROM players p LEFT JOIN bed_access b ON b.game_id=p.npc_game AND b.occupant=p.id WHERE p.npc_game=$1", p.game)
		loaded := map[string]*person{}
		if err == nil {
			for rows.Next() {
				var id string
				v := &person{}
				var x, y *int
				if err = rows.Scan(&v.uid, &id, &v.biography, &x, &y); err != nil {
					break
				}
				if x != nil && y != nil {
					v.Role, v.Invited = "resident", true
					v.Home = &coordinate{*x, *y}
					v.Bed = v.Home
				} else if v.Invited {
					v.Role, v.Invited, v.Home, v.Bed = "wanderer", false, nil, nil
				}
				loaded[id] = v
			}
			rows.Close()
			if err == nil {
				err = rows.Err()
			}
		}
		if err != nil {
			slog.Warn("population load", "err", err)
			return func() {
				p.loading = false
				if !p.closing && ctx.Err() == nil {
					p.load(w, ctx)
				}
			}
		}
		return func() {
			for id, v := range loaded {
				h := &wanderer{id: id, pos: v.Pos, facing: v.Facing, state: "idle", rng: rand.New(rand.NewPCG(seedFor(id, w.game.WorldSeed), 1)), mind: v}
				p.add(w, h)
			}
			p.loading = false
			p.loaded = true
			for c := range w.grid {
				w.populateWanderer(c)
			}
		}
	}
}
func (p *population) add(w *world, h *wanderer) {
	if len(p.people) >= populationLimit || p.people[h.id] != nil {
		return
	}
	v := h.mind
	if v == nil {
		v = newPerson(h, w.game.WorldSeed)
		h.mind = v
	}
	p.people[h.id] = h
	w.actors[h.id] = &resident{actor: h, origin: region(h.pos.tile())}
	p.initialize(h)
}
func (p *population) initialize(h *wanderer) {
	v := h.mind
	id, uid, bio := h.id, v.uid, v.biography
	v.busy = true
	p.tasks <- func(ctx context.Context) completion {
		var err error
		if uid == "" {
			err = p.Pool.QueryRow(ctx, `INSERT INTO players(login,password_hash,npc_game,npc_key,npc_state)
 VALUES('npc_'||substr(replace(gen_random_uuid()::text,'-',''),1,20),'!',$1,$2,$3)
 ON CONFLICT(npc_game,npc_key) DO UPDATE SET npc_key=excluded.npc_key RETURNING id::text,npc_state`, p.game, id, bio).Scan(&uid, &bio)
		}
		var bag inventory.Inventory
		if err == nil {
			bag, err = p.Bags.List(ctx, p.game, uid)
		}
		return func() {
			v.busy = false
			if err != nil {
				slog.Warn("npc inventory", "err", err)
				v.uid = ""
				return
			}
			v.uid, v.bag = uid, bag
			if v.Rest.Kind != "" && v.Rest.Kind != "sleep" && v.Rest.Kind != "sit" {
				v.Rest = vitals.Rest{}
				v.Wake = 0
			}
		}
	}
}

func (p *population) snapshot() work {
	states := map[string]biography{}
	for _, h := range p.people {
		v := h.mind
		if v.uid == "" {
			continue
		}
		b := v.biography
		b.Pos = h.pos
		b.Facing = h.facing
		states[v.uid] = b
	}
	return func(ctx context.Context) completion {
		if len(states) == 0 {
			return nil
		}
		batch := &pgx.Batch{}
		for uid, b := range states {
			batch.Queue("UPDATE players SET npc_state=$1 WHERE id=$2 AND npc_game=$3", b, uid, p.game)
		}
		if err := p.Pool.SendBatch(ctx, batch).Close(); err != nil {
			slog.Warn("population checkpoint", "err", err)
		}
		return nil
	}
}
func (w *world) ripen(now time.Duration) {
	p := w.population
	if p.ripening || now < p.nextRipening || len(p.tasks) >= 80 {
		return
	}
	p.ripening = true
	p.nextRipening = now + time.Second
	g := w.game
	p.tasks <- func(ctx context.Context) completion {
		// The shortest new crop deadline is four minutes away. Empty worlds only need
		// an indexed check once per minute, not a transaction on every tick.
		next := now + time.Minute
		var due int64
		err := p.Pool.QueryRow(ctx, `SELECT coalesce(min(ripe_at_ms),$2::bigint)
 FROM map_cells WHERE game_id=$1 AND ripe_at_ms IS NOT NULL`, g.ID, next.Milliseconds()).Scan(&due)
		if err == nil && due > now.Milliseconds() {
			return func() {
				p.ripening = false
				p.nextRipening = min(next, time.Duration(due)*time.Millisecond)
			}
		}
		var cells []mapstate.Cell
		if err == nil {
			cells, err = mapstate.RipenFlora(ctx, p.Pool, g, now)
		}
		if err != nil {
			slog.Warn("flora growth", "err", err)
		} else if len(cells) > 0 {
			p.Publish(g.ID, cells[0], cells[1:]...)
		}
		return func() { p.ripening = false }
	}
}

func (p *population) drain(now time.Duration) {
	for len(p.finished) > 0 {
		(<-p.finished)()
	}
	if now >= p.nextSave && len(p.tasks) < 80 {
		p.nextSave = now + 15*time.Second
		p.tasks <- p.snapshot()
	}
}
func (p *population) close() {
	// Drain any pending initialization before closing the input.
	p.closing = true
	if p.loading {
		(<-p.finished)()
	}
	close(p.tasks)
	for done := range p.finished {
		done()
	}
	for _, h := range p.people {
		p.Needs.Release(p.game, h.id)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	p.snapshot()(ctx)
}

// NPC presence fixes reach at the accepted action position. Final placement
// still passes through the real player barrier and map transaction.
type fixedPosition struct {
	gather.Presence
	at point
}

func (f fixedPosition) Position(string, string) (float64, float64, bool) { return f.at.X, f.at.Y, true }

type order struct {
	action, kind string
	target       tile
	station      *craft.Station
	plan         string
}

func (v *person) count(slug string) int {
	n := 0
	for _, s := range v.bag.Slots {
		if s.Item.Slug == slug {
			n += s.Quantity
		}
	}
	return n
}
func (v *person) slot(slug string) int {
	for _, s := range v.bag.Slots {
		if s.Item.Slug == slug {
			return s.Index
		}
	}
	return -1
}
func (p *population) perform(h *wanderer, o order, now time.Duration) {
	v := h.mind
	uid, bag, at, slot := v.uid, v.bag, h.pos, v.slot(o.kind)
	if o.kind == "wood-wall-v" {
		slot = v.slot("wood-wall")
	}
	v.busy = true
	h.facing = direction(at, o.target.center())
	p.tasks <- func(ctx context.Context) completion {
		svc := gather.NewService(p.Pool, mapstate.NewRepository(p.Pool), p.Bags, p.Games, fixedPosition{p.Presence, at})
		var err error
		svc.PersonalFields = true
		svc.Elapsed = func(string) time.Duration { return now }
		var result gather.Result
		var cost, fatigue float64
		x, y := o.target.x, o.target.y
		switch o.action {
		case "strike":
			var hit gather.StrikeResult
			hit, err = svc.Strike(ctx, p.game, uid, x, y, o.kind)
			if err == nil {
				power := 1
				if bag.MainHand == "wood-axe" && o.kind == "tree" || bag.MainHand == "wood-pickaxe" && o.kind == "stone" {
					power = 2
				}
				cost, fatigue = gather.StrikeCost(o.kind, power)
				if hit.Broken {
					bag = hit.Inventory
				}
				p.Publish(p.game, hit.Cell, hit.Cells...)
			}
		case "craft":
			result.Inventory, err = craft.NewService(p.Pool, p.Bags, p.Games, svc).Craft(ctx, p.game, uid, o.kind, o.station)
			fatigue = .2
		case "equip":
			result.Inventory, err = p.Bags.Equip(ctx, p.game, uid, slot, bag.BagVersion)
		case "place":
			result, err = svc.PlaceConfirmed(ctx, p.game, uid, x, y, slot, o.kind, o.plan)
			cost = 1
		case "gather":
			cost, fatigue = gather.ThreshCost(o.kind)
			result, err = svc.Gather(ctx, p.game, uid, x, y, o.kind)
		default:
			err = fmt.Errorf("unknown action %s", o.action)
		}
		if err == nil && o.action != "strike" {
			bag = result.Inventory
			if result.Cell.Revision > 0 {
				p.Publish(p.game, result.Cell, result.Cells...)
			}
		}
		if err != nil {
			if latest, e := p.Bags.List(ctx, p.game, uid); e == nil {
				bag = latest
			}
		}
		return func() {
			v.busy = false
			v.bag = bag
			v.think = now + 600*time.Millisecond
			if err != nil {
				v.think = now + 2*time.Second
				if o.action == "place" && (o.kind == "wheat-sheaf" || o.kind == mapstate.Rack || o.kind == mapstate.Thresher) || strings.HasPrefix(o.kind, "yard-") {
					v.yardRetry = now + time.Minute
					if strings.HasPrefix(o.kind, "yard-") {
						v.farmRetry = now + 15*time.Second
					}
					if o.kind == "wheat-sheaf" || o.kind == mapstate.Rack {
						v.Dryer = nil
					}
					if o.kind == mapstate.Thresher {
						v.Mill = nil
					}
				} else if o.action == "gather" && o.kind != "berries" {
					v.farmRetry = now + 15*time.Second
					if errors.Is(err, gather.ErrBlocked) {
						v.Plot = nil
					}
				}
				v.Task = "Меняет план"
				return
			}
			v.Body.Effort(cost, fatigue)
			if o.kind == "berries" {
				v.Body.Food = min(100, v.Body.Food+25)
			}
		}
	}
}

type interaction struct {
	command  tradeCommand
	client   *realtime.Client
	kind, id string
	x, y     int
}
