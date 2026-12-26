package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"game/backend/internal/craft"
	"game/backend/internal/inventory"
	"game/backend/internal/player"
)

type craftSpy struct{ station *craft.Station }

func (*craftSpy) List(context.Context, string) ([]craft.Listed, error) {
	return []craft.Listed{{Slug: "basic"}, {Slug: "special", RequiredStation: craft.Workbench}}, nil
}
func (s *craftSpy) Craft(_ context.Context, game, user, slug string, station *craft.Station) (inventory.Inventory, error) {
	s.station = station
	if game != "g" || user != "p" || slug != "special" {
		return inventory.Inventory{}, craft.ErrUnknownRecipe
	}
	if station == nil {
		return inventory.Inventory{}, craft.ErrStation
	}
	return inventory.Inventory{Capacity: 20}, nil
}

func TestCraftStationHTTP(t *testing.T) {
	mux := http.NewServeMux()
	spy := &craftSpy{}
	RegisterCraft(mux, spy, &fakeAuth{current: player.Player{ID: "p"}})
	cookies := map[string]string{accessCookie: "access-1"}
	r := request(t, mux, "GET", "/api/games/g/recipes", "", cookies)
	var catalog struct {
		Recipes []map[string]any `json:"recipes"`
	}
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &catalog) != nil || len(catalog.Recipes) != 2 || catalog.Recipes[0]["requiredStation"] != nil || catalog.Recipes[1]["requiredStation"] != "workbench" {
		t.Fatal(r.Body.String())
	}
	const path = "/api/games/g/actions/craft"
	r = request(t, mux, "POST", path, `{"recipe":"special"}`, cookies)
	var problem errorBody
	if r.Code != 409 || json.Unmarshal(r.Body.Bytes(), &problem) != nil || problem.Error.Code != "station_required" {
		t.Fatal(r.Body.String())
	}
	r = request(t, mux, "POST", path, `{"recipe":"special","station":{"x":-2,"y":0}}`, cookies)
	if r.Code != 200 || spy.station == nil || *spy.station != (craft.Station{X: -2}) {
		t.Fatal(r.Body.String(), spy.station)
	}
}
