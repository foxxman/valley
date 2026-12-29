package craft

import (
	"context"
	"github.com/jackc/pgx/v5"
	"testing"
)

type nearby bool

func (n nearby) StationNearby(_ context.Context, _ pgx.Tx, _, _ string, _, _ int, kind string) (bool, error) {
	return bool(n) && kind == Workbench, nil
}

func TestStationOnlyRecipe(t *testing.T) {
	recipe := Recipe{RequiredStation: Workbench}
	for _, tc := range []struct {
		station *Station
		near    nearby
		want    error
	}{
		{nil, true, ErrStation}, {&Station{}, false, ErrStation}, {&Station{}, true, nil},
	} {
		s := Service{stations: tc.near}
		if err := s.checkStation(context.Background(), nil, "world", "player", recipe, tc.station); err != tc.want {
			t.Fatalf("%+v: %v", tc, err)
		}
	}
}

func TestRoofRecipes(t *testing.T) {
	for _, tc := range []struct {
		slug, material string
		cost, count    int
	}{
		{"wood-post", "wood", 2, 1},
		{"wood-bridge", "wood", 2, 1},
		{"roof-tile", "stone", 1, 2},
	} {
		r, ok := Find(tc.slug)
		if !ok || r.RequiredStation != Workbench || r.ResultSlug != tc.slug || r.ResultQuantity != tc.count || len(r.Ingredients) != 1 || r.Ingredients[0] != (Ingredient{Slug: tc.material, Quantity: tc.cost}) {
			t.Fatalf("recipe %+v", r)
		}
	}
}

func TestFarmEquipmentAndStrawRoundTrip(t *testing.T) {
	for kind, cost := range map[string]int{"drying-rack": 6, "flail": 4, "threshing-floor": 6} {
		r, ok := Find(kind)
		if !ok || r.RequiredStation != Workbench || r.ResultSlug != kind || r.ResultQuantity != 1 || len(r.Ingredients) != 1 || r.Ingredients[0] != (Ingredient{"wood", cost}) {
			t.Fatal(kind, r)
		}
	}
	for _, pair := range []struct {
		recipe, input, output string
		from, to              int
	}{
		{"straw-bale", "straw", "straw-bale", 10, 1},
		{"unbundle-straw", "straw-bale", "straw", 1, 10},
	} {
		r, ok := Find(pair.recipe)
		if !ok || r.RequiredStation != "" || r.ResultSlug != pair.output || r.ResultQuantity != pair.to || len(r.Ingredients) != 1 || r.Ingredients[0] != (Ingredient{pair.input, pair.from}) {
			t.Fatal(pair.recipe, r)
		}
	}
}
