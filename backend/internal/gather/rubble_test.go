package gather

import (
	"context"
	"errors"
	"testing"

	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"
)

func TestLootRubblePartialAndEmpty(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	p, other := w.player(t), w.player(t)
	w.stand(t, p, 8, 8)
	w.stand(t, other, 9, 8)
	_, err := w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value)
		VALUES ($1,9,8,'rubble','5'),($1,9,8,'floor','wood-floor'),($1,9,8,'feature','workbench')`, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	w.fillBag(t, p)
	if _, err = w.svc.LootRubble(ctx, w.gameID, p, 9, 9); !errors.Is(err, ErrNotInReach) {
		t.Fatalf("diagonal: %v", err)
	}
	if _, err = w.svc.LootRubble(ctx, w.gameID, p, 9, 8); !errors.Is(err, ErrBagFull) {
		t.Fatalf("full: %v", err)
	}
	five := "5"
	w.assertLayer(t, 9, 8, mapstate.LayerRubble, &five)
	_, err = w.pool.Exec(ctx, `UPDATE inventory_slots SET item_id=(SELECT id FROM items WHERE slug='roof-tile'), quantity=97
		WHERE game_id=$1 AND player_id=$2 AND slot_index=0`, w.gameID, p)
	if err != nil {
		t.Fatal(err)
	}
	result, err := w.svc.LootRubble(ctx, w.gameID, p, 9, 8)
	if err != nil {
		t.Fatal(err)
	}
	stack := result.Inventory.Slots[0]
	left := result.Cell.Layers[mapstate.LayerRubble]
	if stack.Item.Slug != "roof-tile" || stack.Quantity != 99 || left == nil || *left != "3" {
		t.Fatalf("partial %+v", result)
	}
	w.assertLayer(t, 9, 8, mapstate.LayerRubble, left)
	result, err = w.svc.LootRubble(ctx, w.gameID, other, 9, 8)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := result.Cell.Layers[mapstate.LayerRubble]; !ok || v != nil || result.Inventory.Slots[0].Quantity != 3 {
		t.Fatalf("clear %+v", result)
	}
	w.assertLayer(t, 9, 8, mapstate.LayerRubble, nil)
	floor, bench := "wood-floor", "workbench"
	w.assertLayer(t, 9, 8, mapstate.LayerFloor, &floor)
	w.assertLayer(t, 9, 8, mapstate.LayerFeature, &bench)
	if _, err = w.svc.LootRubble(ctx, w.gameID, other, 9, 8); !errors.Is(err, ErrAlreadyTaken) {
		t.Fatalf("empty: %v", err)
	}
}

func TestLootRubbleConcurrent(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	_, err := w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES ($1,9,8,'rubble','1')`, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	a, b := w.player(t), w.player(t)
	w.stand(t, a, 8, 8)
	w.stand(t, b, 9, 7)
	results := make(chan error, 2)
	for _, id := range []string{a, b} {
		go func() {
			_, err := w.svc.LootRubble(ctx, w.gameID, id, 9, 8)
			results <- err
		}()
	}
	first, second := <-results, <-results
	if second == nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrAlreadyTaken) || w.slotCount(t, a)+w.slotCount(t, b) != 1 {
		t.Fatalf("race %v %v", first, second)
	}
}

func TestCollapseBuriesStorageAndWorkbench(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	p := w.player(t)
	w.stand(t, p, 8, 8)
	_, err := w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES
 ($1,8,7,'feature','wood-wall'),($1,8,7,'durability','1'),
 ($1,7,8,'roof','roof-tile'),($1,8,8,'roof','roof-tile'),($1,9,8,'roof','roof-tile'),
 ($1,7,8,'feature','chest'),($1,9,8,'feature','workbench'),($1,8,8,'rubble','1')`, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.svc.Strike(ctx, w.gameID, p, 8, 7, "wood-wall")
	if err != nil {
		t.Fatal(err)
	}
	two := "2"
	w.assertLayer(t, 8, 8, "rubble", &two)
	c := inventory.Chest{X: 7, Y: 8}
	if _, err := w.svc.OpenChest(ctx, w.gameID, p, c); !errors.Is(err, inventory.ErrChestMissing) {
		t.Fatal(err)
	}
	if _, err := w.svc.Transfer(ctx, w.gameID, p, inventory.Transfer{From: &c, Quantity: 1, Expected: 1, ItemID: "wood"}); !errors.Is(err, inventory.ErrChestMissing) {
		t.Fatal(err)
	}
	if _, err := w.svc.Strike(ctx, w.gameID, p, 9, 8, "workbench"); !errors.Is(err, ErrBlocked) {
		t.Fatal(err)
	}
	checkBench := func(want bool) {
		tx, err := w.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		ok, err := w.svc.StationNearby(ctx, tx, w.gameID, p, 9, 8, "workbench")
		if err != nil || ok != want {
			t.Fatal(ok, err)
		}
	}
	checkBench(false)
	if _, err := w.svc.LootRubble(ctx, w.gameID, p, 7, 8); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.OpenChest(ctx, w.gameID, p, c); err != nil {
		t.Fatal(err)
	}
	checkBench(false)
	if _, err := w.svc.LootRubble(ctx, w.gameID, p, 9, 8); err != nil {
		t.Fatal(err)
	}
	checkBench(true)
}
