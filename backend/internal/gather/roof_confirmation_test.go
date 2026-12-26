package gather

import (
	"context"
	"errors"
	"testing"
	"time"

	"game/backend/internal/mapstate"

	"github.com/jackc/pgx/v5/pgconn"
)

// Removing a partition after confirmation must not increase the bill.
// The same applies if the room changes shape without changing its area.
func TestRoofConfirmationIsCheckedInsideTransaction(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	a, b := w.player(t), w.player(t)
	w.stand(t, a, 8, 8)
	w.stand(t, b, 8, 8)
	w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value)
 SELECT $1,x,y,'feature',CASE WHEN x=8 AND y=7 THEN 'wood-door' ELSE 'wood-wall' END
 FROM generate_series(7,11) x CROSS JOIN generate_series(7,9) y
 WHERE x IN (7,9,11) OR y IN (7,9)`)
	w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES ($1,9,8,'durability','1')`)
	w.roofSetup(t, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,0,id,10 FROM items WHERE slug='roof-tile'`, a)
	hit, err := w.svc.Strike(ctx, w.gameID, b, 9, 8, "wood-wall")
	if err != nil || !hit.Broken {
		t.Fatal(hit, err)
	}
	place := func(confirmation string) (Result, error) {
		return w.svc.PlaceConfirmed(ctx, w.gameID, a, 8, 8, 0, "roof-tile", confirmation)
	}
	stale := []string{"", "0,0", "0,0;1,0;1,1", "0,0;1,0;1,0"}
	for _, plan := range stale {
		if _, err := place(plan); !errors.Is(err, ErrRoofChanged) {
			t.Fatalf("%q: %v", plan, err)
		}
		if seen, _ := w.layerValue(t, 8, 8, "roof"); seen {
			t.Fatal("stale placement persisted")
		}
	}
	const correct = "0,0;1,0;2,0"
	installed, err := place(correct)
	if err != nil || len(installed.Inventory.Slots) != 1 || installed.Inventory.Slots[0].Quantity != 7 {
		t.Fatal(installed, err)
	}
	for _, plan := range stale {
		if _, err := w.svc.RemoveRoof(ctx, w.gameID, a, 8, 8, plan); !errors.Is(err, ErrRoofChanged) {
			t.Fatalf("%q: %v", plan, err)
		}
		w.assertLayer(t, 8, 8, "roof", strPtr(mapstate.RoofTile))
	}
	removed, err := w.svc.RemoveRoof(ctx, w.gameID, a, 8, 8, correct)
	if err != nil || len(removed.Inventory.Slots) != 1 || removed.Inventory.Slots[0].Quantity != 10 {
		t.Fatal(removed, err)
	}
}

func TestRoofLocksAreRegional(t *testing.T) {
	w := newWorld(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	held, err := w.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Rollback(context.Background())
	if err := mapstate.LockBuilding(ctx, held, w.gameID, -1, -1); err != nil {
		t.Fatal(err)
	}
	// A second transaction in the same game can build and collect elsewhere.
	far, err := w.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer far.Rollback(context.Background())
	if err := mapstate.LockBuilding(ctx, far, w.gameID, 256, 256); err != nil {
		t.Fatal(err)
	}
	if _, err := mapstate.LockRubble(ctx, far, w.gameID, 128, 128); err != nil {
		t.Fatal(err)
	}
	if clear, err := mapstate.Exposed(ctx, far, w.gameID, -128, -128); err != nil || !clear {
		t.Fatal(clear, err)
	}
	// A nearby collapse must still serialize, including absent rows at
	// both far edges of the scan and the negative chunk seam.
	for _, x := range []int{-47, -1, 0, 45} {
		tx, err := w.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '100ms'`); err != nil {
			t.Fatal(err)
		}
		_, err = mapstate.Exposed(ctx, tx, w.gameID, x, -1)
		_ = tx.Rollback(context.Background())
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "55P03" {
			t.Fatalf("x=%d should conflict, got %v", x, err)
		}
	}
}

func TestRoofOrdinaryStrikeKeepsSharedChunkAccess(t *testing.T) {
	w := newWorld(t)
	p := w.player(t)
	w.stand(t, p, 8, 8)
	w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES
 ($1,9,8,'feature','wood-wall'),($1,9,8,'durability','2'),($1,8,8,'roof','roof-tile')`)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if clear, err := mapstate.Exposed(ctx, tx, w.gameID, 8, 8); err != nil || !clear {
		t.Fatal(clear, err)
	}
	first, err := w.svc.Strike(ctx, w.gameID, p, 9, 8, "wood-wall")
	if err != nil || first.Broken {
		t.Fatal(first, err)
	}
	w.assertLayer(t, 9, 8, "durability", strPtr("1"))
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	last, err := w.svc.Strike(ctx, w.gameID, p, 9, 8, "wood-wall")
	if err != nil || !last.Broken || len(last.Cells) != 1 {
		t.Fatal(last, err)
	}
	w.assertLayer(t, 8, 8, "rubble", strPtr("1"))
}

func TestRoofChecksPathBeforeRoomDetails(t *testing.T) {
	w := newWorld(t)
	p := w.player(t)
	w.stand(t, p, 8, 8)
	w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES ($1,9,8,'feature','wood-door-v')`)
	place := func() error {
		_, err := w.svc.PlaceConfirmed(context.Background(), w.gameID, p, 10, 8, 0, "roof-tile", "0,0")
		return err
	}
	if err := place(); !errors.Is(err, ErrBlocked) {
		t.Fatal(err)
	}
	if _, err := w.svc.Door(context.Background(), w.gameID, p, 9, 8, "wood-door-v"); err != nil {
		t.Fatal(err)
	}
	if err := place(); !errors.Is(err, ErrRoofOpen) {
		t.Fatal(err)
	}
}
