package simulation

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"game/backend/internal/db"
	"game/backend/internal/game"
	"game/backend/internal/mapstate"
	"game/backend/internal/presence"
	"game/backend/internal/realtime"
	"github.com/jackc/pgx/v5/pgxpool"
)

type emptyJournal struct{}

func (emptyJournal) Snapshot(context.Context, string, mapstate.Window) (mapstate.Snapshot, error) {
	return mapstate.Snapshot{}, nil
}

func TestWindowsMoveAndReplay(t *testing.T) {
	w := newWorld(game.Game{GeneratorVersion: 2, WorldSeed: 12})
	hub := realtime.NewHub()
	p := observer{hub.Add("1", "A"), point{256, 256}, "game:1"}
	q := observer{hub.Add("2", "B"), p.point, p.room}
	players := map[string]observer{"1": p, "2": q}
	req := w.advance(0, players, nil, false, nil)
	if len(req.missing) != 121 {
		t.Fatal("overlap", len(req.missing))
	}
	ready := loadWindow(context.Background(), emptyJournal{}, w.game, *req)
	if ready.err != nil {
		t.Fatal(ready.err)
	}
	at := tile{8, 8}
	if !ready.grid.walkable(at) {
		t.Fatal("expected clearing")
	}
	kind := "wood-door"
	patch := mapstate.Cell{X: 8, Y: 8, Revision: 5, Layers: map[string]*string{"feature": &kind}}
	w.advance(time.Second, players, []change{{cell: patch}}, false, &ready)
	if w.grid.walkable(at) || len(w.actors) == 0 {
		t.Fatal("edit lost during loading")
	}
	// A delayed older opening must never overwrite a committed closed door.
	open := "wood-door-open"
	patch.Layers = map[string]*string{"feature": &open}
	patch.Revision = 6
	w.advance(2*time.Second, players, []change{{cell: patch}}, false, nil)
	if !w.grid.walkable(at) {
		t.Fatal("door still closed")
	}
	delete(players, "2")
	p.X -= 512
	players["1"] = p
	req = w.advance(3*time.Second, players, nil, false, nil)
	if len(req.missing) != 11 || len(w.grid) != 110 {
		t.Fatal("expected one strip")
	}
	patch.Revision = 4
	w.advance(4*time.Second, players, []change{{cell: patch}}, false, nil)
	if len(w.grid) > 0 || !w.discard {
		t.Fatal("reordered journal did not invalidate cache")
	}
	p.X = 90000
	players["1"] = p
	w.advance(5*time.Second, players, nil, false, &ready)
	if len(w.grid) != 0 || len(w.actors) != 0 {
		t.Fatal("retained distant area")
	}
}

func TestLocalSnapshots(t *testing.T) {
	w := newWorld(game.Game{})
	h := realtime.NewHub()
	near := observer{h.Add("a", "A"), point{}, "game:1"}
	far := observer{h.Add("b", "B"), point{10000, 10000}, "game:1"}
	players := map[string]observer{"a": near, "b": far}
	views := map[chunk][]View{{}: {{ID: "rabbit", point: point{32, 64}}}}
	w.publish(time.Second, views, players)
	w.publish(2*time.Second, views, players)
	for c, n := range map[*realtime.Client]int{near.client: 1, far.client: 0} {
		if len(c.Events()) != 1 {
			t.Fatal("duplicate or missing frame")
		}
		var packet struct{ NPCs []View }
		if err := json.Unmarshal((<-c.Events()).Payload, &packet); err != nil || packet.NPCs == nil || len(packet.NPCs) != n {
			t.Fatal(err, packet)
		}
	}
}

func TestSharedWorldAndClockPostgres(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("no test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	admin, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("simulation_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := pool.QueryRow(ctx, "INSERT INTO players(login,password_hash) VALUES('alex','test') RETURNING id::text").Scan(&id); err != nil {
		t.Fatal(err)
	}
	games := game.NewService(game.NewRepository(pool))
	seed := int64(1)
	g, err := games.Create(ctx, id, "NPC", &seed)
	if err != nil {
		t.Fatal(err)
	}
	hub := realtime.NewHub()
	router := realtime.NewRouter()
	live := presence.New(hub, games)
	sim := New(pool, mapstate.NewRepository(pool))
	defer sim.Close()
	live.SetSimulation(sim)
	live.Register(router)
	connect := func(name string) *realtime.Client {
		c := hub.Add(name, name)
		env, _ := realtime.NewEnvelope("subscribe", presence.Room(g.ID), point{256, 256})
		if err := router.Dispatch(ctx, c, env); err != nil {
			t.Fatal(err)
		}
		return c
	}
	first, second := connect("fox"), connect("owl")
	awaitRabbit := func(c *realtime.Client) int64 {
		for {
			select {
			case <-ctx.Done():
				t.Fatal("no spawn")
			case env := <-c.Events():
				if env.Type != "npc_snapshot" {
					continue
				}
				var packet struct {
					Tick int64
					NPCs []View
				}
				if err := json.Unmarshal(env.Payload, &packet); err != nil {
					t.Fatal(err)
				}
				for _, v := range packet.NPCs {
					if v.ID == "rabbit:0:0:0" && v.Kind == "rabbit" {
						return packet.Tick
					}
				}
			}
		}
	}
	awaitRabbit(first)
	tick := awaitRabbit(second)
	live.Disconnect(first)
	sim.mu.Lock()
	s := sim.worlds[g.ID]
	active := s != nil && len(s.players) == 1 && s.ended.IsZero()
	sim.mu.Unlock()
	if !active {
		t.Fatal("lost shared world")
	}
	live.Disconnect(second)
	third := connect("owl")
	if got := awaitRabbit(third); got <= tick {
		t.Fatal("clock reset", got, tick)
	}
	live.Disconnect(third)
	sim.wg.Wait()
	if len(sim.worlds) != 0 {
		t.Fatal("retained empty world")
	}
	elapsed, err := sim.clock.load(ctx, g.ID)
	if err != nil || elapsed.Milliseconds() <= tick {
		t.Fatal("bad final checkpoint", elapsed, err)
	}
}

func BenchmarkActiveWorld(b *testing.B) {
	w := newWorld(game.Game{GeneratorVersion: 2, WorldSeed: 42})
	p := observer{realtime.NewHub().Add("fox", "fox"), point{256, 256}, "game:1"}
	players := map[string]observer{"fox": p}
	req := w.advance(0, players, nil, false, nil)
	ready := loadWindow(context.Background(), emptyJournal{}, w.game, *req)
	w.advance(time.Second, players, nil, false, &ready)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.advance(time.Second+time.Duration(i)*50*time.Millisecond, players, nil, false, nil)
		select {
		case <-p.client.Events():
		default:
		}
	}
	b.ReportMetric(float64(len(w.actors)), "npcs")
}

// Steady-state CPU and allocations only. World startup, SQL, network I/O and
// client rendering do not participate in the timed loop.
func BenchmarkTwoHundredWorlds(b *testing.B) {
	h := realtime.NewHub()
	type sample struct {
		w       *world
		players map[string]observer
	}
	worlds := make([]sample, 200)
	total := 0
	for i := range worlds {
		id := fmt.Sprint(i)
		w := newWorld(game.Game{ID: id, GeneratorVersion: 2, WorldSeed: int64(i)})
		p := observer{h.Add(id, id), point{256, 256}, "game:" + id}
		players := map[string]observer{id: p}
		req := w.advance(0, players, nil, false, nil)
		ready := loadWindow(context.Background(), emptyJournal{}, w.game, *req)
		w.advance(time.Second, players, nil, false, &ready)
		worlds[i] = sample{w, players}
		total += len(w.actors)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, s := range worlds {
			s.w.advance(time.Second+time.Duration(i)*50*time.Millisecond, s.players, nil, false, nil)
			for _, p := range s.players {
				select {
				case <-p.client.Events():
				default:
				}
			}
		}
	}
	b.ReportMetric(float64(total), "npcs")
}

func TestRabbitsNoticeWanderersAcrossChunksWithoutActivatingWindows(t *testing.T) {
	w := newWorld(game.Game{})
	// Player is far away. The wanderer is across the boundary at x=16.
	client := realtime.NewHub().Add("p", "p")
	players := map[string]observer{"p": {client, tile{-60, 8}.center(), "game:1"}}
	for x := -9; x <= 1; x++ {
		for y := -5; y <= 5; y++ {
			w.grid[chunk{x, y}] = &terrain{}
		}
	}
	r := newRabbit("r", tile{14, 8}, 1)
	r.wait("graze", time.Second, 3)
	h := &wanderer{id: "h", pos: tile{21, 8}.center(), state: "idle", until: time.Minute}
	w.actors["r"] = &resident{actor: r}
	w.actors["h"] = &resident{actor: h, origin: chunk{1, 0}}
	tick := func(now time.Duration) {
		if req := w.advance(now, players, nil, false, nil); req != nil || len(w.wanted) != 121 {
			t.Fatal("NPC activated terrain")
		}
	}
	tick(time.Second)
	if r.state != "alert" || r.facing != "right" {
		t.Fatal(r.view())
	}
	h.pos = tile{17, 8}.center()
	tick(time.Second + 50*time.Millisecond)
	if r.state != "flee" || r.pos.X >= r.home.center().X || h.state != "idle" {
		t.Fatal(r.view(), h.view())
	}
	h.pos = tile{28, 8}.center()
	tick(time.Second + 100*time.Millisecond)
	if r.state != "cautious" {
		t.Fatal(r.view())
	}
	delete(w.actors, "h")
	w.actors["other"] = &resident{actor: newRabbit("other", tile{15, 8}, 2)}
	tick(10 * time.Second)
	if r.state == "alert" || r.state == "flee" {
		t.Fatal("rabbit treated another rabbit as human")
	}
}
