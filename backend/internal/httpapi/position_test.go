package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"game/backend/internal/game"
	"game/backend/internal/player"
	"game/backend/internal/presence"
)

type storedPosition struct{}

func (storedPosition) LastPosition(_ context.Context, gameID, playerID string) (*presence.Coordinates, error) {
	if gameID != sampleGameID {
		return nil, game.ErrNotFound
	}
	if playerID != "fox" {
		return nil, nil
	}
	return &presence.Coordinates{X: -2.5, Y: 0}, nil
}

func TestPositionEndpoint(t *testing.T) {
	mux := http.NewServeMux()
	RegisterPosition(mux, storedPosition{}, tokenSessions{byToken: map[string]player.Player{
		"one": {ID: "fox"}, "two": {ID: "owl"},
	}})
	for _, tt := range []struct {
		token, game string
		status      int
		want        string
	}{
		{"", sampleGameID, 401, "unauthorized"},
		{"one", "invalid", 404, "game_not_found"},
		{"one", sampleGameID, 200, `{"x":-2.5,"y":0}`},
		{"two", sampleGameID, 200, "null"},
	} {
		req := httptest.NewRequest("GET", "/api/games/"+tt.game+"/position?playerId=fox", nil)
		req.AddCookie(&http.Cookie{Name: accessCookie, Value: tt.token})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != tt.status || !strings.Contains(w.Body.String(), tt.want) {
			t.Fatalf("token %q: got %d %s, want %d %s", tt.token, w.Code, w.Body.String(), tt.status, tt.want)
		}
		if tt.status == 200 && w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("resume position may be cached")
		}
	}
}
