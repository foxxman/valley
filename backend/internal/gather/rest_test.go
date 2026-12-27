package gather

import (
	"context"
	"encoding/json"
	"game/backend/internal/craft"
	"game/backend/internal/mapstate"
	"game/backend/internal/realtime"
	"game/backend/internal/vitals"
	"testing"
	"time"
)

func TestRestCatalog(t *testing.T) {
	for _, k := range []string{"bed", "soft-bed", "royal-bed", "chair", "sleeping-bag", "straw-mat", "campfire", "window", "stove", "table", "rug", "wardrobe", "nightstand", "planter", "painting"} {
		r, ok := craft.Find(k)
		n, can := breakable(k)
		if !ok || !can || n.Target.Layer != mapstate.PlacementLayer(k) || n.Loot[0].Slug != k || r.ResultSlug != k || len(r.Ingredients) == 0 {
			t.Fatal(k)
		}
	}
}

func TestBedOccupancyAndOfflineFreeze(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	a, b := w.player(t), w.player(t)
	w.stand(t, a, 8, 8)
	_, err := w.pool.Exec(ctx, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,0,id,1 FROM items WHERE slug='bed'`, w.gameID, a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.svc.Place(ctx, w.gameID, a, 9, 8, 0, "bed"); err != nil {
		t.Fatal(err)
	}
	s := vitals.New(w.pool, w.router)
	w.svc.Vitals = s
	type status struct {
		vitals.State
		Rest  vitals.Rest
		Error string
	}
	var read func(*realtime.Client) status
	read = func(c *realtime.Client) status {
		t.Helper()
		select {
		case env := <-c.Events():
			if env.Type == "rest_pose" {
				return read(c)
			}
			var v status
			if env.Type != "vitals" || json.Unmarshal(env.Payload, &v) != nil {
				t.Fatal(env.Type)
			}
			return v
		case <-time.After(3 * time.Second):
			t.Fatal("no vitals")
			return status{}
		}
	}
	join := func(id string) *realtime.Client {
		c := w.hub.Add(id, "name")
		s.Join(w.gameID, c, 272, 272)
		read(c)
		s.Step(w.gameID, c, 272, 272, false, true, time.Now())
		return c
	}
	ca, cb := join(a), join(b)
	rest := func(c *realtime.Client, kind string) {
		e, _ := realtime.NewEnvelope("rest", "game:"+w.gameID, map[string]any{"kind": kind, "x": 9, "y": 8})
		if err := w.router.Dispatch(ctx, c, e); err != nil {
			t.Error(err)
		}
	}
	finish, err := s.Begin(w.gameID, a, 12, 70)
	if err != nil {
		t.Fatal(err)
	}
	finish(true)
	before := read(ca)
	rest(ca, "chair")
	if read(ca).Error == "" {
		t.Fatal("wrong furniture")
	}
	rest(ca, "bed")
	if read(ca).Rest.Kind != "bed" {
		t.Fatal("sleep")
	}
	rest(cb, "bed")
	if read(cb).Error == "" {
		t.Fatal("occupied")
	}
	s.Leave(w.gameID, ca)
	rest(cb, "bed")
	if read(cb).Error == "" {
		t.Fatal("private bed")
	}
	if _, err := w.pool.Exec(ctx, "UPDATE bed_access SET public=true WHERE game_id=$1 AND owner_id=$2", w.gameID, a); err != nil {
		t.Fatal(err)
	}
	rest(cb, "bed")
	if read(cb).Rest.Kind != "bed" {
		t.Fatal("release")
	}
	s.Changed(w.gameID, mapstate.Cell{X: 9, Y: 8, Layers: map[string]*string{"feature": nil}})
	if read(cb).Rest.Kind != "" {
		t.Fatal("removed bed")
	}
	s.Close()
	s = vitals.New(w.pool, realtime.NewRouter())
	defer s.Close()
	ca = w.hub.Add(a, "name")
	s.Join(w.gameID, ca, 272, 272)
	if got := read(ca); got.State != before.State || got.Rest.Kind != "" {
		t.Fatalf("got %+v want %+v", got, before)
	}
}

func TestWildBerriesOnceWithFullBag(t *testing.T) {
	w := newWorld(t)
	id := w.player(t)
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, "UPDATE games SET generator_version=3, world_seed=152 WHERE id=$1", w.gameID); err != nil {
		t.Fatal(err)
	}
	const x, y = 5, 8
	w.stand(t, id, x, y)
	w.fillBag(t, id)
	if _, err := w.pool.Exec(ctx, `INSERT INTO player_vitals VALUES ($1,$2,'{"health":100,"food":32,"stamina":100}')`, w.gameID, id); err != nil {
		t.Fatal(err)
	}
	service := vitals.New(w.pool, w.router)
	defer service.Close()
	w.svc.Vitals = service
	c := w.hub.Add(id, "user")
	service.Join(w.gameID, c, 176, 272)
	read := func() float64 {
		select {
		case ev := <-c.Events():
			var s vitals.State
			if err := json.Unmarshal(ev.Payload, &s); err != nil {
				t.Fatal(err)
			}
			return s.Food
		case <-time.After(3 * time.Second):
			t.Fatal("no state")
			return 0
		}
	}
	if read() != 32 {
		t.Fatal("initial food")
	}
	if _, err := w.svc.Gather(ctx, w.gameID, id, x+1, y, "berries"); err != ErrAlreadyTaken {
		t.Fatalf("forged berry %v", err)
	}
	if _, err := w.svc.Gather(ctx, w.gameID, id, x, y, "berries"); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != 57 {
		t.Fatal(got)
	}
	if _, err := w.svc.Gather(ctx, w.gameID, id, x, y, "berries"); err != ErrAlreadyTaken {
		t.Fatal(err)
	}
}

func TestBerryRegrowth(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, "UPDATE games SET generator_version=3, world_seed=152 WHERE id=$1", w.gameID); err != nil {
		t.Fatal(err)
	}
	g, err := w.svc.games.Find(ctx, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	now := 47 * time.Minute
	w.svc.Elapsed = func(id string) time.Duration {
		if id != g.ID {
			t.Error("wrong clock")
		}
		return now
	}
	const x, y = 5, 8
	a, b := w.player(t), w.player(t)
	w.stand(t, a, x, y)
	w.stand(t, b, x, y)
	pick := func(id string) error {
		result, err := w.svc.Gather(ctx, g.ID, id, x, y, "berries")
		if err == nil {
			if v := result.Cell.Layers["flora"]; v == nil || *v != mapstate.EmptyBush {
				t.Error("bush disappeared")
			}
		}
		return err
	}
	ripen := func(when time.Duration, expected int) {
		cells, err := mapstate.RipenBerries(ctx, w.pool, g, when)
		if err != nil || len(cells) != expected {
			t.Fatalf("at %v: %v %v", when, cells, err)
		}
		if expected > 0 && (cells[0].Revision == 0 || cells[0].X != x || cells[0].Y != y || *cells[0].Layers["flora"] != "grass-1") {
			t.Fatal(cells)
		}
	}
	// Old harvested cells include flowers. Only a natural berry can be revived.
	if _, err = w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value,ripe_at_ms)
 VALUES ($1,5,8,'flora',NULL,0),($1,8,8,'flora',NULL,0)`, g.ID); err != nil {
		t.Fatal(err)
	}
	ripen(now, 1)
	var cleared bool
	if err = w.pool.QueryRow(ctx, "SELECT value IS NULL AND ripe_at_ms IS NULL FROM map_cells WHERE game_id=$1 AND x=8 AND y=8", g.ID).Scan(&cleared); err != nil || !cleared {
		t.Fatal("legacy non-berry", err)
	}
	if err := pick(a); err != nil {
		t.Fatal(err)
	}
	now += 72 * time.Minute
	ripen(now-time.Millisecond, 0)
	if err := pick(b); err != ErrAlreadyTaken {
		t.Fatal("premature", err)
	}
	ripen(now, 1)
	ripen(now, 0)
	done := make(chan error, 2)
	for _, id := range []string{a, b} {
		go func() { done <- pick(id) }()
	}
	first, second := <-done, <-done
	if !(first == nil && second == ErrAlreadyTaken || second == nil && first == ErrAlreadyTaken) {
		t.Fatal("duplicate harvest", first, second)
	}
	ripen(now+72*time.Minute-time.Millisecond, 0)
	ripen(now+72*time.Minute, 1)
}
