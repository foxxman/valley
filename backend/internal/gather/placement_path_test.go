package gather

import (
	"context"
	"errors"
	"testing"
)

func TestPlacementBehindDoorRollsBack(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	p := w.player(t)
	w.stand(t, p, 8, 8)
	w.roofSetup(t, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES
 ($1,9,8,'feature','wood-door-v'), ($1,10,7,'feature','wood-wall'), ($1,11,8,'feature','wood-wall-v'),
 ($1,10,9,'feature','wood-wall'), ($1,9,7,'feature','wood-wall-v'), ($1,9,9,'feature','wood-wall-v'),
 ($1,10,8,'flora',NULL), ($1,10,8,'tree',NULL), ($1,10,8,'terrain','grass')`)
	w.roofSetup(t, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,CASE WHEN slug='wood-floor' THEN 0 ELSE 1 END,id,1 FROM items WHERE slug IN ('roof-tile','wood-floor')`, p)
	for _, kind := range []string{"wood-floor", "chest", "wood-post", "workbench", "wood-wall"} {
		if _, err := w.svc.Place(ctx, w.gameID, p, 10, 8, 0, kind); !errors.Is(err, ErrBlocked) {
			t.Fatal(kind, err)
		}
	}
	cover := func() error {
		_, err := w.svc.PlaceConfirmed(ctx, w.gameID, p, 10, 8, 1, "roof-tile", "0,0")
		return err
	}
	if err := cover(); !errors.Is(err, ErrBlocked) {
		t.Fatal(err)
	}
	for _, layer := range []string{"floor", "roof", "feature"} {
		if seen, _ := w.layerValue(t, 10, 8, layer); seen {
			t.Fatal(layer)
		}
	}
	if _, err := w.svc.Door(ctx, w.gameID, p, 9, 8, "wood-door-v"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Place(ctx, w.gameID, p, 10, 8, 0, "wood-floor"); err != nil {
		t.Fatal(err)
	}
	if err := cover(); err != nil {
		t.Fatal(err)
	}
	if w.slotCount(t, p) != 0 {
		t.Fatal("unexpected charge")
	}
}
