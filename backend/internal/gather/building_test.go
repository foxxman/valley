package gather

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"game/backend/internal/craft"
	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"
)

func TestWoodBuilding(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	p := w.player(t)
	w.stand(t, p, 8, 8)
	bench := &craft.Station{X: 9, Y: 8}
	svc := craft.NewService(w.pool, inventory.NewRepository(w.pool), w.svc.games, w.svc)
	_, err := w.pool.Exec(ctx, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,0,id,20 FROM items WHERE slug='wood'`, w.gameID, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"wood-wall", "wood-floor", "wood-door"} {
		for _, station := range []*craft.Station{nil, bench} {
			if _, err := svc.Craft(ctx, w.gameID, p, slug, station); !errors.Is(err, craft.ErrStation) {
				t.Fatalf("craft %s: %v", slug, err)
			}
		}
	}
	if _, err := svc.Craft(ctx, w.gameID, p, "wood-roof", nil); !errors.Is(err, craft.ErrUnknownRecipe) {
		t.Fatal(err)
	}
	makeItem := func(slug string, station *craft.Station) inventory.Inventory {
		t.Helper()
		bag, err := svc.Craft(ctx, w.gameID, p, slug, station)
		if err != nil {
			t.Fatalf("craft %s: %v", slug, err)
		}
		return bag
	}
	place := func(x, y, slot int, kind string, want error) {
		t.Helper()
		_, err := w.svc.Place(ctx, w.gameID, p, x, y, slot, kind)
		if !errors.Is(err, want) {
			t.Fatalf("place %s at %d,%d: %v, want %v", kind, x, y, err, want)
		}
	}
	makeItem("workbench", nil)
	place(9, 8, 1, "workbench", nil)
	for _, slug := range []string{"wood-wall", "wood-wall", "wood-floor", "wood-door", "wood-door"} {
		makeItem(slug, bench)
	}
	bag := makeItem("wood-floor", bench)
	if len(bag.Slots) != 5 {
		t.Fatal(bag)
	}
	for i, n := range []int{4, 2, 4, 1, 1} {
		if bag.Slots[i].Quantity != n || bag.Slots[i].Item.MaxStack != []int{99, 50, 50, 1, 1}[i] {
			t.Fatal(bag)
		}
	}
	place(8, 8, 2, "wood-floor-v", nil)
	place(8, 8, 2, "wood-floor", ErrBlocked)
	place(9, 8, 2, "wood-floor", nil)
	place(8, 9, 2, "wood-floor", nil)
	place(8, 9, 3, "wood-door", ErrBlocked)
	place(7, 9, 1, "wood-wall-v", nil)
	place(9, 9, 1, "wood-wall", nil)
	place(8, 9, 3, "wood-door-v", ErrBlocked)
	place(8, 9, 3, "wood-door", nil)
	place(8, 9, 4, "wood-door", ErrBlocked)
	place(8, 9, 4, "wood-door-open", ErrInvalidKind)
	door := func(before, after string, want error) {
		t.Helper()
		cell, err := w.svc.Door(ctx, w.gameID, p, 8, 9, before)
		if !errors.Is(err, want) || err == nil && *cell.Layers["feature"] != after {
			t.Fatalf("door: %+v %v", cell, err)
		}
	}
	door("wood-door", "wood-door-open", nil)
	door("wood-door", "", ErrBlocked)
	door("wood-door-open", "wood-door", nil)
	door("wood-door", "wood-door-open", nil)
	w.stand(t, w.player(t), 8, 9)
	door("wood-door-open", "", ErrBlocked)
	snapshot, err := w.svc.Snapshot(ctx, w.gameID, mapstate.Window{})
	cells := snapshot.Cells
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cells {
		if c.X == 8 && c.Y == 9 && *c.Layers["floor"] == "wood-floor" && *c.Layers["feature"] == "wood-door-open" {
			return
		}
	}
	t.Fatal("missing persisted door and floor")
}

func TestRecoverWall(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	player, other, full := w.player(t), w.player(t), w.player(t)
	for _, id := range []string{player, other, full} {
		w.stand(t, id, 8, 8)
	}
	w.fillBag(t, full)
	_, err := w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES
 ($1,9,8,'feature','wood-wall-v'),($1,9,8,'floor','wood-floor'),($1,9,8,'durability',NULL)`, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	damage := func(kind string) {
		t.Helper()
		for left := 9; left > 0; left-- {
			hit, err := w.svc.Strike(ctx, w.gameID, player, 9, 8, kind)
			if err != nil || hit.Broken || len(hit.Inventory.Slots) != 0 || len(hit.Cell.Layers) != 1 {
				t.Fatalf("remaining %d: %+v, %v", left, hit, err)
			}
			want := strconv.Itoa(left)
			w.assertLayer(t, 9, 8, "durability", &want)
		}
	}
	damage("wood-wall-v")
	if _, err := w.svc.Strike(ctx, w.gameID, full, 9, 8, "wood-wall-v"); !errors.Is(err, ErrBagFull) {
		t.Fatal(err)
	}
	if _, err := w.svc.Strike(ctx, w.gameID, player, 9, 8, "wood-wall"); !errors.Is(err, ErrAlreadyTaken) {
		t.Fatal(err)
	}
	result, err := w.svc.Strike(ctx, w.gameID, player, 9, 8, "wood-wall-v")
	if err != nil || !result.Broken || len(result.Inventory.Slots) != 1 || len(result.Cell.Layers) != 2 {
		t.Fatalf("%+v %v", result, err)
	}
	slot := result.Inventory.Slots[0]
	if slot.Item.Slug != "wood-wall" || slot.Quantity != 1 {
		t.Fatal(slot)
	}
	w.assertLayer(t, 9, 8, "feature", nil)
	floor := "wood-floor"
	w.assertLayer(t, 9, 8, "floor", &floor)
	if _, err = w.svc.Place(ctx, w.gameID, player, 9, 8, slot.Index, "wood-wall"); err != nil {
		t.Fatal(err)
	}
	w.assertLayer(t, 9, 8, "durability", nil)
	damage("wood-wall")
	outcomes := make(chan error, 2)
	for _, id := range []string{player, other} {
		go func() { _, err := w.svc.Strike(ctx, w.gameID, id, 9, 8, "wood-wall"); outcomes <- err }()
	}
	a, b := <-outcomes, <-outcomes
	if b == nil {
		a, b = b, a
	}
	if a != nil || !errors.Is(b, ErrAlreadyTaken) || w.slotCount(t, player)+w.slotCount(t, other) != 1 {
		t.Fatalf("duplicate pickup: %v %v", a, b)
	}
}

func TestDismantleLayers(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	p := w.player(t)
	w.stand(t, p, 8, 8)
	_, err := w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES
 ($1,9,8,'floor','wood-floor-v'), ($1,9,8,'tree',NULL), ($1,9,8,'durability',NULL)`, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	strike := func(kind, slug string, remaining int) {
		t.Helper()
		result, err := w.svc.Strike(ctx, w.gameID, p, 9, 8, kind)
		if err != nil || result.Broken != (remaining == 0) {
			t.Fatalf("%s %d: %+v %v", kind, remaining, result, err)
		}
		damage := "durability"
		if slug == "wood-floor" {
			damage = "floor_durability"
		}
		if remaining > 0 {
			want := strconv.Itoa(remaining)
			w.assertLayer(t, 9, 8, damage, &want)
			if got := result.Cell.Layers[damage]; got == nil || *got != want {
				t.Fatal(result.Cell)
			}
			return
		}
		w.assertLayer(t, 9, 8, damage, nil)
		for _, s := range result.Inventory.Slots {
			if s.Item.Slug == slug && s.Quantity == 1 {
				return
			}
		}
		t.Fatalf("missing %s in %+v", slug, result.Inventory)
	}
	strike("wood-floor-v", "wood-floor", 9)
	for _, kind := range []string{"workbench", "wood-door-v", "chest"} {
		_, err = w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES ($1,9,8,'feature',$2)
 ON CONFLICT(game_id,x,y,layer) DO UPDATE SET value=excluded.value`, w.gameID, kind)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.svc.Strike(ctx, w.gameID, p, 9, 8, "wood-floor-v"); !errors.Is(err, ErrAlreadyTaken) {
			t.Fatal("covered floor", err)
		}
		slug := kind
		if kind == "wood-door-v" {
			slug = "wood-door"
		}
		strike(kind, slug, 9)
		if kind == "wood-door-v" {
			if _, err = w.svc.Door(ctx, w.gameID, p, 9, 8, kind); err != nil {
				t.Fatal(err)
			}
			kind += "-open"
		}
		for i := 8; i >= 0; i-- {
			strike(kind, slug, i)
		}
		w.assertLayer(t, 9, 8, "feature", nil)
		nine := "9"
		w.assertLayer(t, 9, 8, "floor_durability", &nine)
	}
	for i := 8; i >= 0; i-- {
		strike("wood-floor-v", "wood-floor", i)
	}
	w.assertLayer(t, 9, 8, "floor", nil)
}

func TestNonEmptyChestBlocksStrike(t *testing.T) {
	w := newWorld(t)
	p := w.player(t)
	w.stand(t, p, 8, 8)
	ctx := context.Background()
	_, err := w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES ($1,9,8,'feature','chest'),($1,9,8,'durability','1')`, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = w.pool.Exec(ctx, `INSERT INTO chest_slots(game_id,x,y,slot_index,item_id,quantity) SELECT $1,9,8,0,id,3 FROM items WHERE slug='wood'`, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.svc.Strike(ctx, w.gameID, p, 9, 8, "chest"); !errors.Is(err, mapstate.ErrChestNotEmpty) {
		t.Fatal(err)
	}
	one := "1"
	w.assertLayer(t, 9, 8, "durability", &one)
	contents, err := w.svc.OpenChest(ctx, w.gameID, p, inventory.Chest{X: 9, Y: 8})
	if err != nil || len(contents.Slots) != 1 || contents.Slots[0].Quantity != 3 {
		t.Fatal(contents, err)
	}
}
