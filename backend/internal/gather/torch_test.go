package gather

import (
	"context"
	"errors"
	"game/backend/internal/inventory"
	"testing"
)

func TestMountedTorch(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	p := w.player(t)
	w.stand(t, p, 9, 9)
	_, err := w.pool.Exec(ctx, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,0,id,3 FROM items WHERE slug='torch'`, w.gameID, p)
	if err != nil {
		t.Fatal(err)
	}
	repo := inventory.NewRepository(w.pool)
	bag, err := repo.List(ctx, w.gameID, p)
	if err != nil {
		t.Fatal(err)
	}
	bag, err = repo.Equip(ctx, w.gameID, p, 0, bag.BagVersion)
	if err != nil || bag.MainHand != "torch" || len(bag.Slots) != 1 || bag.Slots[0].Quantity != 2 {
		t.Fatal(bag, err)
	}
	_, err = w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES
 ($1,9,8,'feature','wood-wall'),($1,9,8,'durability','7')`, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	back := w.player(t)
	w.stand(t, back, 9, 7)
	if _, err = w.svc.Place(ctx, w.gameID, back, 9, 8, 0, "torch"); !errors.Is(err, ErrBlocked) {
		t.Fatal("hidden face", err)
	}
	place := func() error { _, e := w.svc.Place(ctx, w.gameID, p, 9, 8, 0, "torch"); return e }
	if err = place(); err != nil {
		t.Fatal(err)
	}
	if err = place(); !errors.Is(err, ErrBlocked) {
		t.Fatal("duplicate", err)
	}
	if _, err = w.svc.Strike(ctx, w.gameID, back, 9, 8, "torch"); !errors.Is(err, ErrAlreadyTaken) {
		t.Fatal(err)
	}
	if _, err = w.svc.Strike(ctx, w.gameID, p, 9, 8, "wood-wall"); !errors.Is(err, ErrAlreadyTaken) {
		t.Fatal(err)
	}
	got, err := w.svc.Strike(ctx, w.gameID, p, 9, 8, "torch")
	if err != nil || !got.Broken || len(got.Cell.Layers) != 1 || got.Inventory.Slots[0].Quantity != 2 {
		t.Fatal(got, err)
	}
	if _, err = w.svc.Strike(ctx, w.gameID, p, 9, 8, "torch"); !errors.Is(err, ErrAlreadyTaken) {
		t.Fatal(err)
	}
	wall, err := w.svc.Strike(ctx, w.gameID, p, 9, 8, "wood-wall")
	if err != nil || *wall.Cell.Layers["durability"] != "6" {
		t.Fatal(wall, err)
	}
}
