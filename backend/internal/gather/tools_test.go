package gather

import (
	"context"
	"errors"
	"game/backend/internal/damage"
	"game/backend/internal/equipment"
	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"
	"testing"
)

func TestToolMatch(t *testing.T) {
	for _, tc := range []struct {
		slug       string
		chop, mine int
	}{
		{"", 1, 1}, {"wood-axe", 2, 1}, {"stone-axe", 4, 1}, {"wood-pickaxe", 1, 2}, {"stone-pickaxe", 1, 4},
	} {
		for _, kind := range []string{"tree", "wood-door-v-open", "wood-wall", "wood-floor-v", "workbench", "wood-post", "chest", "stone"} {
			n, ok := breakable(kind)
			want := tc.chop
			if kind == "stone" {
				want = tc.mine
			}
			if !ok || damage.Strike(equipment.Find(tc.slug).Bonus, n.Effective...) != want {
				t.Errorf("%s vs %s want %d", tc.slug, kind, want)
			}
		}
	}
}

func TestEquipAndStrike(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	p := w.player(t)
	w.stand(t, p, 13, 7)
	repo := inventory.NewRepository(w.pool)
	_, err := w.pool.Exec(ctx, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,CASE slug WHEN 'stone-axe' THEN 0 WHEN 'wood-pickaxe' THEN 1 ELSE 2 END,id,1
 FROM items WHERE slug IN ('stone-axe','wood-pickaxe','wood')`, w.gameID, p)
	if err != nil {
		t.Fatal(err)
	}
	equip := func(index int, v int64, want string) {
		bag, err := repo.Equip(ctx, w.gameID, p, index, v)
		if err != nil || bag.MainHand != want || bag.BagVersion != v+1 {
			t.Fatal(bag, err)
		}
	}
	if _, err := repo.Equip(ctx, w.gameID, p, 2, 0); !errors.Is(err, inventory.ErrEquipment) {
		t.Fatal(err)
	}
	equip(0, 0, "stone-axe")
	if _, err := repo.Equip(ctx, w.gameID, p, 1, 0); !errors.Is(err, inventory.ErrEquipment) {
		t.Fatal(err)
	}
	strike := func(want string) {
		hit, err := w.svc.Strike(ctx, w.gameID, p, 13, 7, "tree")
		if err != nil || hit.Broken || *hit.Cell.Layers[mapstate.LayerDurability] != want {
			t.Fatal(hit, err)
		}
	}
	strike("6")
	equip(1, 1, "wood-pickaxe")
	strike("5")
	bag, err := repo.List(ctx, w.gameID, p)
	if err != nil || bag.MainHand != "wood-pickaxe" || len(bag.Slots) != 2 || bag.Slots[0].Item.Slug != "stone-axe" {
		t.Fatal(bag, err)
	}
	equip(-1, 2, "")
	bag, err = repo.List(ctx, w.gameID, p)
	if err != nil || bag.MainHand != "" || len(bag.Slots) != 3 {
		t.Fatal(bag, err)
	}
}

func TestStowFullBag(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	p := w.player(t)
	w.fillBag(t, p)
	_, err := w.pool.Exec(ctx, `INSERT INTO player_equipment SELECT $1,$2,'main_hand',id FROM items WHERE slug='wood-axe'`, w.gameID, p)
	if err != nil {
		t.Fatal(err)
	}
	repo := inventory.NewRepository(w.pool)
	if _, err = repo.Equip(ctx, w.gameID, p, -1, 0); !errors.Is(err, inventory.ErrBagFull) {
		t.Fatal(err)
	}
	bag, err := repo.List(ctx, w.gameID, p)
	if err != nil || bag.MainHand != "wood-axe" || bag.BagVersion != 0 || len(bag.Slots) != 20 {
		t.Fatal(bag, err)
	}
}
