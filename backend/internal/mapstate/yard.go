package mapstate

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

const (
	BatchLayer = "batch"
	Rack       = "drying-rack"
	Thresher   = "threshing-floor"
	Stook      = "stook"
	Bale       = "straw-bale"
)

// All occupied cells carry the same state. X,Y is the north-west anchor.
// A due time of zero denotes an empty dryer or a non-drying facility.
type Batch struct {
	Kind  string `json:"kind"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Count int    `json:"count"`
	Due   int64  `json:"due"`
	Hits  int    `json:"hits"`
	Done  int    `json:"done"`
}

func (b Batch) Cells() []Cell {
	c := []Cell{{X: b.X, Y: b.Y}}
	if b.Kind == Rack || b.Kind == Thresher {
		c = append(c, Cell{X: b.X + 1, Y: b.Y})
	}
	if b.Kind == Thresher {
		c = append(c, Cell{X: b.X, Y: b.Y + 1}, Cell{X: b.X + 1, Y: b.Y + 1})
	}
	return c
}

func LockYard(ctx context.Context, tx pgx.Tx, id string, x, y int) error {
	// Include the placement locks of the farthest possible component.
	return lockRegion(ctx, tx, id, x, y, 3)
}
func ReadBatch(ctx context.Context, tx pgx.Tx, id string, x, y int) (Batch, string, error) {
	var b Batch
	var body, owner string
	err := tx.QueryRow(ctx, `SELECT value,coalesce(farmer_id::text,'') FROM map_cells
 WHERE game_id=$1 AND x=$2 AND y=$3 AND layer='batch' AND value IS NOT NULL FOR UPDATE`, id, x, y).Scan(&body, &owner)
	if err != nil {
		return b, "", err
	}
	err = json.Unmarshal([]byte(body), &b)
	return b, owner, err
}

func WriteBatch(ctx context.Context, tx pgx.Tx, id, owner string, b Batch, remove bool) ([]Cell, error) {
	cells := b.Cells()
	raw, err := json.Marshal(b)
	if err != nil {
		return nil, err
	}
	body := string(raw)
	for i := range cells {
		c := &cells[i]
		c.Layers = map[string]*string{LayerFeature: &b.Kind, BatchLayer: &body}
		if remove {
			tag, err := tx.Exec(ctx, `DELETE FROM map_cells WHERE game_id=$1 AND x=$2 AND y=$3 AND layer IN ('batch','feature')`, id, c.X, c.Y)
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() != 2 {
				return nil, errors.New("incomplete farm facility")
			}
			c.Layers[BatchLayer], c.Layers[LayerFeature] = nil, nil
		} else {
			_, err = tx.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value,farmer_id) VALUES($1,$2,$3,'batch',$4,$5)
    ON CONFLICT(game_id,x,y,layer) DO UPDATE SET value=excluded.value`, id, c.X, c.Y, body, owner)
			if err != nil {
				return nil, err
			}
		}
	}
	return cells, nil
}
