package simulation

import (
	"context"
	"encoding/json"
	"errors"
	"game/backend/internal/db"
	"game/backend/internal/game"
	"game/backend/internal/inventory"
	"game/backend/internal/realtime"
	"game/backend/internal/vitals"
	"os"
	"testing"
	"time"
)

func testPeople() (*world, map[string]observer) {
	hub := realtime.NewHub()
	players := map[string]observer{}
	for _, k := range []string{"a", "b", "c"} {
		players[k] = observer{hub.Add(k, k), tile{}.center(), "game:test"}
	}
	w := &world{grid: grid{chunk{}: &terrain{}}, population: &population{people: map[string]*wanderer{}, tasks: make(chan work, 96)}}
	for k, item := range map[string]string{"x": "wood", "y": "stone"} {
		v := &person{uid: k, biography: biography{Body: vitals.Fresh()}}
		v.bag.Slots = []inventory.Slot{{Item: inventory.Item{Slug: item}, Quantity: 16}}
		w.population.people[k] = &wanderer{id: k, mind: v, pos: tile{}.center()}
	}
	return w, players
}
func TestConversationExclusion(t *testing.T) {
	for _, key := range []string{"x", "b"} {
		w, players := testPeople()
		p := w.population
		reject := func(msg string) { t.Fatal(msg) }
		w.startConversation("a", key, players, 0, reject)
		s := p.talks["a"]
		if s == nil || s != p.talks[key] {
			t.Fatal("pair")
		}
		for _, id := range []string{"a", key} {
			msg := ""
			w.startConversation("c", id, players, 0, func(m string) { msg = m })
			if msg == "" || p.talks["c"] != nil {
				t.Fatal("double booking")
			}
		}
		w.announceTalks(players, 0)
		e := <-players["c"].client.Events()
		var ids []string
		if e.Type != "talking" || json.Unmarshal(e.Payload, &ids) != nil || len(ids) != 2 || ids[0] != "a" || ids[1] != key {
			t.Fatal(e)
		}
		delete(players, "a")
		w.checkTalks(players, time.Second)
		w.announceTalks(players, time.Second)
		if clear := <-players["c"].client.Events(); string(clear.Payload) != "[]" {
			t.Fatal("bad reset", string(clear.Payload))
		}
		if len(p.talks) > 0 || p.people["x"].mind.busy {
			t.Fatal("leaked lock")
		}
	}
}
func TestConversationDistanceTimeoutAndRevision(t *testing.T) {
	w, players := testPeople()
	p := w.population
	w.startConversation("a", "b", players, 0, func(m string) { t.Fatal(m) })
	s := p.talks["a"]
	p.command("a", tradeCommand{ID: s.id, Action: "join"}, 0)
	if !s.invited {
		t.Fatal("joined own invitation")
	}
	w.checkTalks(players, 15*time.Second)
	if len(p.talks) > 0 {
		t.Fatal("timeout")
	}
	s = p.begin([2]string{"a", "b"}, [2]observer{players["a"], players["b"]}, 0)
	s.stock = [2]offer{{"wood": 4}, {"stone": 2}}
	cmd := func(u, a string, r int, g offer) {
		p.command(u, tradeCommand{ID: s.id, Revision: r, Action: a, Give: g, Take: offer{"wood": 9}}, 0)
	}
	for _, n := range []int{-1, 0, 5} {
		cmd("a", "edit", 0, offer{"wood": n})
	}
	if s.revision != 0 {
		t.Fatal("invalid quantity")
	}
	cmd("a", "edit", 0, offer{"wood": 3})
	cmd("a", "accept", 1, nil)
	if !s.ready[0] || len(s.offers[1]) != 0 {
		t.Fatal("peer modified")
	}
	cmd("b", "edit", 1, offer{"stone": 2})
	cmd("b", "accept", 1, nil)
	if s.ready != [2]bool{} || s.revision != 2 {
		t.Fatal("stale confirmation")
	}
	o := players["b"]
	o.point = tile{3, 0}.center()
	players["b"] = o
	w.checkTalks(players, time.Second)
	if len(p.talks) > 0 {
		t.Fatal("distance")
	}
}
func TestMeetingAndReserves(t *testing.T) {
	w, players := testPeople()
	p := w.population
	v := p.people["x"].mind
	v.project = offer{"wood": 16}
	w.encounters(0)
	if len(p.talks) != 0 {
		t.Fatal("sold project")
	}
	v.project = nil
	w.encounters(2 * time.Second)
	s := p.talks["x"]
	if s == nil || s != p.talks["y"] || !v.busy {
		t.Fatal("meeting")
	}
	w.interact(interaction{client: players["a"].client, kind: "invite", id: "x"}, players, 2*time.Second)
	if len(p.tasks) > 0 || p.talks["x"] != s {
		t.Fatal("housing bypass")
	}
	w.checkTalks(players, 5*time.Second)
	if len(p.tasks) != 1 || !s.settling {
		t.Fatal("settlement")
	}
	p.end(s, "")
	w.encounters(7 * time.Second)
	if len(p.talks) != 0 {
		t.Fatal("repeat")
	}
	needs := offer{"wood": 1}
	if value(offer{"wood": 2}, needs) != 9 || counter(offer{"wood": 2}, offer{"stone": 4}, needs)["stone"] != 1 {
		t.Fatal("marginal value")
	}
}

func TestBarterSQL(t *testing.T) {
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
	var users [2]string
	for i := range users {
		if err = pool.QueryRow(ctx, "INSERT INTO players(login,password_hash) VALUES ('test_'||substr(gen_random_uuid()::text,1,8),'test') RETURNING id::text").Scan(&users[i]); err != nil {
			t.Fatal(err)
		}
		defer pool.Exec(ctx, "DELETE FROM players WHERE id=$1", users[i])
	}
	g, err := game.NewService(game.NewRepository(pool)).Create(ctx, users[0], "Обмен", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM games WHERE id=$1", g.ID)
	bags := inventory.NewRepository(pool)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	for i, items := range []offer{{"wood": 4, "stone": 3}, {"chest": 20}} {
		for k, n := range items {
			if err = bags.Grant(ctx, tx, g.ID, users[i], k, n); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	swap := [2]offer{{"wood": 2, "stone": 1}, {"chest": 1}}
	if _, err = bags.Settle(ctx, g.ID, g.ID, users, [2]int64{}, swap); !errors.Is(err, inventory.ErrBagFull) {
		t.Fatal(err)
	}
	swap[1]["chest"] = 2
	result, err := bags.Settle(ctx, g.ID, g.ID, users, [2]int64{}, swap)
	if err != nil || contents(result[0])["wood"] != 2 || contents(result[1])["chest"] != 18 || result[0].BagVersion != 1 {
		t.Fatal(err, result)
	}
	if _, err = bags.Settle(ctx, g.ID, g.ID, users, [2]int64{1, 1}, swap); err == nil {
		t.Fatal("replay")
	}
	if _, err = bags.Settle(ctx, g.ID, users[0], users, [2]int64{}, swap); !errors.Is(err, inventory.ErrStaleTrade) {
		t.Fatal(err)
	}
	// Two gifts against identical versions, in opposite lock order.
	done := make(chan error, 2)
	for i := range users {
		go func() {
			_, e := bags.Settle(ctx, g.ID, users[i], [2]string{users[i], users[1-i]}, [2]int64{1, 1}, [2]offer{{"wood": 1}, nil})
			done <- e
		}()
	}
	a, b := <-done, <-done
	if a != nil {
		a, b = b, a
	}
	if a != nil || !errors.Is(b, inventory.ErrStaleTrade) {
		t.Fatal(a, b)
	}
	var count int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM trades WHERE game_id=$1", g.ID).Scan(&count); err != nil || count != 2 {
		t.Fatal(count, err)
	}
}

// Drive the actual session commands and the bounded SQL queue for all roles.
func TestConversationSettlement(t *testing.T) {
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
	var ids [2]string
	for i := range ids {
		if err = pool.QueryRow(ctx, "INSERT INTO players(login,password_hash) VALUES ('test_'||substr(gen_random_uuid()::text,1,8),'test') RETURNING id::text").Scan(&ids[i]); err != nil {
			t.Fatal(err)
		}
		defer pool.Exec(ctx, "DELETE FROM players WHERE id=$1", ids[i])
	}
	bags := inventory.NewRepository(pool)
	for n := 0; n <= 2; n++ {
		g, e := game.NewService(game.NewRepository(pool)).Create(ctx, ids[0], "Переговоры", nil)
		if e != nil {
			t.Fatal(e)
		}
		defer pool.Exec(ctx, "DELETE FROM games WHERE id=$1", g.ID)
		w, _ := testPeople()
		p := w.population
		p.People = &People{Pool: pool, Bags: bags}
		p.game = g.ID
		players := map[string]observer{}
		hub := realtime.NewHub()
		keys := ids
		for i, k := range []string{"x", "y"} {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err = bags.Grant(ctx, tx, g.ID, ids[i], []string{"wood", "stone"}[i], 16); err != nil {
				tx.Rollback(ctx)
				t.Fatal(err)
			}
			if err = tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if i < 2-n {
				delete(p.people, k)
				players[ids[i]] = observer{hub.Add(ids[i], "player"), tile{}.center(), "game:" + g.ID}
			} else {
				keys[i] = k
				v := p.people[k].mind
				v.uid = ids[i]
				v.bag, err = bags.List(ctx, g.ID, ids[i])
				if err != nil {
					t.Fatal(err)
				}
			}
		}
		run := func() {
			t.Helper()
			select {
			case task := <-p.tasks:
				task(ctx)()
			default:
				t.Fatal("expected queued work", n)
			}
		}
		if n == 2 {
			w.encounters(0)
			w.checkTalks(players, 3*time.Second)
		} else {
			w.startConversation(keys[0], keys[1], players, 0, func(m string) { t.Fatal(m) })
			s := p.talks[keys[0]]
			cmd := func(i int, action string, give, take offer) {
				p.command(keys[i], tradeCommand{ID: s.id, Revision: s.revision, Action: action, Give: give, Take: take}, time.Second)
			}
			if n == 0 {
				cmd(1, "join", nil, nil)
			}
			run()
			if n == 1 {
				cmd(0, "edit", nil, offer{"stone": 1})
				cmd(0, "accept", nil, nil)
				if len(p.tasks) != 0 {
					t.Fatal("unpaid withdrawal")
				}
			}
			cmd(0, "edit", offer{"wood": 1}, offer{"stone": 1})
			if n == 0 {
				cmd(1, "edit", offer{"stone": 1}, nil)
				cmd(1, "accept", nil, nil)
			}
			cmd(0, "accept", nil, nil)
			cmd(0, "accept", nil, nil)
		}
		run()
		if len(p.talks) != 0 || len(p.tasks) != 0 {
			t.Fatal("unfinished or repeated trade")
		}
		for i, uid := range ids {
			bag, err := bags.List(ctx, g.ID, uid)
			if err != nil || bag.BagVersion != 1 || contents(bag)["wood"]+contents(bag)["stone"] != 16 {
				t.Fatal(n, bag, err)
			}
			if h := p.people[keys[i]]; h != nil && (h.mind.busy || h.mind.bag.BagVersion != 1) {
				t.Fatal("stale NPC")
			}
		}
	}
}

func BenchmarkCrowdedMeetings(b *testing.B) {
	w, _ := testPeople()
	for i := 0; i < populationLimit; i++ {
		id := string(rune(1000 + i))
		v := *w.population.people["x"].mind
		v.uid = id
		w.population.people[id] = &wanderer{id: id, mind: &v, pos: tile{}.center()}
	}
	delete(w.population.people, "x")
	delete(w.population.people, "y")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.encounters(time.Duration(i) * 2 * time.Second)
	}
}
