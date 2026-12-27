package httpapi

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"game/backend/internal/gather"
	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"
	"game/backend/internal/player"
	"game/backend/internal/realtime"
)

func TestRoofActionsRejectInvalidRequests(t *testing.T) {
	mux := http.NewServeMux()
	journal, pub := &fakeMap{}, &fakePublish{}
	RegisterMap(mux, journal, &fakeAuth{current: player.Player{ID: "builder"}}, pub)
	cookies := map[string]string{accessCookie: "access-1"}
	const root = "/api/games/world/actions/"
	const coords = `{"x":0,"y":-16}`
	for _, action := range []string{"loot", "remove-roof"} {
		if r := request(t, mux, http.MethodPost, root+action, coords, nil); r.Code != 401 {
			t.Fatal(action, r.Code)
		}
		for _, body := range []string{"", "null", "{}", `{"x":0}`, `{"y":0}`, `{"x":null,"y":0}`, `{"x":1.5,"y":1}`, `{"x":1,"y":"0"}`} {
			if r := request(t, mux, http.MethodPost, root+action, body, cookies); r.Code != 400 {
				t.Fatalf("%s %q: %d", action, body, r.Code)
			}
		}
	}
	for path, body := range map[string]string{"place": `{"x":0,"y":0,"kind":"roof-tile","slot":0}`, "remove-roof": coords} {
		if r := request(t, mux, http.MethodPost, root+path, body, cookies); r.Code != 400 {
			t.Fatalf("missing roof plan on %s: %d", path, r.Code)
		}
	}
	if journal.gathers != 0 || pub.calls != 0 {
		t.Fatal("invalid request reached service or room")
	}
	for _, tc := range []struct {
		err     error
		status  int
		code    string
		actions []string
	}{
		{gather.ErrNotInReach, 400, "not_in_reach", []string{"remove-roof", "loot"}},
		{gather.ErrAlreadyTaken, 409, "already_taken", []string{"remove-roof", "loot"}},
		{gather.ErrBagFull, 409, "bag_full", []string{"remove-roof", "loot"}},
		{gather.ErrRoofChanged, 409, "roof_changed", []string{"place", "remove-roof"}},
		{gather.ErrRoofOpen, 409, "roof_open", []string{"place"}},
		{gather.ErrRoofDoor, 409, "roof_door", []string{"place"}},
		{gather.ErrRoofLarge, 409, "roof_large", []string{"place"}},
		{gather.ErrRoofUnsupported, 409, "roof_unsupported", []string{"place"}},
		{gather.ErrRoofCovered, 409, "roof_covered", []string{"place"}},
		{gather.ErrRoofMaterials, 409, "roof_materials", []string{"place"}},
	} {
		for _, action := range tc.actions {
			journal.err = tc.err
			body := coords
			if action == "remove-roof" {
				body = `{"x":0,"y":-16,"roofPlan":"0,0"}`
			}
			if action == "place" {
				body = `{"x":0,"y":-16,"slot":0,"kind":"roof-tile","roofPlan":"0,0"}`
			}
			rec := request(t, mux, http.MethodPost, root+action, body, cookies)
			var msg errorBody
			if rec.Code != tc.status || json.Unmarshal(rec.Body.Bytes(), &msg) != nil || msg.Error.Code != tc.code || pub.calls != 0 {
				t.Fatalf("%s: want %s, got %d %s, published %d", action, tc.code, rec.Code, rec.Body, pub.calls)
			}
		}
	}
}

func TestRoofRoomDelivery(t *testing.T) {
	hub := realtime.NewHub()
	author, observer, outsider := hub.Add("builder", "a"), hub.Add("observer", "b"), hub.Add("other", "c")
	author.Join("game:world")
	observer.Join("game:world")
	outsider.Join("game:elsewhere")
	journal := &fakeMap{}
	mux := http.NewServeMux()
	RegisterMap(mux, journal, &fakeAuth{current: player.Player{ID: "builder"}}, hub)
	one := "1"
	for index, step := range []struct {
		action string
		layers map[string]*string
		count  int
	}{
		{"remove-roof", map[string]*string{"roof": nil}, 256},
		{"strike", map[string]*string{"roof": nil, "rubble": &one}, 256},
		{"loot", map[string]*string{"rubble": &one}, 1},
		{"loot", map[string]*string{"rubble": nil}, 1},
	} {
		batch := make([]mapstate.Cell, step.count)
		for i := range batch {
			batch[i] = mapstate.Cell{X: i % 16, Y: -16 + i/16, Layers: step.layers}
		}
		body := `{"x":0,"y":-16}`
		if step.action == "remove-roof" {
			body = `{"x":0,"y":-16,"roofPlan":"0,0"}`
		}
		if step.action == "strike" {
			body = `{"x":0,"y":-16,"kind":"wood-post"}`
			batch[0].Layers = map[string]*string{"feature": nil, "roof": nil, "rubble": &one}
		}
		batch[0].Revision = int64(index + 31)
		bag := inventory.Inventory{BagVersion: 7, Capacity: 20, Slots: []inventory.Slot{{Index: 7, Quantity: 3}}}
		journal.result = gather.Result{Inventory: bag, Cell: batch[0], Cells: batch[1:]}
		journal.strikeResult = gather.StrikeResult{Broken: true, Inventory: bag, Cell: batch[0], Cells: batch[1:]}
		rec := request(t, mux, http.MethodPost, "/api/games/world/actions/"+step.action, body, map[string]string{accessCookie: "access-1"})
		var response gatherBody
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &response) != nil || len(response.Slots) != 1 || response.Capacity != 20 || response.BagVersion != 7 || response.Cell.Revision != batch[0].Revision {
			t.Fatal(rec.Code, rec.Body)
		}
		for _, client := range []*realtime.Client{author, observer} {
			if len(client.Events()) != 1 {
				t.Fatalf("%s: %d events", client.PlayerID(), len(client.Events()))
			}
			event := <-client.Events()
			var payload struct {
				cellBody
				Cells []cellBody `json:"cells"`
			}
			var fields map[string]json.RawMessage
			if event.Type != "map" || event.Room != "game:world" || json.Unmarshal(event.Payload, &payload) != nil || json.Unmarshal(event.Payload, &fields) != nil {
				t.Fatal(event)
			}
			if step.action == "strike" {
				var info map[string]any
				if json.Unmarshal(fields["strike"], &info) != nil || len(info) != 4 || info["playerId"] == nil || info["mainHand"] != "" || info["dx"] != float64(0) || info["dy"] != float64(0) {
					t.Fatalf("unexpected strike data %v", info)
				}
				delete(fields, "strike")
			}
			for key := range fields {
				if key != "x" && key != "y" && key != "layers" && key != "cells" && key != "revision" {
					t.Fatalf("private field in event: %s", key)
				}
			}
			if !reflect.DeepEqual(payload.cellBody, response.Cell) || !reflect.DeepEqual(payload.Cells, response.Cells) || len(payload.Cells) != step.count-1 {
				t.Fatal("HTTP and map batch differ", step.action)
			}
			for i, c := range append([]cellBody{payload.cellBody}, payload.Cells...) {
				if c.X != batch[i].X || c.Y != batch[i].Y || !reflect.DeepEqual(c.Layers, batch[i].Layers) {
					t.Fatal(i, c)
				}
			}
		}
		if len(outsider.Events()) != 0 {
			t.Fatal("event leaked across games")
		}
	}
}
