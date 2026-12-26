package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"game/backend/internal/db"
	"game/backend/internal/game"
	"game/backend/internal/gather"
	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"
	"game/backend/internal/player"
	"game/backend/internal/presence"
	"game/backend/internal/realtime"

	"github.com/coder/websocket"
)

// Exercise the actual transaction, HTTP response and both socket writers.
// Only authentication is stubbed. The room has a door with one hit remaining.
func TestMapSyncAcrossTwoPlayers(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	sessions := tokenSessions{byToken: map[string]player.Player{}}
	for _, token := range []string{"builder", "helper"} {
		var p player.Player
		err := pool.QueryRow(ctx, `INSERT INTO players(login,password_hash) VALUES('sync_'||substr(gen_random_uuid()::text,1,8),'test') RETURNING id::text,login`).Scan(&p.ID, &p.Login)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Exec(context.Background(), `DELETE FROM players WHERE id=$1`, p.ID)
		sessions.byToken[token] = p
	}
	owner := sessions.byToken["builder"].ID
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO games(name,owner_id,world_seed) VALUES('Sync',$1,1) RETURNING id::text`, owner).Scan(&id); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value)
 SELECT $1,x,y,'feature',CASE WHEN x=8 AND y=7 THEN 'wood-door' ELSE 'wood-wall' END
 FROM generate_series(7,10) x CROSS JOIN generate_series(7,9) y
 WHERE x IN (7,10) OR y IN (7,9)`, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO map_cells(game_id,x,y,layer,value) VALUES ($1,8,7,'durability','1')`, id); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO inventory_slots(game_id,player_id,slot_index,item_id,quantity)
 SELECT $1,$2,0,id,2 FROM items WHERE slug='roof-tile'`, id, owner); err != nil {
		t.Fatal(err)
	}

	hub, router := realtime.NewHub(), realtime.NewRouter()
	games := game.NewService(game.NewRepository(pool))
	world := presence.New(hub, games)
	world.Register(router)
	service := gather.NewService(pool, mapstate.NewRepository(pool), inventory.NewRepository(pool), games, world)
	mux := http.NewServeMux()
	RegisterRealtime(mux, sessions, hub, router, world.Disconnect)
	RegisterMap(mux, service, sessions, hub)
	server := httptest.NewServer(mux)
	defer server.Close()
	subscribe := func(token string) *websocket.Conn {
		conn := dial(t, ctx, server, token)
		writeText(t, ctx, conn, `{"type":"subscribe","room":"game:`+id+`","payload":{"x":272,"y":272}}`)
		if raw := readJSON(t, ctx, conn); !strings.Contains(raw, `"type":"snapshot"`) {
			t.Fatal(raw)
		}
		return conn
	}
	a := subscribe("builder")
	defer a.CloseNow()
	b := subscribe("helper")
	defer b.CloseNow()
	if raw := readJSON(t, ctx, a); !strings.Contains(raw, `"type":"joined"`) {
		t.Fatal(raw)
	}
	for index, step := range []struct {
		token, action, body string
		cells               int
		bagVersion          int64
	}{
		{"builder", "place", `{"x":8,"y":8,"slot":0,"kind":"roof-tile","roofPlan":"0,0;1,0"}`, 2, 1},
		{"helper", "strike", `{"x":8,"y":7,"kind":"wood-door"}`, 3, 1},
		{"builder", "loot", `{"x":8,"y":8}`, 1, 2},
	} {
		cookies := map[string]string{accessCookie: step.token}
		rec := request(t, mux, http.MethodPost, "/api/games/"+id+"/actions/"+step.action, step.body, cookies)
		var reply gatherBody
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &reply) != nil || reply.BagVersion != step.bagVersion || reply.Cell.Revision != int64(index+1) {
			t.Fatalf("%s: %d %s", step.action, rec.Code, rec.Body)
		}
		for _, conn := range []*websocket.Conn{a, b} {
			raw := readJSON(t, ctx, conn)
			var event struct {
				Type    string
				Payload struct {
					cellBody
					Cells []cellBody
				}
			}
			if json.Unmarshal([]byte(raw), &event) != nil || event.Type != "map" || event.Payload.Revision != reply.Cell.Revision || len(event.Payload.Cells)+1 != step.cells || strings.Contains(raw, "bagVersion") || strings.Contains(raw, "slots") {
				t.Fatal(raw)
			}
		}
	}
	rec := request(t, mux, http.MethodGet, "/api/games/"+id+"/map", "", map[string]string{accessCookie: "helper"})
	var snapshot mapBody
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &snapshot) != nil || snapshot.Revision != 3 {
		t.Fatal(rec.Body)
	}
	piles := 0
	for _, cell := range snapshot.Cells {
		if cell.Layers["roof"] != nil {
			t.Fatal("snapshot restored roof", cell)
		}
		if n := cell.Layers["rubble"]; n != nil {
			if *n != "1" || cell.X != 9 || cell.Y != 8 {
				t.Fatal("stale pile", cell)
			}
			piles++
		}
	}
	if piles != 1 {
		t.Fatal("remaining piles", piles)
	}
}
