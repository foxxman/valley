package presence

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"game/backend/internal/db"
	"game/backend/internal/game"
	"game/backend/internal/realtime"
)

type testStore struct {
	batches chan map[positionKey]Coordinates
	results chan error
}

func (store testStore) load(context.Context, positionKey) (*Coordinates, error) {
	return nil, nil
}

func (store testStore) save(ctx context.Context, batch map[positionKey]Coordinates) error {
	store.batches <- batch
	select {
	case err := <-store.results:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (store testStore) next(t *testing.T, player string, want Coordinates) {
	t.Helper()
	select {
	case batch := <-store.batches:
		if len(batch) != 1 || batch[positionKey{sampleGameID, player}] != want {
			t.Fatalf("batch %v, want %v", batch, want)
		}
	case <-time.After(time.Second):
		t.Fatal("positions not flushed")
	}
}

func TestPositionsPeriodicAndShutdown(t *testing.T) {
	s, fox, _ := newRoom(t)
	store := testStore{make(chan map[positionKey]Coordinates, 4), make(chan error, 4)}
	stop := s.startWriter(store, 5*time.Millisecond)
	defer stop()
	defer close(store.results)
	subscribe(t, s, fox, 1, 2)
	store.next(t, fox.PlayerID(), Coordinates{1, 2})

	// Move during a write. The older batch must not discard the newer coordinates.
	if err := s.position(context.Background(), fox, pointMessage(-3.25, 4)); err != nil {
		t.Fatal(err)
	}
	store.results <- nil
	store.next(t, fox.PlayerID(), Coordinates{-3.25, 4})
	store.results <- errors.New("temporary save failure")
	store.next(t, fox.PlayerID(), Coordinates{-3.25, 4})
}

func TestPositionsDisconnectAndReconnect(t *testing.T) {
	s, fox, _ := newRoom(t)
	store := testStore{make(chan map[positionKey]Coordinates, 4), make(chan error, 4)}
	stop := s.startWriter(store, time.Hour)
	defer stop()
	defer close(store.results)
	subscribe(t, s, fox, 1, 2)
	if err := s.position(context.Background(), fox, pointMessage(7, 9)); err != nil {
		t.Fatal(err)
	}
	s.Disconnect(fox)
	store.next(t, fox.PlayerID(), Coordinates{7, 9})
	if _, _, ok := s.Position(sampleGameID, fox.PlayerID()); ok {
		t.Fatal("disconnected player remains live")
	}
	p, err := s.LastPosition(context.Background(), sampleGameID, fox.PlayerID())
	if err != nil || p == nil || *p != (Coordinates{7, 9}) {
		t.Fatalf("reconnect during write: %+v, %v", p, err)
	}
	store.results <- nil
}

func TestPositionsPostgresRestart(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Keep schema migrations isolated from the other packages running in parallel.
	admin, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("positions_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	var playerID string
	if err := pool.QueryRow(ctx, `INSERT INTO players(login,password_hash) VALUES ('fox','test') RETURNING id::text`).Scan(&playerID); err != nil {
		t.Fatal(err)
	}
	games := game.NewService(game.NewRepository(pool))
	first, err := games.Create(ctx, playerID, "First", nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := games.Create(ctx, playerID, "Second", nil)
	if err != nil {
		t.Fatal(err)
	}
	hub := realtime.NewHub()
	fox := hub.Add(playerID, "fox")
	for _, want := range []Coordinates{{1, 2}, {-0.75, 3.5}} {
		s, stop := NewPersistent(hub, games, pool)
		env := pointMessage(want.X, want.Y)
		env.Room = Room(first.ID)
		err := s.subscribe(ctx, fox, env)
		stop() // final flush even with an active socket
		if err != nil {
			t.Fatal(err)
		}
		fresh, done := NewPersistent(hub, games, pool)
		got, err := fresh.LastPosition(ctx, first.ID, playerID)
		if err != nil || got == nil || *got != want {
			done()
			t.Fatalf("after restart: got %+v, %v, want %v", got, err, want)
		}
		for _, pair := range []positionKey{{first.ID, sampleGameID}, {second.ID, playerID}} {
			pos, err := fresh.LastPosition(ctx, pair.gameID, pair.playerID)
			if err != nil || pos != nil {
				done()
				t.Fatalf("position leak for %v: %+v, %v", pair, pos, err)
			}
		}
		done()
	}
}
