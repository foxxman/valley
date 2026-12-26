package gather

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"game/backend/internal/mapstate"
	"game/backend/internal/worldgen"
)

func TestPlacementRadius(t *testing.T) {
	for dx := -3; dx <= 3; dx++ {
		for dy := -3; dy <= 3; dy++ {
			want := abs(dx) <= 2 && abs(dy) <= 2 && (dx != 0 || dy != 0)
			if placementReach(-0.1, 32, -1+dx, 1+dy) != want {
				t.Fatalf("%d,%d", dx, dy)
			}
		}
	}
}

func TestPlaceChest(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	a, b := w.player(t), w.player(t)
	for _, id := range []string{a, b} {
		w.stand(t, id, 8, 8)
		_, err := w.pool.Exec(ctx, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,CASE WHEN slug='chest' THEN 3 ELSE 0 END,id,1 FROM items WHERE slug IN ('chest','wood')`, w.gameID, id)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		x, y, slot int
		kind       string
		want       error
	}{
		{8, 8, 3, "chest", ErrNotInReach}, {11, 8, 3, "chest", ErrNotInReach}, {10, 8, 3, "chest", ErrBlocked},
		{9, 8, 0, "chest", ErrMissingItem}, {9, 8, 0, "wood", ErrInvalidKind}, {9, 8, 5, "chest", ErrMissingItem},
	} {
		if _, err := w.svc.Place(ctx, w.gameID, a, c.x, c.y, c.slot, c.kind); !errors.Is(err, c.want) {
			t.Fatalf("%+v got %v", c, err)
		}
	}
	if w.cellCount(t) != 0 {
		t.Fatal("failed placement persisted")
	}
	results := make(chan error, 2)
	for _, id := range []string{a, b} {
		go func() {
			_, err := w.svc.Place(ctx, w.gameID, id, 9, 8, 3, "chest")
			results <- err
		}()
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrBlocked) || w.slotCount(t, a)+w.slotCount(t, b) != 3 {
		t.Fatalf("race %v %v", first, second)
	}
	snapshot, err := w.svc.Snapshot(ctx, w.gameID, mapstate.Window{})
	cells := snapshot.Cells
	if err != nil || len(cells) != 1 || *cells[0].Layers["feature"] != "chest" {
		t.Fatalf("%v %v", cells, err)
	}
}

func TestPlaceOneSlotTwice(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	player := w.player(t)
	w.stand(t, player, 8, 8)
	w.stand(t, w.player(t), 9, 9)
	_, err := w.pool.Exec(ctx, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,0,id,1 FROM items WHERE slug='chest'`, w.gameID, player)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Place(ctx, w.gameID, player, 9, 9, 0, "chest"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("occupied: %v", err)
	}
	done := make(chan error, 2)
	for _, x := range []int{7, 9} {
		go func() {
			_, err := w.svc.Place(ctx, w.gameID, player, x, 8, 0, "chest")
			done <- err
		}()
	}
	a, b := <-done, <-done
	if a != nil {
		a, b = b, a
	}
	if a != nil || !errors.Is(b, ErrMissingItem) || w.cellCount(t) != 1 || w.slotCount(t, player) != 0 {
		t.Fatalf("double debit: %v %v", a, b)
	}
}

func TestPlacementRespectsJournalLayers(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	for _, tc := range []struct {
		layer   string
		value   any
		allowed bool
	}{
		{"terrain", "water", false}, {"terrain", "stone", false}, {"terrain", "stone-shards", true},
		{"tree", "present", false}, {"tree", nil, true}, {"flora", "flower-2", false},
		{"flora", nil, true}, {"feature", "chest", false}, {"feature", "workbench", false},
	} {
		t.Run(tc.layer+"-"+fmt.Sprint(tc.value), func(t *testing.T) {
			tx, err := w.pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			_, err = tx.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES ($1,-1,0,$2,$3)`, w.gameID, tc.layer, tc.value)
			if err != nil {
				t.Fatal(err)
			}
			base := worldgen.Cell{Terrain: "grass"}
			if tc.layer == "tree" {
				base.Tree = true
			}
			if tc.layer == "flora" {
				base.Flora = "flower-0"
			}
			placed, err := mapstate.PlaceFeature(ctx, tx, w.gameID, -1, 0, "workbench", base)
			if err != nil || placed != tc.allowed {
				t.Fatalf("placed=%v err=%v", placed, err)
			}
		})
	}
}
