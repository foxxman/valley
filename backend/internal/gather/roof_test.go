package gather

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"game/backend/internal/mapstate"
)

func rectangularRoof(minX, maxX, minY, maxY int) string {
	var offsets []string
	for x := minX; x <= maxX; x++ {
		for y := minY; y <= maxY; y++ {
			offsets = append(offsets, fmt.Sprintf("%d,%d", x, y))
		}
	}
	return strings.Join(offsets, ";")
}

func TestRoofLifecycle(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	player := w.player(t)
	w.stand(t, player, 8, 8)
	// Interior [6,12]×[5,11]. Only (9,8) exceeds the span.
	_, err := w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value)
 SELECT $1,x,y,'feature',CASE WHEN x=5 AND y=8 THEN 'wood-door-v-open' ELSE 'wood-wall' END
 FROM generate_series(5,13) x CROSS JOIN generate_series(4,12) y
 WHERE x IN (5,13) OR y IN (4,12)`, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	give := func(slot int, slug string, qty int) {
		t.Helper()
		_, err := w.pool.Exec(ctx, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,$3,id,$4 FROM items WHERE slug=$5`, w.gameID, player, slot, qty, slug)
		if err != nil {
			t.Fatal(err)
		}
	}
	give(0, "wood-post", 1)
	give(1, "roof-tile", 48)
	place := func() (Result, error) {
		return w.svc.PlaceConfirmed(ctx, w.gameID, player, 8, 8, 1, "roof-tile", rectangularRoof(-2, 4, -3, 3))
	}
	if _, err := place(); !errors.Is(err, ErrRoofUnsupported) {
		t.Fatal(err)
	}
	if _, err := w.svc.Place(ctx, w.gameID, player, 9, 8, 0, "wood-post"); err != nil {
		t.Fatal(err)
	}
	if _, err := place(); !errors.Is(err, ErrRoofMaterials) {
		t.Fatal(err)
	}
	if seen, _ := w.layerValue(t, 8, 8, mapstate.LayerRoof); seen {
		t.Fatal("unpaid roof persisted")
	}
	give(2, "roof-tile", 1)
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			result, err := place()
			if err == nil && (result.Cell.X != 8 || result.Cell.Y != 8 || len(result.Cells) != 48 || len(result.Inventory.Slots) != 0) {
				err = errors.New("incorrect roof batch or debit")
			}
			results <- err
		}()
	}
	a, b := <-results, <-results
	if b == nil {
		a, b = b, a
	}
	if a != nil || !errors.Is(b, ErrRoofCovered) {
		t.Fatalf("duplicate roof: %v %v", a, b)
	}
	for i := 0; i < 9; i++ {
		hit, err := w.svc.Strike(ctx, w.gameID, player, 9, 8, "wood-post")
		if err != nil || hit.Broken || len(hit.Cells) > 0 {
			t.Fatal(hit, err)
		}
	}
	tile := "roof-tile"
	w.assertLayer(t, 9, 8, "roof", &tile)
	hit, err := w.svc.Strike(ctx, w.gameID, player, 9, 8, "wood-post")
	if err != nil || !hit.Broken || len(hit.Cells) != 48 || len(hit.Inventory.Slots) != 1 {
		t.Fatal(hit, err)
	}
	if v, ok := hit.Cell.Layers["roof"]; !ok || v != nil {
		t.Fatal(hit.Cell)
	}
	if v := hit.Cell.Layers["rubble"]; v == nil || *v != "1" {
		t.Fatal(hit.Cell)
	}
	for _, c := range hit.Cells {
		if v := c.Layers["rubble"]; v == nil || *v != "1" {
			t.Fatal(c)
		}
		w.assertLayer(t, c.X, c.Y, "rubble", c.Layers["rubble"])
		if v, ok := c.Layers["roof"]; !ok || v != nil || c.X == 9 && c.Y == 8 {
			t.Fatal(c)
		}
	}
	w.assertLayer(t, 8, 8, "roof", nil)
	w.assertLayer(t, 9, 8, "roof", nil)
	slot := hit.Inventory.Slots[0]
	if slot.Item.Slug != "wood-post" {
		t.Fatal(slot)
	}
	if _, err := w.svc.Place(ctx, w.gameID, player, 9, 8, slot.Index, "wood-post"); !errors.Is(err, ErrBlocked) {
		t.Fatal("built over rubble", err)
	}
}

func TestRoofWallCollapseRollback(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	player, full := w.player(t), w.player(t)
	w.stand(t, player, 8, 8)
	w.stand(t, full, 8, 8)
	w.fillBag(t, full)
	_, err := w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES
 ($1,9,8,'feature','wood-wall'), ($1,9,8,'durability','1'),
 ($1,8,8,'roof','roof-tile'), ($1,10,8,'roof','roof-tile'), ($1,12,8,'roof','roof-tile')`, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	strike := func(id string) (StrikeResult, error) { return w.svc.Strike(ctx, w.gameID, id, 9, 8, "wood-wall") }
	if _, err := strike(full); !errors.Is(err, ErrBagFull) {
		t.Fatal(err)
	}
	tile := "roof-tile"
	w.assertLayer(t, 8, 8, "roof", &tile)
	if seen, _ := w.layerValue(t, 8, 8, "rubble"); seen {
		t.Fatal("rubble not rolled back")
	}
	result, err := strike(player)
	if err != nil || len(result.Cells) != 2 {
		t.Fatal(result, err)
	}
	one := "1"
	if seen, _ := w.layerValue(t, 9, 8, "rubble"); seen {
		t.Fatal("pile outside roof")
	}
	w.assertLayer(t, 8, 8, "rubble", &one)
	w.assertLayer(t, 10, 8, "rubble", &one)
	w.assertLayer(t, 8, 8, "roof", nil)
	w.assertLayer(t, 10, 8, "roof", nil)
	w.assertLayer(t, 12, 8, "roof", &tile)
}

func TestRemoveRoofAtomic(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	a, b, full := w.player(t), w.player(t), w.player(t)
	for _, id := range []string{a, b, full} {
		w.stand(t, id, 8, 8)
	}
	w.fillBag(t, full)
	_, err := w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value)
 SELECT $1::uuid,x,y,'roof','roof-tile' FROM generate_series(8,17) x CROSS JOIN generate_series(8,17) y
 UNION ALL SELECT $1,18,8,'feature','wood-wall'
 UNION ALL SELECT $1,9,8,'feature','wood-post'
 UNION ALL SELECT $1,19,8,'roof','roof-tile'`, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	remove := func(id string) (Result, error) {
		return w.svc.RemoveRoof(ctx, w.gameID, id, 8, 8, rectangularRoof(0, 9, 0, 9))
	}
	if _, err := w.svc.RemoveRoof(ctx, w.gameID, a, 9, 8, "0,0"); !errors.Is(err, ErrNotInReach) {
		t.Fatal(err)
	}
	if _, err := remove(full); !errors.Is(err, ErrBagFull) {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, id := range []string{a, b} {
		go func() {
			result, err := remove(id)
			if err == nil {
				slots := result.Inventory.Slots
				if len(result.Cells) != 99 || len(slots) != 2 || slots[0].Quantity+slots[1].Quantity != 100 || slots[0].Item.Slug != "roof-tile" {
					err = errors.New("incorrect removal batch or refund")
				}
			}
			results <- err
		}()
	}
	first, second := <-results, <-results
	if second == nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrAlreadyTaken) {
		t.Fatal(first, second)
	}
	wall, post, tile := "wood-wall", "wood-post", "roof-tile"
	w.assertLayer(t, 18, 8, "feature", &wall)
	w.assertLayer(t, 9, 8, "feature", &post)
	w.assertLayer(t, 19, 8, "roof", &tile)
	w.assertLayer(t, 9, 8, "roof", nil)
	if seen, _ := w.layerValue(t, 8, 8, "rubble"); seen {
		t.Fatal("clean removal created debris")
	}
}
