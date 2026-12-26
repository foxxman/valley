package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"game/backend/internal/inventory"
	"game/backend/internal/player"
	"game/backend/internal/realtime"
)

type storageSpy struct {
	game, user string
	opened     inventory.Chest
	moves      []inventory.Transfer
	err        error
}

func (s *storageSpy) OpenChest(_ context.Context, g, p string, c inventory.Chest) (inventory.Inventory, error) {
	s.game, s.user, s.opened = g, p, c
	return inventory.Inventory{Capacity: 20}, s.err
}

func (s *storageSpy) Transfer(_ context.Context, g, p string, m inventory.Transfer) (inventory.Inventory, error) {
	s.game, s.user = g, p
	s.moves = append(s.moves, m)
	if m.From != nil && m.To != nil {
		return inventory.Inventory{}, s.err
	}
	return inventory.Inventory{Capacity: 20}, s.err
}

type chestEvents struct {
	t     *testing.T
	cells []inventory.Chest
}

func (b *chestEvents) Publish(room string, e realtime.Envelope, except *realtime.Client) {
	if room != "game:g" || e.Room != room || e.Type != "chest" || except != nil {
		b.t.Fatalf("unexpected broadcast %+v", e)
	}
	var cell inventory.Chest
	var fields map[string]any
	if json.Unmarshal(e.Payload, &cell) != nil || json.Unmarshal(e.Payload, &fields) != nil || len(fields) != 2 || fields["x"] == nil || fields["y"] == nil {
		b.t.Fatalf("expected only coordinates: %s", e.Payload)
	}
	b.cells = append(b.cells, cell)
}

func TestChestHTTP(t *testing.T) {
	mux := http.NewServeMux()
	spy := &storageSpy{}
	events := &chestEvents{t: t}
	RegisterStorage(mux, spy, &fakeAuth{current: player.Player{ID: "p"}}, events)
	cookies := map[string]string{accessCookie: "access-1"}
	const path = "/api/games/g/chests/-1/0"
	if r := request(t, mux, "GET", path, "", nil); r.Code != 401 || spy.user != "" {
		t.Fatal(r.Code)
	}
	r := request(t, mux, "GET", path, "", cookies)
	var view inventoryBody
	west, east := inventory.Chest{X: -1}, inventory.Chest{X: 1}
	if r.Code != 200 || r.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(r.Body.Bytes(), &view) != nil || view.Capacity != 20 || view.Slots == nil || spy.game != "g" || spy.user != "p" || spy.opened != west {
		t.Fatal(r.Body.String())
	}
	const move = "/api/games/g/actions/transfer"
	const deposit = `{"from":"bag","to":"-1,0","slot":0,"quantity":1,"expected":4,"itemId":"wood-id"}`
	if r := request(t, mux, "POST", move, deposit, nil); r.Code != 401 {
		t.Fatal(r.Code)
	}
	for _, body := range []string{
		`{"from":"bag","to":"-1,0","quantity":1,"expected":4,"itemId":"wood-id"}`,
		`{"from":"bag","to":"-1,0","slot":0,"quantity":5,"expected":4,"itemId":"wood-id"}`,
		`{"from":"bag","to":"bad","slot":0,"quantity":1,"expected":4,"itemId":"wood-id"}`,
	} {
		if r := request(t, mux, "POST", move, body, cookies); r.Code != 400 {
			t.Fatal(r.Code, body)
		}
	}
	if len(spy.moves) != 0 {
		t.Fatal("invalid transfer reached service")
	}
	spy.err = inventory.ErrSlotChanged
	if r := request(t, mux, "POST", move, deposit, cookies); r.Code != 409 || len(events.cells) != 0 {
		t.Fatal("rejected transfer published", r.Code)
	}
	spy.err = nil
	r = request(t, mux, "POST", move, deposit, cookies)
	var result transferResponse
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &result) != nil || result.Bag == nil || len(events.cells) != 1 || events.cells[0] != west {
		t.Fatal(r.Body.String(), events.cells)
	}
	m := spy.moves[len(spy.moves)-1]
	if m.From != nil || m.To == nil || *m.To != west || m.Slot != 0 || m.Quantity != 1 || m.Expected != 4 || m.ItemID != "wood-id" {
		t.Fatalf("%+v", m)
	}
	r = request(t, mux, "POST", move, `{"from":"-1,0","to":"1,0","slot":0,"quantity":1,"expected":1,"itemId":"wood-id"}`, cookies)
	var response map[string]any
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &response) != nil || len(response) != 0 || len(events.cells) != 3 || events.cells[1] != west || events.cells[2] != east {
		t.Fatal(r.Body.String(), events.cells)
	}
}
