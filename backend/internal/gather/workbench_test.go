package gather

import (
	"context"
	"errors"
	"testing"

	"game/backend/internal/craft"
	"game/backend/internal/inventory"
)

func TestWorkbenchLifecycle(t *testing.T) {
	w := newWorld(t)
	player := w.player(t)
	w.stand(t, player, 8, 8)
	ctx := context.Background()
	service := craft.NewService(w.pool, inventory.NewRepository(w.pool), w.svc.games, w.svc)
	list, err := service.List(ctx, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"chest", "workbench"} {
		found := false
		for _, r := range list {
			if r.Slug == slug && r.RequiredStation == "" && r.Result.Item.Slug == slug && r.Result.Quantity == 1 && r.Result.Item.MaxStack == 1 && len(r.Ingredients) == 1 && r.Ingredients[0].Item.Slug == "wood" && r.Ingredients[0].Quantity == 4 {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing basic recipe %s", slug)
		}
	}
	_, err = w.pool.Exec(ctx, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity) SELECT $1,$2,0,id,8 FROM items WHERE slug='wood'`, w.gameID, player)
	if err != nil {
		t.Fatal(err)
	}
	bag, err := service.Craft(ctx, w.gameID, player, "workbench", nil)
	if err != nil || len(bag.Slots) != 2 || bag.Slots[0].Quantity != 4 || bag.Slots[1].Item.Slug != "workbench" {
		t.Fatalf("%+v %v", bag, err)
	}
	result, err := w.svc.Place(ctx, w.gameID, player, 9, 8, 1, "workbench")
	if err != nil || len(result.Inventory.Slots) != 1 || *result.Cell.Layers["feature"] != "workbench" {
		t.Fatalf("%+v %v", result, err)
	}
	if _, err = w.svc.OpenChest(ctx, w.gameID, player, inventory.Chest{X: 9, Y: 8}); !errors.Is(err, inventory.ErrChestMissing) {
		t.Fatal(err)
	}
	for _, c := range []craft.Station{{X: 7, Y: 8}, {X: 9, Y: 9}, {X: 10, Y: 8}} {
		if _, err = service.Craft(ctx, w.gameID, player, "chest", &c); !errors.Is(err, craft.ErrStation) {
			t.Fatalf("%+v %v", c, err)
		}
	}
	bag, err = service.Craft(ctx, w.gameID, player, "chest", &craft.Station{X: 9, Y: 8})
	if err != nil || len(bag.Slots) != 1 || bag.Slots[0].Item.Slug != "chest" {
		t.Fatalf("%+v %v", bag, err)
	}
}
