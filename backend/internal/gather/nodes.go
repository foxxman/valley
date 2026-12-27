package gather

import (
	"game/backend/internal/damage"
	"game/backend/internal/mapstate"
)

var grassTile = "grass"

type drop struct {
	Slug     string
	Quantity int
}

type node struct {
	Effective []damage.Type
	Max       int
	Loot      []drop
	Target    mapstate.Node
}

func breakable(kind string) (node, bool) {
	placed := func(slug, layer string) node {
		return node{
			Max:       10,
			Effective: []damage.Type{damage.Chopping},
			Loot:      []drop{{Slug: slug, Quantity: 1}},
			Target:    mapstate.Node{Layer: layer, PresentValue: kind},
		}
	}
	if mapstate.Furniture(kind) || kind == "rug" {
		return placed(kind, mapstate.PlacementLayer(kind)), true
	}
	switch kind {
	case "torch":
		n := placed(kind, mapstate.LayerTorch)
		n.Max = 1
		return n, true
	case mapstate.BridgePost:
		return placed("wood-post", mapstate.LayerFeature), true
	case mapstate.Bridge:
		return placed(kind, mapstate.LayerFloor), true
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
			Max:       10,
			Effective: []damage.Type{damage.Chopping},
			Loot:      []drop{{Slug: "wood", Quantity: 4}},
			Target:    mapstate.Node{Layer: mapstate.LayerTree, PresentValue: "present"},
		},
		"stone": {
			Max:       20,
			Effective: []damage.Type{damage.Mining},
			Loot:      []drop{{Slug: "stone", Quantity: 5}},
			Target:    mapstate.Node{Layer: mapstate.LayerTerrain, PresentValue: "stone", ClearedValue: &grassTile},
		},
	}
	found, ok := nodes[kind]
	return found, ok
}
