package gather

import (
	"context"
	"errors"
	"testing"
	"time"

	"game/backend/internal/craft"
	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"
)

func (w *worldFix) roofSetup(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), query, append([]any{w.gameID}, args...)...); err != nil {
		t.Fatal(err)
	}
}

func TestRoofCraftInstallRemoveRebuild(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	p := w.player(t)
	w.stand(t, p, 8, 8)
	// A two-tile room. The second tile is a workbench over a worn floor.
	w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value)
 SELECT $1,x,y,'feature',CASE WHEN x=8 AND y=7 THEN 'wood-door' ELSE 'wood-wall' END
 FROM generate_series(7,10) x CROSS JOIN generate_series(7,9) y
 WHERE x IN (7,10) OR y IN (7,9)`)
	w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES
 ($1,9,8,'feature','workbench'),($1,9,8,'floor','wood-floor-v'),($1,9,8,'floor_durability','6')`)
	w.roofSetup(t, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,CASE WHEN slug='wood' THEN 0 ELSE 1 END,id,CASE WHEN slug='wood' THEN 2 ELSE 1 END FROM items WHERE slug IN ('stone','wood')`, p)
	svc := craft.NewService(w.pool, inventory.NewRepository(w.pool), w.svc.games, w.svc)
	bench := &craft.Station{X: 9, Y: 8}
	for _, slug := range []string{"wood-post", "roof-tile"} {
		if _, err := svc.Craft(ctx, w.gameID, p, slug, nil); !errors.Is(err, craft.ErrStation) {
			t.Fatalf("hands %s: %v", slug, err)
		}
		if _, err := svc.Craft(ctx, w.gameID, p, slug, bench); err != nil {
			t.Fatal(err)
		}
	}
	place := func(slot int) (Result, error) {
		return w.svc.PlaceConfirmed(ctx, w.gameID, p, 8, 8, slot, "roof-tile", "0,0;1,0")
	}
	for _, slot := range []int{0, 19} {
		if _, err := place(slot); !errors.Is(err, ErrRoofMaterials) {
			t.Fatal(slot, err)
		}
		if seen, _ := w.layerValue(t, 8, 8, "roof"); seen {
			t.Fatal("stale slot created roof")
		}
	}
	covered, err := place(1)
	if err != nil || len(covered.Cells) != 1 || len(covered.Inventory.Slots) != 1 {
		t.Fatal(covered, err)
	}
	post := covered.Inventory.Slots[0]
	if post.Item.Slug != "wood-post" || post.Quantity != 1 || post.Item.MaxStack != 50 {
		t.Fatal(post)
	}
	for _, door := range []string{"wood-door", "wood-door-open"} {
		if _, err := w.svc.Door(ctx, w.gameID, p, 8, 7, door); err != nil {
			t.Fatal(err)
		}
		w.assertLayer(t, 8, 8, "roof", strPtr("roof-tile"))
	}
	for cycle := 0; cycle < 3; cycle++ {
		clean, err := w.svc.RemoveRoof(ctx, w.gameID, p, 8, 8, "0,0;1,0")
		if err != nil || len(clean.Cells) != 1 || len(clean.Inventory.Slots) != 2 {
			t.Fatal(clean, err)
		}
		tiles := clean.Inventory.Slots[1]
		if tiles.Quantity != 2 || tiles.Item.Slug != "roof-tile" || tiles.Item.MaxStack != 99 {
			t.Fatal(tiles)
		}
		for _, c := range []mapstate.Cell{clean.Cell, clean.Cells[0]} {
			if v, ok := c.Layers["roof"]; !ok || v != nil || len(c.Layers) != 1 {
				t.Fatal(c)
			}
			w.assertLayer(t, c.X, c.Y, "roof", nil)
		}
		if _, err := w.svc.RemoveRoof(ctx, w.gameID, p, 8, 8, "0,0;1,0"); !errors.Is(err, ErrAlreadyTaken) {
			t.Fatal(err)
		}
		if _, err := place(tiles.Index); err != nil {
			t.Fatal(err)
		}
	}
	w.assertLayer(t, 9, 8, "floor_durability", strPtr("6"))
	w.assertLayer(t, 9, 8, "feature", strPtr("workbench"))
	w.assertLayer(t, 8, 7, "feature", strPtr("wood-door"))
}

func TestRoofRefundExactCapacity(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	p := w.player(t)
	w.stand(t, p, 8, 8)
	w.fillBag(t, p)
	w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES
 ($1,8,8,'roof','roof-tile'),($1,9,8,'roof','roof-tile'),($1,8,8,'rubble','4')`)
	set := func(n int) {
		w.roofSetup(t, `UPDATE inventory_slots SET quantity=$3,item_id=(SELECT id FROM items WHERE slug='roof-tile')
 WHERE game_id=$1 AND player_id=$2 AND slot_index=19`, p, n)
	}
	set(98)
	if _, err := w.svc.RemoveRoof(ctx, w.gameID, p, 8, 8, "0,0;1,0"); !errors.Is(err, ErrBagFull) {
		t.Fatal(err)
	}
	for _, x := range []int{8, 9} {
		w.assertLayer(t, x, 8, "roof", strPtr("roof-tile"))
	}
	var qty int
	if err := w.pool.QueryRow(ctx, `SELECT quantity FROM inventory_slots WHERE game_id=$1 AND player_id=$2 AND slot_index=19`, w.gameID, p).Scan(&qty); err != nil || qty != 98 {
		t.Fatal(qty, err)
	}
	set(97)
	result, err := w.svc.RemoveRoof(ctx, w.gameID, p, 8, 8, "0,0;1,0")
	if err != nil || len(result.Inventory.Slots) != 20 || result.Inventory.Slots[19].Quantity != 99 {
		t.Fatal(result, err)
	}
	w.assertLayer(t, 8, 8, "rubble", strPtr("4"))
}

func TestRoofRemoveVersusCollapse(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	w := newWorld(t)
	a, b := w.player(t), w.player(t)
	w.stand(t, a, 8, 8)
	w.stand(t, b, 8, 8)
	w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES
 ($1,8,8,'roof','roof-tile'),($1,9,8,'roof','roof-tile'),
 ($1,8,7,'feature','wood-door-v-open'),($1,8,7,'durability','1')`)
	start := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		<-start
		_, err := w.svc.RemoveRoof(ctx, w.gameID, a, 8, 8, "0,0;1,0")
		done <- err
	}()
	close(start)
	hit, err := w.svc.Strike(ctx, w.gameID, b, 8, 7, "wood-door-v-open")
	removeErr := <-done
	if err != nil || !hit.Broken || len(hit.Inventory.Slots) != 1 || hit.Inventory.Slots[0].Item.Slug != "wood-door" {
		t.Fatal(hit, err)
	}
	if removeErr != nil && !errors.Is(removeErr, ErrAlreadyTaken) {
		t.Fatal(removeErr)
	}
	var refunded, piles int
	err = w.pool.QueryRow(ctx, `SELECT
 (SELECT coalesce(sum(quantity),0) FROM inventory_slots s JOIN items i ON i.id=s.item_id WHERE s.game_id=$1 AND i.slug='roof-tile'),
 (SELECT coalesce(sum(value::int),0) FROM map_cells WHERE game_id=$1 AND layer='rubble')`, w.gameID).Scan(&refunded, &piles)
	if err != nil || refunded+piles != 2 || piles != len(hit.Cells) || (removeErr == nil) != (refunded == 2) {
		t.Fatal(refunded, piles, hit, removeErr, err)
	}
	for _, x := range []int{8, 9} {
		w.assertLayer(t, x, 8, "roof", nil)
	}
}

func TestRoofBuriedChestContentsAndFloor(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	p := w.player(t)
	w.stand(t, p, 8, 8)
	chest := inventory.Chest{X: 9, Y: 8}
	w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES
 ($1,9,8,'feature','chest'),($1,9,8,'floor','wood-floor'),($1,9,8,'floor_durability','4'),
 ($1,8,7,'feature','wood-wall'),($1,8,7,'durability','1'),
 ($1,8,8,'roof','roof-tile'),($1,9,8,'roof','roof-tile'),($1,7,8,'feature','chest')`)
	w.roofSetup(t, `INSERT INTO chest_slots(game_id,x,y,slot_index,item_id,quantity) SELECT $1,9,8,5,id,13 FROM items WHERE slug='wood'`)
	if _, err := w.svc.Strike(ctx, w.gameID, p, 8, 7, "wood-wall"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.LootRubble(ctx, w.gameID, p, 8, 8); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Transfer(ctx, w.gameID, p, inventory.Transfer{From: &inventory.Chest{X: 7, Y: 8}, To: &chest, Quantity: 1}); !errors.Is(err, inventory.ErrChestMissing) {
		t.Fatal(err)
	}
	for _, kind := range []string{"chest", "wood-floor"} {
		if _, err := w.svc.Strike(ctx, w.gameID, p, 9, 8, kind); !errors.Is(err, ErrBlocked) {
			t.Fatal(kind, err)
		}
	}
	snapshot, err := w.svc.Snapshot(ctx, w.gameID, mapstate.Window{})
	cells := snapshot.Cells
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, cell := range cells {
		if cell.X == 9 && cell.Y == 8 {
			found = true
			for layer, want := range map[string]string{"rubble": "1", "feature": "chest", "floor": "wood-floor", "floor_durability": "4"} {
				if value := cell.Layers[layer]; value == nil || *value != want {
					t.Fatal(cell)
				}
			}
		}
	}
	if !found {
		t.Fatal("missing buried chest in snapshot")
	}
	if _, err := w.svc.LootRubble(ctx, w.gameID, p, 9, 8); err != nil {
		t.Fatal(err)
	}
	bag, err := w.svc.OpenChest(ctx, w.gameID, p, chest)
	if err != nil || len(bag.Slots) != 1 || bag.Slots[0].Index != 5 || bag.Slots[0].Quantity != 13 || bag.Slots[0].Item.Slug != "wood" {
		t.Fatal(bag, err)
	}
	if _, err := w.svc.Strike(ctx, w.gameID, p, 9, 8, "chest"); !errors.Is(err, mapstate.ErrChestNotEmpty) {
		t.Fatal(err)
	}
	w.assertLayer(t, 9, 8, "floor_durability", strPtr("4"))
}

func TestRoofReinforcementAndBuriedLayers(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	p := w.player(t)
	w.stand(t, p, 8, 8)
	w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES
 ($1,9,8,'roof','roof-tile'),($1,9,7,'feature','wood-wall'),
 ($1,8,9,'rubble','1'),($1,7,8,'rubble','1'),($1,7,8,'feature','workbench'),
 ($1,8,7,'rubble','1'),($1,8,7,'flora','flower-0')`)
	w.roofSetup(t, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,0,id,1 FROM items WHERE slug='wood-post'`, p)
	for _, kind := range []string{"wood-wall", "wood-wall-v", "wood-door", "wood-door-v"} {
		if _, err := w.svc.Place(ctx, w.gameID, p, 9, 8, 0, kind); !errors.Is(err, ErrBlocked) {
			t.Fatalf("partition %s on roof: %v", kind, err)
		}
	}
	for _, kind := range []string{"wood-floor", "wood-floor-v", "wood-post", "chest", "wood-wall", "workbench"} {
		if _, err := w.svc.Place(ctx, w.gameID, p, 8, 9, 0, kind); !errors.Is(err, ErrBlocked) {
			t.Fatalf("placement %s on rubble: %v", kind, err)
		}
	}
	if _, err := w.svc.Gather(ctx, w.gameID, p, 8, 7, "flower-0"); !errors.Is(err, ErrBlocked) {
		t.Fatal(err)
	}
	w.assertLayer(t, 8, 7, "flora", strPtr("flower-0"))
	svc := craft.NewService(w.pool, inventory.NewRepository(w.pool), w.svc.games, w.svc)
	if _, err := svc.Craft(ctx, w.gameID, p, "roof-tile", &craft.Station{X: 7, Y: 8}); !errors.Is(err, craft.ErrStation) {
		t.Fatal(err)
	}
	if _, err := w.svc.Place(ctx, w.gameID, p, 9, 8, 0, "wood-post"); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 10; i++ {
		result, err := w.svc.Strike(ctx, w.gameID, p, 9, 8, "wood-post")
		if err != nil || result.Broken != (i == 10) || len(result.Cells) != 0 {
			t.Fatal(i, result, err)
		}
	}
	w.assertLayer(t, 9, 8, "roof", strPtr("roof-tile"))
	if seen, _ := w.layerValue(t, 9, 8, "rubble"); seen {
		t.Fatal("redundant post caused debris")
	}
}

func TestRoofActionReach(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	absent, p := w.player(t), w.player(t)
	w.stand(t, p, -1, -1)
	w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES
 ($1,-1,-1,'roof','roof-tile'),($1,-1,-2,'rubble','1')`)
	for _, id := range []string{absent, p} {
		x := -1
		if id == p {
			x = 0
		}
		if _, err := w.svc.RemoveRoof(ctx, w.gameID, id, x, -1, "0,0"); !errors.Is(err, ErrNotInReach) {
			t.Fatal(err)
		}
		if _, err := w.svc.LootRubble(ctx, w.gameID, id, x, -2); !errors.Is(err, ErrNotInReach) {
			t.Fatal(err)
		}
	}
	if _, err := w.svc.Place(ctx, w.gameID, p, 2, -1, 0, "roof-tile"); !errors.Is(err, ErrNotInReach) {
		t.Fatal(err)
	}
	for _, kind := range []string{"roof-tile-v", "wood-post-v", "rubble"} {
		if _, err := w.svc.Place(ctx, w.gameID, p, 0, -1, 0, kind); !errors.Is(err, ErrInvalidKind) {
			t.Fatal(kind, err)
		}
	}
	for _, kind := range []string{"roof-tile", "rubble"} {
		if _, err := w.svc.Strike(ctx, w.gameID, p, -1, -1, kind); !errors.Is(err, ErrInvalidKind) {
			t.Fatal(kind, err)
		}
	}
	if _, err := w.svc.LootRubble(ctx, w.gameID, p, -1, -2); err != nil {
		t.Fatal(err)
	}
	result, err := w.svc.RemoveRoof(ctx, w.gameID, p, -1, -1, "0,0")
	if err != nil || len(result.Cells) != 0 || len(result.Inventory.Slots) != 1 || result.Inventory.Slots[0].Quantity != 2 {
		t.Fatal(result, err)
	}
}
