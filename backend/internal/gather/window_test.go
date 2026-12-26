package gather

import (
	"context"
	"game/backend/internal/mapstate"
	"testing"
)

func TestJournalWindow(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	// Centre (-1,1) includes [-96,80) x [-64,112).
	_, err := w.pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer)
 SELECT $1, x,y,'flora' FROM (VALUES (-96,-64), (79,111), (-97,0), (80,0), (0,-65), (0,112)) AS points(x,y)`, w.gameID)
	if err != nil {
		t.Fatal(err)
	}
	cells, err := w.svc.List(ctx, w.gameID, mapstate.Window{CX: -1, CY: 1})
	if err != nil || len(cells) != 2 || cells[0].X != -96 || cells[1].Y != 111 {
		t.Fatalf("%+v %v", cells, err)
	}
}
