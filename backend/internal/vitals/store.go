package vitals

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// One writer serializes checkpoints and disconnects. A reconnect during
// a save keeps the live entry until the write has completed.
func (s *Service) persist() {
	defer close(s.done)
	timer := time.NewTicker(15 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-s.stop:
			s.flush(true)
			return
		case <-s.wake:
			s.flush(false)
		case <-timer.C:
			s.flush(true)
		}
	}
}

func (s *Service) Close() { close(s.stop); <-s.done }

func (s *Service) flush(checkpoint bool) {
	s.mu.Lock()
	keys := make([]key, 0, len(s.players))
	for k, p := range s.players {
		if checkpoint || !p.loaded || p.client == nil {
			keys = append(keys, k)
		}
	}
	s.mu.Unlock()
	for _, k := range keys {
		s.mu.Lock()
		p := s.players[k]
		load, offline, state := !p.loaded, p.client == nil, p.State
		if offline && load {
			delete(s.players, k)
			s.mu.Unlock()
			continue
		}
		if offline && p.busy {
			s.mu.Unlock()
			continue
		}
		s.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		var err error
		if load {
			err = s.db.QueryRow(ctx, "SELECT state FROM player_vitals WHERE game_id=$1 AND player_id=$2", k.game, k.player).Scan(&state)
			if errors.Is(err, pgx.ErrNoRows) {
				state, err = Fresh(), nil
			}
		} else {
			_, err = s.db.Exec(ctx, `INSERT INTO player_vitals(game_id,player_id,state) VALUES($1,$2,$3)
 ON CONFLICT(game_id,player_id) DO UPDATE SET state=excluded.state`, k.game, k.player, state)
		}
		cancel()
		if err != nil {
			// The game or character may have been deleted during disconnect.
			var pgErr *pgconn.PgError
			if offline && errors.As(err, &pgErr) && pgErr.Code == "23503" {
				s.mu.Lock()
				if p.client == nil {
					delete(s.players, k)
				}
				s.mu.Unlock()
				continue
			}
			slog.Warn("player vitals storage", "err", err)
			continue
		}
		s.mu.Lock()
		if load {
			p.State = state
			p.loaded = true
			p.last = time.Now()
			p.send(k.game, "")
		}
		if offline && p.client == nil && !p.busy && p.State == state {
			delete(s.players, k)
		}
		s.mu.Unlock()
	}
}
