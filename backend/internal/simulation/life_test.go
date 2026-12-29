package simulation

import (
	"context"
	"game/backend/internal/db"
	"game/backend/internal/game"
	"game/backend/internal/gather"
	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"
	"game/backend/internal/presence"
	"game/backend/internal/realtime"
	"game/backend/internal/vitals"
	"math/rand/v2"
	"os"
	"testing"
	"time"
)

func TestIndividualNight(t *testing.T) {
	for _, shift := range []int{-60, 0, 60} {
		v := &person{}
		v.Offset = shift
		start := 14*time.Minute + time.Duration(shift)*time.Second
		if n, _ := v.night(start - time.Second); n {
			t.Fatal("early")
		}
		n, morning := v.night(start)
		if !n || morning-start != 8*time.Minute {
			t.Fatal(morning)
		}
		if n, _ = v.night(morning); n {
			t.Fatal("late")
		}
	}
}
func TestBuildAndResume(t *testing.T)         { runBuilder(t, false) }
func TestResidentBuildsFarmyard(t *testing.T) { runBuilder(t, true) }
func runBuilder(t *testing.T, farmyard bool) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err = db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var owner string
	if err = pool.QueryRow(ctx, "insert into players(login,password_hash) values('test_'||substr(gen_random_uuid()::text,1,8),'test') returning id::text").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM players WHERE id=$1", owner)
	games := game.NewService(game.NewRepository(pool))
	seed := int64(152)
	g, err := games.Create(ctx, owner, "Тест дома", &seed)
	if err != nil {
		t.Fatal(err)
	}
	hub := realtime.NewHub()
	live := presence.New(hub, games)
	needs := vitals.New(pool, realtime.NewRouter())
	defer needs.Close()
	repo := mapstate.NewRepository(pool)
	svc := gather.NewService(pool, repo, inventory.NewRepository(pool), games, live)
	changes := make(chan change, 4)
	service := &People{pool, inventory.NewRepository(pool), games, live, needs, func(_ string, c mapstate.Cell, extra ...mapstate.Cell) { changes <- change{cell: c, extra: extra} }}
	w := newWorld(g)
	w.startPeople(ctx, service)
	p := w.population
	(<-p.finished)()
	req := windowRequest{}
	around(chunk{}, radius, func(c chunk) { req.missing = append(req.missing, c) })
	result := loadWindow(ctx, repo, g, req)
	if result.err != nil {
		t.Fatal(result.err)
	}
	w.grid = result.grid
	h := &wanderer{id: "human:0:0", pos: tile{8, 8}.center(), rng: rand.New(rand.NewPCG(10, 20)), state: "idle"}
	p.add(w, h)
	(<-p.finished)()
	v := h.mind
	if v.uid == "" || len(v.bag.Slots) != 0 || v.bag.MainHand != "" {
		t.Fatal("not empty")
	}
	v.Role = "resident"
	var now time.Duration
	for i := 1; i <= 9000; i++ {
		now = time.Duration(i) * 100 * time.Millisecond
		w.livePerson(h, now, time.Second/10)
		if v.busy {
			(<-p.finished)()
		}
		if len(changes) > 0 {
			w.grid.apply(<-changes)
		}
		if d, ok := w.nextDoor(now); ok {
			c, err := svc.ToggleDoor(ctx, g.ID, d.at.x, d.at.y, d.kind)
			if err != nil {
				t.Fatal(err)
			}
			w.grid.patch(c, c.Revision)
		}
		if v.Home != nil && w.grid.prop(v.Home.tile().plus(-1, 1)) == "wardrobe" {
			break
		}
	}
	if v.Home == nil {
		t.Fatal("no site")
	}
	home := v.Home.tile()
	t.Log("elapsed", now, "home", home, "position", h.pos, "task", v.Task, "stamina", v.Body.Stamina)
	if v.Bed == nil || !w.grid.has(home, covered) || w.grid.prop(home.plus(-1, 1)) != "wardrobe" {
		for _, part := range cabin {
			at := home.plus(part.x, part.y)
			t.Log(part, w.grid.prop(at), w.grid.has(at, floored))
		}
		t.Fatal("unfinished", v.bag.Slots)
	}
	if farmyard {
		defer p.close()
		_, err = pool.Exec(ctx, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,19,id,2 FROM items WHERE slug='wheat-sheaf'`, g.ID, v.uid)
		if err != nil {
			t.Fatal(err)
		}
		v.bag, err = service.Bags.List(ctx, g.ID, v.uid)
		if err != nil {
			t.Fatal(err)
		}
		now = 24 * time.Minute
		v.updated = now
		v.Body.Food = 100
		v.Body.Fatigue = 0
		v.Body.Stamina = 100
		for i := 0; i < 7800 && v.count("straw") < 4; i++ {
			now += 100 * time.Millisecond
			w.livePerson(h, now, time.Second/10)
			if v.busy {
				(<-p.finished)()
			}
			if len(changes) > 0 {
				w.grid.apply(<-changes)
			}
			if d, ok := w.nextDoor(now); ok {
				c, err := svc.ToggleDoor(ctx, g.ID, d.at.x, d.at.y, d.kind)
				if err != nil {
					t.Fatal(err)
				}
				w.grid.patch(c, c.Revision)
			}
		}
		if v.count("straw") != 4 || v.count("wheat-grain") < 10 || v.Dryer == nil || v.Mill == nil ||
			w.grid.prop(v.Dryer.tile()) != mapstate.Rack || w.grid.prop(v.Mill.tile()) != mapstate.Thresher {
			t.Fatal("yard incomplete", v.Task, v.bag, v.Dryer, v.Mill, h.pos)
		}
		return
	}
	v.Body.Food = 30
	for i := 0; i < 1000 && v.Body.Food < 50; i++ {
		now += time.Second / 10
		w.livePerson(h, now, time.Second/10)
		if v.busy {
			(<-p.finished)()
		}
		if len(changes) > 0 {
			w.grid.apply(<-changes)
		}
	}
	if v.Body.Food < 50 {
		t.Fatal("no forage")
	}
	// Simulate a world checkpoint close to the deadline. Only the first
	// tick at or after that deadline should publish a new harvest.
	var deadline int64
	if err := pool.QueryRow(ctx, "SELECT ripe_at_ms FROM map_cells WHERE game_id=$1 AND ripe_at_ms IS NOT NULL", g.ID).Scan(&deadline); err != nil {
		t.Fatal(err)
	}
	due := time.Duration(deadline) * time.Millisecond
	if due < now+mapstate.BerryDelay-time.Second || due > now+mapstate.BerryDelay {
		t.Fatal("NPC clock", due, now)
	}
	w.ripen(due - time.Second)
	(<-p.finished)()
	if p.nextRipening != due || len(changes) > 0 {
		t.Fatal("premature regrowth")
	}
	w.ripen(due)
	(<-p.finished)()
	if len(changes) != 1 {
		t.Fatal("missing patch")
	}
	patch := <-changes
	w.grid.apply(patch)
	if !w.grid.has(tile{patch.cell.X, patch.cell.Y}, berries) {
		t.Fatal("not visible to AI")
	}
	p.close()
	restored := newWorld(g)
	restored.startPeople(ctx, service)
	defer restored.population.close()
	(<-restored.population.finished)()
	(<-restored.population.finished)()
	saved := restored.population.people[h.id]
	if saved == nil || saved.pos != h.pos || saved.mind.Body != v.Body || saved.mind.uid != v.uid || saved.mind.Bed == nil || saved.mind.bag.MainHand != v.bag.MainHand {
		t.Fatal("resume")
	}
	// The builder owns the bed. Even a nearby human cannot give it away.
	restored.grid = w.grid
	p = restored.population
	guest := &wanderer{id: "human:1:0", rng: rand.New(rand.NewPCG(1, 2)), pos: home.center(), state: "idle"}
	p.add(restored, guest)
	(<-p.finished)()
	guest.mind.Role = "wanderer"
	client := hub.Add(owner, "host")
	players := map[string]observer{owner: {client, home.center(), "game:" + g.ID}}
	invite := func() {
		restored.interact(interaction{client: client, kind: "invite", id: guest.id}, players, now)
		if !guest.mind.busy {
			t.Fatal("invitation not queued")
		}
		(<-p.finished)()
	}
	invite()
	if guest.mind.Invited {
		t.Fatal("foreign bed")
	}
	if _, err = pool.Exec(ctx, "UPDATE bed_access SET owner_id=$1 WHERE game_id=$2", owner, g.ID); err != nil {
		t.Fatal(err)
	}
	bed := v.Bed.tile()
	if !needs.Reserve(g.ID, "other", bed.x, bed.y) {
		t.Fatal("reserve")
	}
	invite()
	if guest.mind.Invited {
		t.Fatal("occupied bed")
	}
	needs.Release(g.ID, "other")
	invite()
	if !guest.mind.Invited || guest.mind.Role != "resident" || guest.mind.Bed == nil || guest.mind.Bed.tile() != bed {
		t.Fatal("invitation failed")
	}
	guest.mind.Offset = 0
	// Walk to the assigned bed, then hold it even after fatigue reaches zero.
	for i := 0; i < 100 && guest.mind.Rest.Kind == ""; i++ {
		now = 14*time.Minute + time.Duration(i)*time.Second/10
		restored.livePerson(guest, now, time.Second/10)
		if guest.mind.busy {
			(<-p.finished)()
		}
	}
	if guest.mind.Rest.Kind != "bed" || needs.Reserve(g.ID, "other", bed.x, bed.y) {
		t.Fatal("assigned bed not occupied", guest.mind.Rest)
	}
	restored.livePerson(guest, 21*time.Minute, time.Second/10)
	if guest.mind.Rest.Kind != "bed" {
		t.Fatal("left before morning")
	}
	restored.livePerson(guest, 22*time.Minute, time.Second/10)
	if !needs.Reserve(g.ID, "other", bed.x, bed.y) {
		t.Fatal("did not release at dawn")
	}
	needs.Release(g.ID, "other")

}

func TestRouteAndMorning(t *testing.T) {
	w := newWorld(game.Game{})
	around(chunk{}, 5, func(c chunk) { w.grid[c] = &terrain{} })
	needs := vitals.New(nil, realtime.NewRouter())
	defer needs.Close()
	w.population = &population{People: &People{Needs: needs}}
	h := &wanderer{id: "h", pos: tile{0, 0}.center(), rng: rand.New(rand.NewPCG(3, 5))}
	v := newPerson(h, 1)
	h.mind = v
	v.uid = "id"
	v.Role = "wanderer"
	v.Offset = 30
	v.Destination = &coordinate{65, 0}
	for i := 1; i < 200; i++ {
		w.livePerson(h, time.Duration(i)*time.Second/10, time.Second/10)
	}
	if h.pos.tile().x < 45 {
		t.Fatalf("lost destination %v", h.pos)
	}
	h.path = nil
	start := 14*time.Minute + 30*time.Second
	v.updated = start
	w.livePerson(h, start, time.Second/10)
	if v.Rest.Kind != "sleep" || v.Wake != start+8*time.Minute {
		t.Fatal(v.Rest, v.Wake)
	}
	w.livePerson(h, start+8*time.Minute-time.Second, time.Second/10)
	if v.Rest.Kind != "sleep" {
		t.Fatal("woke before morning")
	}
	w.livePerson(h, start+8*time.Minute, time.Second/10)
	if v.Rest.Kind != "" {
		t.Fatal("overslept")
	}
}

func TestBerryPatchChangesForaging(t *testing.T) {
	at := tile{-1, -1}
	g := grid{region(at): &terrain{}}
	for i, kind := range []string{"grass-1", mapstate.EmptyBush, "grass-1"} {
		g.apply(change{cell: mapstate.Cell{X: at.x, Y: at.y, Revision: int64(i + 1), Layers: map[string]*string{"flora": &kind}}})
		if g.has(at, berries) != (i != 1) {
			t.Fatal(kind)
		}
	}
}

func TestHarvestClockRequiresLoadedSession(t *testing.T) {
	start := time.Now()
	s := &session{started: start, ended: start.Add(4 * time.Minute), base: 2 * time.Hour}
	m := Manager{worlds: map[string]*session{"game": s}}
	if m.Elapsed("game") >= 0 || m.Elapsed("missing") >= 0 {
		t.Fatal("unloaded clock")
	}
	s.clockReady = true
	if got := m.Elapsed("GAME"); got != 2*time.Hour+4*time.Minute {
		t.Fatal(got)
	}
}

func TestIndependentFarm(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err = db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var owner string
	if err = pool.QueryRow(ctx, "insert into players(login,password_hash) values('test_'||substr(gen_random_uuid()::text,1,8),'test') returning id::text").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM players WHERE id=$1", owner)
	games := game.NewService(game.NewRepository(pool))
	seed := int64(152)
	g, err := games.Create(ctx, owner, "Пшеница", &seed)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM games WHERE id=$1", g.ID)
	hub := realtime.NewHub()
	live := presence.New(hub, games)
	needs := vitals.New(pool, realtime.NewRouter())
	defer needs.Close()
	repo := mapstate.NewRepository(pool)

	changes := make(chan change, 4)
	service := &People{pool, inventory.NewRepository(pool), games, live, needs, func(_ string, c mapstate.Cell, extra ...mapstate.Cell) { changes <- change{cell: c, extra: extra} }}
	w := newWorld(g)
	w.startPeople(ctx, service)
	p := w.population
	(<-p.finished)()
	req := windowRequest{}
	around(chunk{}, radius, func(c chunk) { req.missing = append(req.missing, c) })
	result := loadWindow(ctx, repo, g, req)
	if result.err != nil {
		t.Fatal(result.err)
	}
	w.grid = result.grid
	h := &wanderer{id: "human:0:0", pos: tile{8, 8}.center(), rng: rand.New(rand.NewPCG(10, 20)), state: "idle"}
	p.add(w, h)
	(<-p.finished)()
	v := h.mind
	if v.uid == "" || len(v.bag.Slots) != 0 || v.bag.MainHand != "" {
		t.Fatal("not empty")
	}

	defer p.close()
	v.Role = "wanderer"
	v.Offset = 0
	var now time.Duration
	for i := 0; i < 4000; i++ {
		now += 100 * time.Millisecond
		w.livePerson(h, now, 100*time.Millisecond)
		if v.busy {
			(<-p.finished)()
		}
		if len(changes) > 0 {
			w.grid.apply(<-changes)
		}
		if v.Plot != nil && w.grid.crop(v.Plot.tile()) == "wheat-sown" {
			break
		}
	}
	if v.Plot == nil || w.grid.crop(v.Plot.tile()) != "wheat-sown" {
		t.Fatal("no sowing", v.Task, v.bag)
	}
	now += 48 * time.Minute
	w.ripen(now)
	(<-p.finished)()
	if len(changes) == 0 {
		t.Fatal("no growth")
	}
	w.grid.apply(<-changes)
	v.updated = now
	for i := 0; i < 100 && v.count("wheat-sheaf") == 0; i++ {
		now += 100 * time.Millisecond
		w.livePerson(h, now, 100*time.Millisecond)
		if v.busy {
			(<-p.finished)()
		}
		if len(changes) > 0 {
			w.grid.apply(<-changes)
		}
	}
	if v.count("wheat-sheaf") != 1 || w.grid.crop(v.Plot.tile()) != "stubble" {
		t.Fatal("no harvest", v.Task, v.bag)
	}

	// The wanderer has no workshop. Dry outdoors, wait five active seconds,
	// then replant without foraging for new seed.
	for i := 0; i < 6500; i++ {
		now += 100 * time.Millisecond
		w.livePerson(h, now, 100*time.Millisecond)
		if v.busy {
			(<-p.finished)()
		}
		if len(changes) > 0 {
			w.grid.apply(<-changes)
		}
		if v.count("straw") == 1 && v.Plot != nil && w.grid.crop(v.Plot.tile()) == "wheat-sown" {
			break
		}
	}
	if v.count("straw") != 1 || v.count("wheat-grain") < 2 || v.Plot == nil || w.grid.crop(v.Plot.tile()) != "wheat-sown" {
		t.Fatal("no second sowing", v.Task, v.bag, v.Dryer)
	}
}
