package simulation

import (
	"context"
	"encoding/json"

	"game/backend/internal/game"
	"game/backend/internal/mapstate"
	"game/backend/internal/worldgen"
)

const size = worldgen.ChunkSize

type chunk struct{ x, y int }

func region(t tile) chunk {
	// Arithmetic shift is floor division, also west/north of the origin.
	return chunk{t.x >> 4, t.y >> 4}
}

func index(t tile) int { return (t.y&(size-1))*size + (t.x & (size - 1)) }

type flags uint16

const (
	solid flags = 1 << iota
	water
	tree
	deck
	feature
	covered
	doorway
	vertical
	buried
	bloom
	berries
	floored
	lit
	vegetation
	shards
)

type terrain struct {
	batches  map[int]mapstate.Batch
	fields   map[int]string
	props    map[int]string
	revision int64
	cells    [size * size]flags
}

type grid map[chunk]*terrain

func (g grid) walkable(t tile) bool {
	return g.passable(t, false)
}

func (g grid) passable(t tile, canSwim bool) bool {
	c := g[region(t)]
	if c == nil {
		return false
	}
	f := c.cells[index(t)] & (solid | water | deck | tree | feature)
	return f == 0 || f == (water|deck) || (canSwim && f == water)
}

func (g grid) swimming(t tile) bool {
	c := g[region(t)]
	return c != nil && c.cells[index(t)]&(water|deck) == water
}

// Swimming remains possible in open water, but never through the side rails.
func (g grid) canStep(from, to tile) bool {
	if !g.passable(to, true) {
		return false
	}
	onDeck := func(t tile) bool {
		c := g[region(t)]
		return c != nil && c.cells[index(t)]&deck != 0
	}
	return !(onDeck(from) && g.swimming(to) || onDeck(to) && g.swimming(from))
}

func surface(kind string) flags {
	switch kind {
	case "water":
		return water
	case "stone-shards":
		return shards
	case "stone":
		return solid
	}
	return 0
}

func (g grid) patch(cell mapstate.Cell, rev int64) {
	t := tile{cell.X, cell.Y}
	c := g[region(t)]
	if c == nil || c.revision >= rev {
		return
	}
	f := &c.cells[index(t)]
	if raw, ok := cell.Layers[mapstate.BatchLayer]; ok {
		delete(c.batches, index(t))
		var b mapstate.Batch
		if raw != nil && json.Unmarshal([]byte(*raw), &b) == nil {
			if c.batches == nil {
				c.batches = map[int]mapstate.Batch{}
			}
			c.batches[index(t)] = b
		}
	}
	if v, ok := cell.Layers[mapstate.LayerFlora]; ok {
		*f &^= bloom | berries | vegetation
		delete(c.fields, index(t))
		if v != nil {
			c.plant(index(t), *v)
		}
		if v != nil && mapstate.Berries(*v, t.x, t.y) {
			*f |= berries
		}
		if v != nil && mapstate.IsFlower(*v) {
			*f |= bloom
		}
	}
	if v, ok := cell.Layers[mapstate.LayerTorch]; ok {
		*f &^= lit
		if v != nil {
			*f |= lit
		}
	}
	if v, ok := cell.Layers[mapstate.LayerFloor]; ok {
		*f &^= floored
		if v != nil {
			*f |= floored
		}
		*f &^= deck
		if v != nil && *v == mapstate.Bridge {
			*f |= deck
		}
	}
	if v, ok := cell.Layers[mapstate.LayerTree]; ok {
		*f &^= tree
		if v != nil {
			*f |= tree
		}
	}
	if v, ok := cell.Layers[mapstate.LayerTerrain]; ok && v != nil {
		*f &^= solid | water | shards
		*f |= surface(*v)
	}
	for layer, bit := range map[string]flags{mapstate.LayerRoof: covered, mapstate.LayerRubble: buried} {
		if v, ok := cell.Layers[layer]; ok {
			*f &^= bit
			if v != nil {
				*f |= bit
			}
		}
	}
	if v, ok := cell.Layers[mapstate.LayerFeature]; ok {
		delete(c.props, index(t))
		if v != nil {
			if c.props == nil {
				c.props = map[int]string{}
			}
			c.props[index(t)] = *v
		}
		*f &^= feature | doorway | vertical
		if v != nil {
			switch *v {
			case "wood-door", "wood-door-open":
				*f |= doorway
			case "wood-door-v", "wood-door-v-open":
				*f |= doorway | vertical
			}
			if mapstate.Furniture(*v) {
				*f |= feature
			}
			switch *v {
			case mapstate.Stook, mapstate.Rack, mapstate.Bale, "wood-wall", "wood-wall-v", "wood-post", "wood-door", "wood-door-v", "chest", "workbench":
				*f |= feature
			}
		}
	}
}

func (g grid) apply(edit change) {
	g.patch(edit.cell, edit.cell.Revision)
	for _, cell := range edit.extra {
		g.patch(cell, edit.cell.Revision)
	}
}

type windowRequest struct {
	window  mapstate.Window
	missing []chunk
}

type windowResult struct {
	grid grid
	err  error
}

// Only one asynchronous load per world. Generate just the missing strip
// when a player crosses a boundary. Existing chunks stay live during I/O.
func loadWindow(ctx context.Context, store terrainStore, game game.Game, req windowRequest) windowResult {
	g := make(grid, len(req.missing))
	for _, p := range req.missing {
		if ctx.Err() != nil {
			return windowResult{err: ctx.Err()}
		}
		base, err := worldgen.Meadow(game.GeneratorVersion, game.WorldSeed, p.x, p.y)
		if err != nil {
			return windowResult{err: err}
		}
		c := &terrain{revision: -1}
		for i, b := range base {
			if b.Tree {
				c.cells[i] |= tree
			}
			c.cells[i] |= surface(b.Terrain)
			c.plant(i, b.Flora)
			if mapstate.IsFlower(b.Flora) {
				c.cells[i] |= bloom
			}
			if mapstate.Berries(b.Flora, p.x*size+i%size, p.y*size+i/size) {
				c.cells[i] |= berries
			}
		}
		g[p] = c
	}
	snap, err := store.Snapshot(ctx, game.ID, req.window)
	if err != nil {
		return windowResult{err: err}
	}
	for _, cell := range snap.Cells {
		g.patch(cell, snap.Revision)
	}
	for _, c := range g {
		c.revision = snap.Revision
	}
	return windowResult{grid: g}
}
