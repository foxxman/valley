package gather

import (
	"context"
	"errors"
	"testing"

	"game/backend/internal/inventory"
)

func TestSharedChestTransfers(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	a, b, full := w.player(t), w.player(t), w.player(t)
	for _, id := range []string{a, b, full} {
		w.stand(t, id, 8, 8)
	}
	w.fillBag(t, full)
	east, west := &inventory.Chest{X: 9, Y: 8}, &inventory.Chest{X: 7, Y: 8}
	_, err := w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES ($1,9,8,'feature','chest'), ($1,7,8,'feature','chest')`, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	var wood string
	err = w.pool.QueryRow(ctx, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity) SELECT $1,$2,0,id,5 FROM items WHERE slug='wood' RETURNING item_id::text`, w.gameID, a).Scan(&wood)
	if err != nil {
		t.Fatal(err)
	}
	check := func(c *inventory.Chest, n int) {
		t.Helper()
		v, err := w.svc.OpenChest(ctx, w.gameID, b, *c)
		if err != nil || v.Capacity != 20 || !(n == 0 && len(v.Slots) == 0 || len(v.Slots) == 1 && v.Slots[0].Item.ID == wood && v.Slots[0].Quantity == n) {
			t.Fatalf("chest %+v: %+v %v", c, v, err)
		}
	}
	check(east, 0)
	m := inventory.Transfer{To: east, ItemID: wood, Quantity: 3, Expected: 5}
	bag, err := w.svc.Transfer(ctx, w.gameID, a, m)
	if err != nil || len(bag.Slots) != 1 || bag.Slots[0].Quantity != 2 {
		t.Fatalf("%+v %v", bag, err)
	}
	check(east, 3)
	m.From, m.To, m.Expected = east, nil, 3
	if _, err := w.svc.Transfer(ctx, w.gameID, full, m); !errors.Is(err, inventory.ErrBagFull) {
		t.Fatal(err)
	}
	check(east, 3)
	for c, want := range map[inventory.Chest]error{{X: 9, Y: 9}: ErrNotInReach, {X: 8, Y: 9}: inventory.ErrChestMissing, *east: ErrInvalidKind} {
		m.To = &c
		if _, err := w.svc.Transfer(ctx, w.gameID, b, m); !errors.Is(err, want) {
			t.Fatalf("%+v: %v", c, err)
		}
	}
	m.To = west
	if _, err := w.svc.Transfer(ctx, w.gameID, b, m); err != nil {
		t.Fatal(err)
	}
	check(east, 0)
	check(west, 3)
	m.From, m.To = west, nil
	results := make(chan error, 2)
	for _, id := range []string{a, b} {
		go func(player string) { _, err := w.svc.Transfer(ctx, w.gameID, player, m); results <- err }(id)
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, inventory.ErrSlotChanged) {
		t.Fatalf("%v %v", first, second)
	}
	check(west, 0)
	var total int
	if err := w.pool.QueryRow(ctx, "SELECT SUM(quantity) FROM inventory_slots WHERE game_id=$1 AND item_id=$2", w.gameID, wood).Scan(&total); err != nil || total != 5 {
		t.Fatalf("%d %v", total, err)
	}
}
