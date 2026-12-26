package gather

import "game/backend/internal/mapstate"

// handDamage is one bare-handed blow. A tool later replaces this number.
const handDamage = 1

var grassTile = "grass"

type drop struct {
	Slug     string
	Quantity int
}

type node struct {
	Max    int
	Loot   []drop
	Target mapstate.Node
}

func breakable(kind string) (node, bool) {
	nodes := map[string]node{
		"tree": {
			Max:    10,
			Loot:   []drop{{Slug: "wood", Quantity: 4}},
			Target: mapstate.Node{Layer: mapstate.LayerTree, PresentValue: "present"},
		},
		"stone": {
			Max:    20,
			Loot:   []drop{{Slug: "stone", Quantity: 5}},
			Target: mapstate.Node{Layer: mapstate.LayerTerrain, PresentValue: "stone", ClearedValue: &grassTile},
		},
	}
	found, ok := nodes[kind]
	return found, ok
}
