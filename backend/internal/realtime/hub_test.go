package realtime

import (
	"context"
	"testing"
	"time"
)

func TestHubDeliversToRoom(t *testing.T) {
	hub := NewHub()
	fox := hub.Add("fox", "fox")
	owl := hub.Add("owl", "owl")
	fox.Join("game:1")
	owl.Join("game:1")

	env, err := NewEnvelope("ping", "game:1", map[string]int{"n": 1})
	if err != nil {
		t.Fatal(err)
	}
	hub.Publish("game:1", env, fox)

	select {
	case got := <-owl.Events():
		if got.Type != "ping" || got.Room != "game:1" {
			t.Fatalf("got %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("owl got nothing")
	}
	select {
	case got := <-fox.Events():
		t.Fatalf("sender received %+v", got)
	default:
	}

	owl.Leave("game:1")
	hub.Publish("game:1", env, nil)
	select {
	case got := <-owl.Events():
		t.Fatalf("left member received %+v", got)
	default:
	}
}

func TestRouterUnknownType(t *testing.T) {
	router := NewRouter()
	err := router.Dispatch(context.Background(), NewHub().Add("fox", "fox"), Envelope{Type: "nope"})
	if err != ErrUnknownType {
		t.Fatalf("err %v", err)
	}
}

func TestMovementBackpressureReservesReliableSpace(t *testing.T) {
	c := NewHub().Add("observer", "observer")
	move := func(id string, x int) Envelope {
		env, err := NewEnvelope("moved", "game:g", map[string]any{"playerId": id, "x": x})
		if err != nil {
			t.Fatal(err)
		}
		return env
	}
	for i := 0; i < cap(c.events)/2; i++ {
		c.Send(move("a", i))
	}
	c.Send(move("a", 90))
	c.Send(move("b", 91))
	c.Send(move("a", 92))
	c.Send(Envelope{Type: "map"})
	left := move("b", 0)
	left.Type = "left"
	c.Send(left)
	var gotMap, gotLeft bool
	var last string
	for len(c.Events()) > 0 {
		env := <-c.Events()
		c.refillMoves()
		switch env.Type {
		case "map":
			gotMap = true
		case "left":
			gotLeft = true
		case "moved":
			if string(env.Payload) == string(move("b", 91).Payload) {
				t.Fatal("replayed a departed player")
			}
			last = string(env.Payload)
		}
	}
	if !gotMap || !gotLeft || last != string(move("a", 92).Payload) {
		t.Fatal(gotMap, gotLeft, last)
	}
}

func TestReliableOverflowRequestsReconnect(t *testing.T) {
	c := NewHub().Add("observer", "observer")
	for i := 0; i < cap(c.events); i++ {
		c.Send(Envelope{Type: "map"})
	}
	c.Send(Envelope{Type: "chest"})
	select {
	case <-c.overflow:
	default:
		t.Fatal("lost update without reconnect")
	}
	c.Send(Envelope{Type: "map"})
	c.closeSend()
}

func TestSlowClientKeepsLastNPCViewWithoutCrowdingMap(t *testing.T) {
	c := NewHub().Add("a", "a")
	for range cap(c.events) / 2 {
		c.Send(Envelope{Type: "map"})
	}
	for i := range 100 {
		env, _ := NewEnvelope("npc_snapshot", "game:1", i)
		c.Send(env)
	}
	c.Send(Envelope{Type: "map"})
	if len(c.moves) != 1 || len(c.events) != cap(c.events)/2+1 {
		t.Fatal("snapshot backlog")
	}
	for len(c.events) > 0 {
		<-c.Events()
	}
	c.refillMoves()
	if got := <-c.Events(); string(got.Payload) != "99" {
		t.Fatal(got)
	}
}
