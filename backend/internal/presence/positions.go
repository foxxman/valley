package presence

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"game/backend/internal/realtime"
)

// Coordinates are world pixels, including fractional movement between tiles.
type Coordinates struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type positionKey struct {
	gameID, playerID string
}

type positionStore interface {
	load(context.Context, positionKey) (*Coordinates, error)
	save(context.Context, map[positionKey]Coordinates) error
}

// NewPersistent starts one writer. Call stop before closing the database pool
// to flush the last movements, even for sockets still open during shutdown.
func NewPersistent(hub *realtime.Hub, games Games, pool *pgxpool.Pool) (*Service, func()) {
	s := New(hub, games)
	s.loadHand = func(ctx context.Context, gameID, playerID string) (handState, error) {
		var state handState
		err := pool.QueryRow(ctx, `SELECT coalesce(i.slug,''),v.revision FROM inventory_versions v
 LEFT JOIN player_equipment e ON e.game_id=v.game_id AND e.player_id=v.player_id AND e.slot='main_hand'
 LEFT JOIN items i ON i.id=e.item_id WHERE v.game_id=$1 AND v.player_id=$2`, gameID, playerID).Scan(&state.MainHand, &state.HandVersion)
		if errors.Is(err, pgx.ErrNoRows) {
			err = nil
		}
		return state, err
	}
	stop := s.startWriter(postgresPositions{pool}, 5*time.Second)
	return s, stop
}

func (s *Service) startWriter(store positionStore, interval time.Duration) func() {
	s.positions = store
	s.pending = make(map[positionKey]Coordinates)
	s.wake = make(chan struct{}, 1)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				s.flush()
				return
			case <-ticker.C:
			case <-s.wake:
			}
			s.flush()
		}
	}()
	return func() {
		s.mu.Lock()
		s.stopping = true
		s.mu.Unlock()
		close(stop)
		<-done
	}
}

// record runs under s.mu. Coalesce position updates without queuing each frame.
func (s *Service) record(gameID, playerID string, p point) {
	if s.positions != nil {
		s.pending[positionKey{strings.ToLower(gameID), playerID}] = Coordinates{p.x, p.y}
	}
}

func (s *Service) flush() {
	s.mu.Lock()
	batch := maps.Clone(s.pending)
	s.mu.Unlock()
	if len(batch) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.positions.save(ctx, batch); err != nil {
		slog.Error("save player positions", "err", err)
		return // retain unsaved positions for retry
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, saved := range batch {
		// A later update may have arrived while PostgreSQL was writing.
		if s.pending[key] == saved {
			delete(s.pending, key)
		}
	}
}

// LastPosition includes unflushed movement during a quick page reload.
// Only Position (live players) may be used for interaction range checks.
func (s *Service) LastPosition(ctx context.Context, gameID, playerID string) (*Coordinates, error) {
	if _, err := s.games.Find(ctx, gameID); err != nil {
		return nil, err
	}
	key := positionKey{strings.ToLower(gameID), playerID}
	s.mu.Lock()
	pos, ok := s.pending[key]
	s.mu.Unlock()
	if ok {
		return &pos, nil
	}
	if s.positions == nil {
		return nil, nil
	}
	return s.positions.load(ctx, key)
}

type postgresPositions struct {
	pool *pgxpool.Pool
}

func (store postgresPositions) load(ctx context.Context, key positionKey) (*Coordinates, error) {
	var pos Coordinates
	err := store.pool.QueryRow(ctx, `
        SELECT x, y FROM player_positions WHERE game_id = $1 AND player_id = $2
    `, key.gameID, key.playerID).Scan(&pos.X, &pos.Y)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &pos, nil
}

func (store postgresPositions) save(ctx context.Context, batch map[positionKey]Coordinates) error {
	games, players := make([]string, 0, len(batch)), make([]string, 0, len(batch))
	xs, ys := make([]float64, 0, len(batch)), make([]float64, 0, len(batch))
	for key, pos := range batch {
		games = append(games, key.gameID)
		players = append(players, key.playerID)
		xs = append(xs, pos.X)
		ys = append(ys, pos.Y)
	}
	// Ignore deleted games/players so one stale socket cannot block the batch.
	_, err := store.pool.Exec(ctx, `
        INSERT INTO player_positions (game_id, player_id, x, y)
        SELECT g.id, p.id, v.x, v.y
        FROM unnest($1::text[], $2::text[], $3::float8[], $4::float8[]) AS v(game_id, player_id, x, y)
        JOIN games g ON g.id = v.game_id::uuid
        JOIN players p ON p.id = v.player_id::uuid
        ON CONFLICT (game_id, player_id) DO UPDATE SET x = EXCLUDED.x, y = EXCLUDED.y
    `, games, players, xs, ys)
	return err
}
