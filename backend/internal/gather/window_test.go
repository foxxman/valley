package gather

import (
	"context"
	"testing"

	"game/backend/internal/mapstate"
)

func TestJournalWindow(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	// Centre (-1,1) includes [-96,80) x [-64,112).
	_, err := w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer)
 SELECT $1, x,y,'flora' FROM (VALUES (-96,-64), (79,111), (-97,0), (80,0), (0,-65), (0,112)) AS points(x,y)`, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := w.svc.Snapshot(ctx, w.gameID, mapstate.Window{CX: -1, CY: 1})
	cells := snapshot.Cells
	if err != nil || len(cells) != 2 || cells[0].X != -96 || cells[1].Y != 111 {
		t.Fatalf("%+v %v", cells, err)
	}
}

func TestMapRevisionCoversWholeTransaction(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	p := w.player(t)
	w.stand(t, p, 8, 8)
	w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES
 ($1,8,7,'feature','wood-wall'),($1,8,7,'durability','2'),
 ($1,8,8,'roof','roof-tile'),($1,9,8,'roof','roof-tile')`)
	check := func(want int64) {
		t.Helper()
		for _, cx := range []int{0, 100} {
			s, err := w.svc.Snapshot(ctx, w.gameID, mapstate.Window{CX: cx})
			if err != nil || s.Revision != want || cx == 100 && len(s.Cells) != 0 {
				t.Fatalf("window %d: want revision %d, got %+v %v", cx, want, s, err)
			}
		}
	}
	check(0)
	hit, err := w.svc.Strike(ctx, w.gameID, p, 8, 7, "wood-wall")
	if err != nil || hit.Cell.Revision != 1 || hit.Broken {
		t.Fatal(hit, err)
	}
	check(1)
	full := w.player(t)
	w.stand(t, full, 8, 8)
	w.fillBag(t, full)
	if _, err := w.svc.Strike(ctx, w.gameID, full, 8, 7, "wood-wall"); err != ErrBagFull {
		t.Fatal(err)
	}
	check(1)
	hit, err = w.svc.Strike(ctx, w.gameID, p, 8, 7, "wood-wall")
	if err != nil || hit.Cell.Revision != 2 || len(hit.Cells) != 2 || !hit.Broken || hit.Inventory.BagVersion != 1 {
		t.Fatal(hit, err)
	}
	check(2)
	loot, err := w.svc.LootRubble(ctx, w.gameID, p, 9, 8)
	if err != nil || loot.Cell.Revision != 3 || loot.Inventory.BagVersion != 2 {
		t.Fatal(loot, err)
	}
	check(3)
}

func TestMapRevisionConcurrentRegions(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	ready := make(chan struct{})
	results := make(chan Result, 2)
	errs := make(chan error, 2)
	for _, x := range []int{-512, 512} {
		p := w.player(t)
		w.stand(t, p, x, 8)
		w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES ($1,$2,8,'rubble','1')`, x)
		go func() {
			<-ready
			result, err := w.svc.LootRubble(ctx, w.gameID, p, x, 8)
			results <- result
			errs <- err
		}()
	}
	close(ready)
	a, b := <-results, <-results
	ea, eb := <-errs, <-errs
	if ea != nil || eb != nil || min(a.Cell.Revision, b.Cell.Revision) != 1 || max(a.Cell.Revision, b.Cell.Revision) != 2 {
		t.Fatal(a, b, ea, eb)
	}
}
