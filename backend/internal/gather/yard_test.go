package gather

import (
	"context"
	"errors"
	"testing"
	"time"

	"game/backend/internal/mapstate"
)

type yardFixture struct {
	*worldFix
	uid string
	now time.Duration
}

func yard(t *testing.T) *yardFixture {
	w := newWorld(t)
	f := &yardFixture{worldFix: w, uid: w.player(t)}
	w.stand(t, f.uid, 8, 8)
	w.svc.Elapsed = func(string) time.Duration { return f.now }
	return f
}
func (f *yardFixture) put(t *testing.T, slot int, slug string, n int) {
	t.Helper()
	tag, err := f.pool.Exec(context.Background(), `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,$3,id,$4 FROM items WHERE slug=$5`, f.gameID, f.uid, slot, n, slug)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatal(err, slug)
	}
}
func (f *yardFixture) act(t *testing.T, kind string, want error) Result {
	t.Helper()
	r, err := f.svc.Gather(context.Background(), f.gameID, f.uid, 7, 8, kind)
	if !errors.Is(err, want) {
		t.Fatalf("%s got %v want %v", kind, err, want)
	}
	return r
}
func (f *yardFixture) place(t *testing.T, slug string, want error) Result {
	t.Helper()
	r, err := f.svc.Place(context.Background(), f.gameID, f.uid, 7, 8, 0, slug)
	if !errors.Is(err, want) {
		t.Fatalf("%s got %v want %v", slug, err, want)
	}
	return r
}
func checkQty(t *testing.T, r Result, slug string, want int) {
	t.Helper()
	n := 0
	for _, s := range r.Inventory.Slots {
		if s.Item.Slug == slug {
			n += s.Quantity
		}
	}
	if n != want {
		t.Fatalf("%s: %d want %d", slug, n, want)
	}
}

func TestStookAndManual(t *testing.T) {
	f := yard(t)
	ctx := context.Background()
	f.put(t, 0, "wheat-sheaf", 2)
	f.put(t, 1, "wheat-sheaf", 6)
	if _, err := f.pool.Exec(ctx, "INSERT INTO map_cells(game_id,x,y,layer,value) VALUES($1,7,8,'flora','stubble')", f.gameID); err != nil {
		t.Fatal(err)
	}
	checkQty(t, f.place(t, "wheat-sheaf", nil), "wheat-sheaf", 2)
	f.act(t, "yard-remove", ErrBlocked)
	f.act(t, "yard-load", ErrBlocked)
	f.now = 8*time.Minute - time.Millisecond
	f.act(t, "yard-take", ErrBlocked)
	f.now += time.Millisecond
	r := f.act(t, "yard-take", nil)
	checkQty(t, r, "dry-sheaf", 6)
	if r.Cell.Layers["feature"] != nil {
		t.Fatal("stook remained")
	}
	f.assertFlora(t, 7, 8, strPtr("stubble"))
	f.act(t, "yard-take", ErrAlreadyTaken)
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.svc.Gather(cancelCtx, f.gameID, f.uid, 8, 8, "hand-thresh"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	f.svc.PersonalFields = true
	r, err := f.svc.Gather(ctx, f.gameID, f.uid, 8, 8, "hand-thresh")
	if err != nil {
		t.Fatal(err)
	}
	checkQty(t, r, "dry-sheaf", 5)
	checkQty(t, r, "wheat-grain", 3)
	checkQty(t, r, "straw", 1)
}

func TestRackOccupancyCancelAndResume(t *testing.T) {
	f := yard(t)
	f.put(t, 0, mapstate.Rack, 1)
	f.put(t, 1, "wheat-sheaf", 20)
	// Second half overlaps the player. No first half may survive.
	f.place(t, mapstate.Rack, ErrBlocked)
	if f.cellCount(t) != 0 {
		t.Fatal("partial rack")
	}
	ctx := context.Background()
	if _, err := f.svc.Place(ctx, f.gameID, f.uid, 7, 7, 0, mapstate.Rack); err != nil {
		t.Fatal(err)
	}
	act := func(k string, want error) Result {
		t.Helper()
		r, err := f.svc.Gather(ctx, f.gameID, f.uid, 8, 7, k)
		if !errors.Is(err, want) {
			t.Fatal(k, err, want)
		}
		return r
	}
	if len(act("yard-load", nil).Cells) != 1 {
		t.Fatal("missing second half")
	}
	f.now = 3 * time.Minute
	checkQty(t, act("yard-cancel", nil), "wheat-sheaf", 20)
	act("yard-load", nil)
	f.now = 4 * time.Minute
	act("yard-take", ErrBlocked)
	act("yard-load", ErrBlocked)
	f.now = 7 * time.Minute
	checkQty(t, act("yard-take", nil), "dry-sheaf", 20)
	checkQty(t, act("yard-remove", nil), mapstate.Rack, 1)
}

func TestThreshingPartialAndConcurrent(t *testing.T) {
	f := yard(t)
	ctx := context.Background()
	f.put(t, 0, mapstate.Thresher, 1)
	f.put(t, 1, "dry-sheaf", 12)
	f.place(t, mapstate.Thresher, ErrBlocked)
	if _, err := f.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value) SELECT $1,x,y,'floor','wood-floor' FROM generate_series(7,8) x,generate_series(8,9) y`, f.gameID); err != nil {
		t.Fatal(err)
	}
	r := f.place(t, mapstate.Thresher, nil)
	if len(r.Cells) != 3 {
		t.Fatal("missing footprint")
	}
	checkQty(t, f.act(t, "yard-load", nil), "dry-sheaf", 2)
	f.act(t, "yard-hit", ErrInvalidKind)
	if _, err := f.pool.Exec(ctx, `INSERT INTO player_equipment(game_id,player_id,slot,item_id) SELECT $1,$2,'main_hand',id FROM items WHERE slug='flail'`, f.gameID, f.uid); err != nil {
		t.Fatal(err)
	}
	f.act(t, "yard-hit", nil)
	f.act(t, "yard-take", ErrBlocked)
	for i := 0; i < 3; i++ {
		f.act(t, "yard-hit", nil)
	}
	other := f.player(t)
	f.stand(t, other, 8, 8)
	f.svc.PersonalFields = true
	if _, err := f.svc.Gather(ctx, f.gameID, other, 8, 9, "yard-take"); !errors.Is(err, ErrBlocked) {
		t.Fatal(err)
	}
	f.svc.PersonalFields = false
	f.fillBag(t, other)
	if _, err := f.pool.Exec(ctx, "DELETE FROM inventory_slots WHERE game_id=$1 AND player_id=$2 AND slot_index=0", f.gameID, other); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Gather(ctx, f.gameID, other, 8, 9, "yard-take"); !errors.Is(err, ErrBagFull) {
		t.Fatal(err)
	}
	if f.slotCount(t, other) != 19 {
		t.Fatal("partial output")
	}
	r = f.act(t, "yard-take", nil)
	checkQty(t, r, "wheat-grain", 5)
	checkQty(t, r, "straw", 2)
	f.act(t, "yard-remove", ErrBlocked)
	for i := 0; i < 2; i++ {
		f.act(t, "yard-hit", nil)
	}
	results := make(chan error, 2)
	for _, at := range [][2]int{{7, 8}, {8, 9}} {
		go func() { _, err := f.svc.Gather(ctx, f.gameID, f.uid, at[0], at[1], "yard-take"); results <- err }()
	}
	a, b := <-results, <-results
	if !(a == nil && b == ErrBlocked || b == nil && a == ErrBlocked) {
		t.Fatal(a, b)
	}
	for i := 0; i < 24; i++ {
		f.act(t, "yard-hit", nil)
	}
	f.act(t, "yard-hit", ErrBlocked)
	r = f.act(t, "yard-take", nil)
	checkQty(t, r, "wheat-grain", 50)
	checkQty(t, r, "straw", 20)
	checkQty(t, f.act(t, "yard-remove", nil), mapstate.Thresher, 1)
}

func TestBaleReturnsOne(t *testing.T) {
	f := yard(t)
	f.put(t, 0, mapstate.Bale, 2)
	checkQty(t, f.place(t, mapstate.Bale, nil), mapstate.Bale, 1)
	f.act(t, "yard-load", ErrInvalidKind)
	checkQty(t, f.act(t, "yard-remove", nil), mapstate.Bale, 2)
	f.act(t, "yard-remove", ErrAlreadyTaken)
}
