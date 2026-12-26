package gather

import (
	"context"
	"errors"
	"testing"

	"game/backend/internal/craft"
	"game/backend/internal/inventory"
)

func TestInventoryRevisionLifecycle(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	p, other := w.player(t), w.player(t)
	w.stand(t, p, 8, 8)
	bags := inventory.NewRepository(w.pool)
	check := func(id string, rev int64, n int) {
		t.Helper()
		got, err := bags.List(ctx, w.gameID, id)
		if err != nil || got.BagVersion != rev || len(got.Slots) != n {
			t.Fatalf("want v%d (%d slots), got %+v, %v", rev, n, got, err)
		}
	}
	check(p, 0, 0)
	// Existing bags have no version row until their first write.
	w.roofSetup(t, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,0,id,4 FROM items WHERE slug='wood'`, p)
	check(p, 0, 1)
	svc := craft.NewService(w.pool, bags, w.svc.games, w.svc)
	chest, err := svc.Craft(ctx, w.gameID, p, "chest", nil)
	if err != nil || chest.BagVersion != 1 {
		t.Fatal(chest, err)
	}
	placed, err := w.svc.Place(ctx, w.gameID, p, 9, 8, 0, "chest")
	if err != nil || placed.Inventory.BagVersion != 2 {
		t.Fatal(placed, err)
	}
	check(p, 2, 0)
	w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES ($1,8,8,'rubble','100')`)
	loot, err := w.svc.LootRubble(ctx, w.gameID, p, 8, 8)
	if err != nil || loot.Inventory.BagVersion != 3 || len(loot.Inventory.Slots) != 2 {
		t.Fatal(loot, err)
	}
	check(p, 3, 2)
	if _, err := w.svc.LootRubble(ctx, w.gameID, p, 8, 8); !errors.Is(err, ErrAlreadyTaken) {
		t.Fatal(err)
	}
	check(p, 3, 2)
	slot := loot.Inventory.Slots[0]
	move := inventory.Transfer{Slot: slot.Index, Quantity: slot.Quantity, Expected: slot.Quantity, ItemID: slot.Item.ID, To: &inventory.Chest{X: 9, Y: 8}}
	result, err := w.svc.Transfer(ctx, w.gameID, p, move)
	if err != nil || result.BagVersion != 4 {
		t.Fatal(result, err)
	}
	check(p, 4, 1)
	if _, err := w.svc.Transfer(ctx, w.gameID, p, move); !errors.Is(err, inventory.ErrSlotChanged) {
		t.Fatal(err)
	}
	check(p, 4, 1)
	check(other, 0, 0)
}

func TestInventoryRevisionRollbackAndSnapshot(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	p := w.player(t)
	repo := inventory.NewRepository(w.pool)
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = repo.Grant(ctx, tx, w.gameID, p, "wood", 1); err != nil {
		t.Fatal(err)
	}
	pending, err := repo.Changed(ctx, tx, w.gameID, p)
	if err != nil || pending.BagVersion != 1 || len(pending.Slots) != 1 {
		t.Fatal(pending, err)
	}
	for _, phase := range []string{"in flight", "rolled back"} {
		if phase == "rolled back" {
			if err = tx.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
		}
		bag, err := repo.List(ctx, w.gameID, p)
		if err != nil || bag.BagVersion != 0 || len(bag.Slots) != 0 {
			t.Fatal(phase, bag, err)
		}
	}
}
