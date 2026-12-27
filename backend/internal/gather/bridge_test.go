package gather

import (
	"context"
	"errors"
	"testing"

	"game/backend/internal/mapstate"
)

// Seed 1, v3. Open water across a negative chunk boundary.
func TestBridgeAcrossChunks(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	const x, y = -32, 57
	if _, err := w.pool.Exec(ctx, "UPDATE games SET generator_version=3 WHERE id=$1", w.gameID); err != nil {
		t.Fatal(err)
	}
	a, b := w.player(t), w.player(t)
	for _, p := range []string{a, b} {
		w.stand(t, p, x, y+1)
		if _, err := w.pool.Exec(ctx, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
   SELECT $1,$2,CASE WHEN slug='wood-post' THEN 0 ELSE 1 END,id,6 FROM items WHERE slug IN ('wood-post','wood-bridge')`, w.gameID, p); err != nil {
			t.Fatal(err)
		}
	}
	// Outer piers are installed from the water on either side.
	for _, dx := range []int{-3, 0, 3} {
		who := a
		if dx != 0 {
			who = w.player(t)
			w.stand(t, who, x+dx, y-1)
			if _, err := w.pool.Exec(ctx, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity) SELECT $1,$2,0,id,1 FROM items WHERE slug='wood-post'`, w.gameID, who); err != nil {
				t.Fatal(err)
			}
		}
		r, err := w.svc.Place(ctx, w.gameID, who, x+dx, y, 0, "wood-post")
		if err != nil || r.Cell.Layers["feature"] == nil || *r.Cell.Layers["feature"] != mapstate.BridgePost {
			t.Fatal(r, err)
		}
	}
	place := func(p string, dx int, plan string) (Result, error) {
		return w.svc.PlaceConfirmed(ctx, w.gameID, p, x+dx, y, 1, mapstate.Bridge, plan)
	}
	// A failed debit must roll back both cells. The same span is built below.
	if _, err := w.svc.PlaceConfirmed(ctx, w.gameID, a, x+1, y, 0, mapstate.Bridge, "0,0;1,0"); !errors.Is(err, ErrMissingItem) {
		t.Fatal("wrong slot", err)
	}
	if _, err := place(a, 1, "0,0"); !errors.Is(err, ErrBlocked) {
		t.Fatal("stale plan", err)
	}
	if _, err := place(a, 0, "0,0"); err != nil {
		t.Fatal(err)
	}
	if r, err := place(a, -1, "-1,0;0,0"); err != nil || len(r.Cells) != 1 || r.Cell.Revision == 0 {
		t.Fatal(r, err)
	}
	done := make(chan error, 2)
	for _, p := range []string{a, b} {
		go func() { _, err := place(p, 1, "0,0;1,0"); done <- err }()
	}
	first, second := <-done, <-done
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrBlocked) {
		t.Fatal(first, second)
	}
	var paid int
	balance := func() int {
		if err := w.pool.QueryRow(ctx, `SELECT sum(quantity) FROM inventory_slots JOIN items ON items.id=item_id WHERE game_id=$1 AND slug='wood-bridge'`, w.gameID).Scan(&paid); err != nil {
			t.Fatal(err)
		}
		return paid
	}
	if balance() != 7 {
		t.Fatal("duplicate debit", paid)
	}
	if _, err := w.svc.Strike(ctx, w.gameID, a, x, y, mapstate.Bridge); !errors.Is(err, ErrAlreadyTaken) {
		t.Fatal("bypassed pile", err)
	}
	for i := 1; i <= 10; i++ {
		r, err := w.svc.Strike(ctx, w.gameID, a, x, y, mapstate.BridgePost)
		if err != nil || r.Broken != (i == 10) {
			t.Fatal(i, r, err)
		}
		if i < 10 {
			if len(r.Cells) > 0 || r.Cell.Layers["durability"] == nil {
				t.Fatal(r)
			}
			continue
		}
		if len(r.Cells) != 4 || r.Cell.Revision == 0 {
			t.Fatal(r)
		}
		for _, c := range append(r.Cells, r.Cell) {
			if value, ok := c.Layers["floor"]; !ok || value != nil || c.Layers["rubble"] != nil {
				t.Fatal(c)
			}
		}
	}
	var count int
	if err := w.pool.QueryRow(ctx, `SELECT count(*) FROM map_cells WHERE game_id=$1 AND value IS NOT NULL AND layer IN ('floor','floor_durability','rubble','durability')`, w.gameID).Scan(&count); err != nil || count != 0 || balance() != 7 {
		t.Fatal("wreckage or loot", count, paid, err)
	}
	if _, err := place(b, 1, "0,0;1,0"); !errors.Is(err, ErrBlocked) {
		t.Fatal("lost support", err)
	}
}
