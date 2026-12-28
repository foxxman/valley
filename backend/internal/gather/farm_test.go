package gather

import (
	"context"
	"errors"
	"game/backend/internal/mapstate"
	"game/backend/internal/worldgen"
	"testing"
	"time"
)

func TestFieldLifecycle(t *testing.T) {
	w := newWorld(t)
	id := w.gameID
	p := w.player(t)
	w.stand(t, p, 8, 8)
	ctx := context.Background()
	g, err := w.svc.games.Find(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var now time.Duration
	w.svc.Elapsed = func(string) time.Duration { return now }
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := w.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	hand := func(tool string) {
		exec(`INSERT INTO player_equipment(game_id,player_id,slot,item_id) SELECT $1,$2,'main_hand',id FROM items WHERE slug=$3
 ON CONFLICT(game_id,player_id,slot) DO UPDATE SET item_id=excluded.item_id`, id, p, tool)
	}
	act := func(kind string, want error) Result {
		t.Helper()
		r, err := w.svc.Gather(ctx, id, p, 8, 8, kind)
		if !errors.Is(err, want) {
			t.Fatalf("%s: %v want %v", kind, err, want)
		}
		return r
	}
	act("till", ErrInvalidKind)
	hand("wood-hoe")
	exec("INSERT INTO map_cells(game_id,x,y,layer,value) VALUES($1,7,7,'feature','chest')", id)
	act("till", ErrBlocked)
	exec("DELETE FROM map_cells WHERE game_id=$1", id)
	for i := 0; i < 3; i++ {
		act("till", nil)
	}
	w.assertFlora(t, 8, 8, strPtr("tilled"))
	act("sow", ErrMissingItem)
	exec(`INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity) SELECT $1,$2,0,id,2 FROM items WHERE slug='wheat-grain'`, id, p)
	act("sow", nil)
	act("sow", ErrBlocked)
	act("reap", ErrAlreadyTaken)
	act("uproot", nil)
	now = 5 * time.Minute
	ripen := func(n int) {
		t.Helper()
		cells, err := mapstate.RipenFlora(ctx, w.pool, g, now)
		if err != nil || len(cells) != n {
			t.Fatal(cells, err)
		}
	}
	ripen(0)
	act("sow", nil)
	if w.slotCount(t, p) != 0 {
		t.Fatal("seed not spent")
	}
	for _, step := range []struct {
		minutes int
		want    string
	}{{4, "wheat-sprout"}, {28, "wheat-heading"}, {48, "wheat-ripe"}} {
		now = time.Duration(5+step.minutes)*time.Minute - time.Millisecond
		ripen(0)
		now += time.Millisecond
		ripen(1)
		w.assertFlora(t, 8, 8, &step.want)
	}
	act("uproot", ErrBlocked)
	other := w.player(t)
	w.stand(t, other, 8, 8)
	w.svc.PersonalFields = true
	if _, err := w.svc.Gather(ctx, id, other, 8, 8, "reap"); !errors.Is(err, ErrBlocked) {
		t.Fatal(err)
	}
	w.svc.PersonalFields = false
	w.fillBag(t, other)
	exec(`INSERT INTO player_equipment(game_id,player_id,slot,item_id) SELECT $1,$2,'main_hand',id FROM items WHERE slug='stone-sickle'`, id, other)
	if _, err := w.svc.Gather(ctx, id, other, 8, 8, "reap"); !errors.Is(err, ErrBagFull) {
		t.Fatal(err)
	}
	w.assertFlora(t, 8, 8, strPtr("wheat-ripe"))
	for i := 0; i < 2; i++ {
		act("reap", nil)
	}
	r := act("reap", nil)
	if len(r.Inventory.Slots) != 1 || r.Inventory.Slots[0].Item.Slug != "wheat-sheaf" {
		t.Fatal(r)
	}
	act("reap", ErrAlreadyTaken)
	act("clear-stubble", nil)
	w.assertFlora(t, 8, 8, strPtr("stubble"))
	act("clear-stubble", nil)
	act("restore", ErrBlocked)
	hand("stone-shovel")
	act("restore", nil)
	w.assertFlora(t, 8, 8, nil)
	hand("stone-hoe")
	act("till", nil)
	w.assertFlora(t, 8, 8, strPtr("tilled"))
}

func TestWildHarvestAndRegrowth(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	g, err := w.svc.games.Find(ctx, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	for cx := -30; cx <= 30; cx++ {
		c, _ := worldgen.Meadow(g.GeneratorVersion, g.WorldSeed, cx, 1)
		for i, b := range c {
			if b.Flora != "wild-wheat" {
				continue
			}
			x, y := cx*16+i%16, 16+i/16
			p := w.player(t)
			w.stand(t, p, x, y)
			take := func() (Result, error) { return w.svc.Gather(ctx, g.ID, p, x, y, "wild-wheat") }
			r, err := take()
			if err != nil || len(r.Inventory.Slots) != 1 || r.Inventory.Slots[0].Item.Slug != "wheat-grain" {
				t.Fatal(r, err)
			}
			if _, err = take(); !errors.Is(err, ErrAlreadyTaken) {
				t.Fatal(err)
			}
			if _, err = mapstate.RipenFlora(ctx, w.pool, g, 120*time.Minute); err != nil {
				t.Fatal(err)
			}
			if _, err = take(); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("no wheat")
}

func TestBoundedGrowthCatchup(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	g, err := w.svc.games.Find(ctx, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value,ripe_at_ms)
 SELECT $1,x,-300,'flora','wheat-sown',240000 FROM generate_series(1,129) x`, g.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{64, 64, 1, 0} {
		cells, err := mapstate.RipenFlora(ctx, w.pool, g, 50*time.Minute)
		if err != nil || len(cells) != want {
			t.Fatal(len(cells), err)
		}
		for _, c := range cells {
			if *c.Layers["flora"] != "wheat-ripe" {
				t.Fatal(c)
			}
		}
	}
}

func TestSicklesCompeteForOneSheaf(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	_, err := w.pool.Exec(ctx, "INSERT INTO map_cells(game_id,x,y,layer,value) VALUES($1,8,8,'flora','wheat-ripe')", w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	players := []string{w.player(t), w.player(t)}
	for _, p := range players {
		w.stand(t, p, 8, 8)
		_, err = w.pool.Exec(ctx, `INSERT INTO player_equipment(game_id,player_id,slot,item_id) SELECT $1,$2,'main_hand',id FROM items WHERE slug='stone-sickle'`, w.gameID, p)
		if err != nil {
			t.Fatal(err)
		}
	}
	results := make(chan error, 2)
	for _, p := range players {
		go func() {
			_, err := w.svc.Gather(ctx, w.gameID, p, 8, 8, "reap")
			results <- err
		}()
	}
	a, b := <-results, <-results
	if !(a == nil && b == ErrAlreadyTaken || b == nil && a == ErrAlreadyTaken) {
		t.Fatal(a, b)
	}
	if w.slotCount(t, players[0])+w.slotCount(t, players[1]) != 1 {
		t.Fatal("duplicated harvest")
	}
	w.assertFlora(t, 8, 8, strPtr("stubble"))
}
