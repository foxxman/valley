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
	placed := func(slug, layer string) node {
		return node{
			Max:    10,
			Loot:   []drop{{Slug: slug, Quantity: 1}},
			Target: mapstate.Node{Layer: layer, PresentValue: kind},
		}
	}
	switch kind {
	case "wood-wall", "wood-wall-v":
		return placed("wood-wall", mapstate.LayerFeature), true
	case "wood-door", "wood-door-open", "wood-door-v", "wood-door-v-open":
		return placed("wood-door", mapstate.LayerFeature), true
	case "wood-floor", "wood-floor-v":
		return placed("wood-floor", mapstate.LayerFloor), true
	case "chest", "workbench", "wood-post":
		return placed(kind, mapstate.LayerFeature), true
	}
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
