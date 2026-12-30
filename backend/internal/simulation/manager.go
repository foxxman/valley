// Package simulation owns one timeline per occupied game. Only its loop
// mutates terrain and actors. Presence and committed edits feed a mailbox.
package simulation

import (
	"context"
	"game/backend/internal/vitals"
	"log/slog"
	"maps"
	"strings"
	"sync"
	"time"

	"game/backend/internal/game"
	"game/backend/internal/mapstate"
	"game/backend/internal/realtime"
	"github.com/jackc/pgx/v5/pgxpool"
)

type clockStore interface {
	load(context.Context, string) (time.Duration, error)
	save(context.Context, string, time.Duration) error
}

type postgresClock struct{ pool *pgxpool.Pool }

func (c postgresClock) load(ctx context.Context, id string) (time.Duration, error) {
	var ms int64
	err := c.pool.QueryRow(ctx, "SELECT coalesce((SELECT elapsed_ms FROM simulation_clocks WHERE game_id=$1),0)", id).Scan(&ms)
	return time.Duration(ms) * time.Millisecond, err
}

func (c postgresClock) save(ctx context.Context, id string, elapsed time.Duration) error {
	_, err := c.pool.Exec(ctx, `INSERT INTO simulation_clocks(game_id,elapsed_ms) VALUES ($1,$2)
 ON CONFLICT(game_id) DO UPDATE SET elapsed_ms=greatest(simulation_clocks.elapsed_ms,excluded.elapsed_ms)`, id, elapsed.Milliseconds())
	return err
}

type terrainStore interface {
	Snapshot(context.Context, string, mapstate.Window) (mapstate.Snapshot, error)
}

type Manager struct {
	People  *People
	Vitals  *vitals.Service
	Door    doorHandler
	mu      sync.Mutex
	worlds  map[string]*session
	closed  bool
	terrain terrainStore
	clock   clockStore
	wg      sync.WaitGroup
}

func New(pool *pgxpool.Pool, cells terrainStore) *Manager {
	return &Manager{worlds: make(map[string]*session), terrain: cells, clock: postgresClock{pool}}
}

type change struct {
	cell   mapstate.Cell
	extra  []mapstate.Cell
	strike bool
}

type observer struct {
	client *realtime.Client
	point
	room string
}

type session struct {
	game           game.Game
	started, ended time.Time
	base           time.Duration
	clockReady     bool
	cancel         context.CancelFunc
	done           chan struct{}
	players        map[string]observer
	changes        []change
	reset          bool
	requests       []interaction
}

func (m *Manager) Join(g game.Game, c *realtime.Client, x, y float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	room := "game:" + g.ID
	g.ID = strings.ToLower(g.ID)
	s := m.worlds[g.ID]
	if s == nil || !s.ended.IsZero() {
		var prior chan struct{}
		if s != nil {
			prior = s.done
		}
		ctx, cancel := context.WithCancel(context.Background())
		s = &session{game: g, started: time.Now(), done: make(chan struct{}), cancel: cancel, players: make(map[string]observer)}
		m.worlds[g.ID] = s
		m.wg.Add(1)
		go m.run(ctx, s, prior)
	}
	if m.Vitals != nil {
		m.Vitals.Join(g.ID, c, x, y)
	}
	s.players[c.PlayerID()] = observer{c, point{x, y}, room}
}

// Elapsed uses the same active timeline as weather and NPCs. A negative
// value means the session has not loaded the previous checkpoint yet.
func (m *Manager) Elapsed(id string) time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.worlds[strings.ToLower(id)]; s != nil && s.clockReady {
		if !s.ended.IsZero() {
			return s.base + s.ended.Sub(s.started)
		}
		return s.base + time.Since(s.started)
	}
	return -1
}

func (m *Manager) Move(id string, c *realtime.Client, x, y float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.worlds[strings.ToLower(id)]; s != nil {
		p := s.players[c.PlayerID()]
		if p.client == c {
			if m.Vitals != nil {
				m.Vitals.Move(s.game.ID, c, x, y)
			}
			p.point = point{x, y}
			s.players[c.PlayerID()] = p
		}
	}
}

func (m *Manager) Leave(id string, c *realtime.Client) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.worlds[strings.ToLower(id)]; s != nil && s.players[c.PlayerID()].client == c {
		if m.Vitals != nil {
			m.Vitals.Leave(s.game.ID, c)
		}
		delete(s.players, c.PlayerID())
		if len(s.players) == 0 {
			s.stop()
		}
	}
}

func (s *session) stop() {
	if s.ended.IsZero() {
		s.ended = time.Now()
		s.cancel()
	}
}

func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	for _, s := range m.worlds {
		s.stop()
	}
	m.mu.Unlock()
	m.wg.Wait()
}

func (m *Manager) MapChanged(id string, cell mapstate.Cell, extra []mapstate.Cell, strike bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.worlds[strings.ToLower(id)]; s != nil && s.ended.IsZero() {
		if m.Vitals != nil {
			m.Vitals.Changed(s.game.ID, cell)
			for _, v := range extra {
				m.Vitals.Changed(s.game.ID, v)
			}
		}
		// Drop the cache rather than grow an unbounded backlog of journal edits.
		if len(s.changes) >= 256 {
			s.reset = true
			s.changes = nil
		}
		s.changes = append(s.changes, change{cell, extra, strike})
	}
}

func (m *Manager) run(ctx context.Context, s *session, prior chan struct{}) {
	defer m.wg.Done()
	id := s.game.ID
	defer func() {
		m.mu.Lock()
		if m.worlds[id] == s {
			delete(m.worlds, id)
		}
		close(s.done)
		m.mu.Unlock()
	}()
	// A rapid reconnect must see the preceding final checkpoint.
	if prior != nil {
		<-prior
	}
	var base time.Duration
	for {
		read, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		elapsed, err := m.clock.load(read, id)
		cancel()
		if err == nil {
			base = elapsed
			break
		}
		slog.Warn("simulation clock read", "game", id, "err", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
	m.mu.Lock()
	s.base = base
	s.clockReady = true
	m.mu.Unlock()
	stats := m.simulate(ctx, s, base)
	m.mu.Lock()
	elapsed := base + s.ended.Sub(s.started)
	m.mu.Unlock()
	for attempt := 0; attempt < 2; attempt++ {
		save, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		err := m.clock.save(save, id, elapsed)
		cancel()
		if err == nil {
			break
		}
		slog.Error("simulation clock save", "game", id, "err", err)
	}
	slog.Info("simulation unloaded", "game", id, "elapsed", elapsed, "peak_chunks", stats.chunks, "peak_npcs", stats.npcs, "slow_ticks", stats.slow)
}

type metrics struct{ chunks, npcs, slow int }

func (m *Manager) simulate(ctx context.Context, s *session, base time.Duration) metrics {
	w := newWorld(s.game)
	w.startPeople(ctx, m.People)
	if w.population != nil {
		defer w.population.close()
	}
	var stats metrics
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	checkpoint := time.NewTicker(30 * time.Second)
	defer checkpoint.Stop()
	saved := make(chan error, 1)
	saving := false
	loaded := make(chan windowResult, 1)
	var workers sync.WaitGroup
	defer workers.Wait()
	var ready *windowResult
	done := make(chan bool, 1)
	var pending doorAction
	var retry time.Duration
	busy := false
	defer func() {
		if busy && <-done && pending.open {
			w.doors[pending.at] = 0
		}
		// No actors remain in the unloaded game.
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		for t := range w.doors {
			kind := "wood-door-open"
			if w.grid.has(t, vertical) {
				kind = "wood-door-v-open"
			}
			m.Door(cleanup, s.game.ID, t.x, t.y, kind)
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return stats
		case result := <-loaded:
			ready = &result
		case err := <-saved:
			saving = false
			if err != nil && ctx.Err() == nil {
				slog.Warn("simulation checkpoint", "err", err)
			}
		case <-checkpoint.C:
			if !saving {
				saving = true
				elapsed := base + time.Since(s.started)
				workers.Add(1)
				go func() {
					defer workers.Done()
					write, cancel := context.WithTimeout(ctx, 3*time.Second)
					defer cancel()
					saved <- m.clock.save(write, s.game.ID, elapsed)
				}()
			}
		case <-ticker.C:
			start := time.Now()
			m.mu.Lock()
			players := maps.Clone(s.players)
			requests := s.requests
			s.requests = nil
			edits, reset := s.changes, s.reset
			s.changes, s.reset = nil, false
			m.mu.Unlock()
			if ctx.Err() != nil {
				return stats
			}
			now := base + start.Sub(s.started)
			if w.population != nil {
				w.population.drain(now)
				w.ripen(now)
				w.checkTalks(players, now)
				for _, req := range requests {
					w.interact(req, players, now)
				}
				w.encounters(now)
				w.announceTalks(players, now)
			}
			request := w.advance(now, players, edits, reset, ready)
			if m.Vitals != nil {
				for _, p := range players {
					t := p.tile()
					m.Vitals.Step(s.game.ID, p.client, p.X, p.Y, w.grid.swimming(t), w.grid[region(t)] != nil, start)
				}
			}
			if busy {
				select {
				case ok := <-done:
					busy = false
					retry = now + 150*time.Millisecond
					if ok && pending.open {
						w.doors[pending.at] = now + 500*time.Millisecond
					}
					if ok && !pending.open {
						delete(w.doors, pending.at)
					}
					if !ok {
						if pending.open {
							retry = now + time.Second
						} else {
							// A player holding this door must not stall other doorways.
							w.doors[pending.at] = now + time.Second
						}
					}
				default:
				}
			}
			if m.Door != nil && !busy && now >= retry {
				if a, ok := w.nextDoor(now); ok {
					pending, busy = a, true
					workers.Add(1)
					go func() {
						defer workers.Done()
						write, cancel := context.WithTimeout(ctx, time.Second)
						defer cancel()
						done <- m.Door(write, s.game.ID, a.at.x, a.at.y, a.kind)
					}()
				}
			}
			ready = nil
			if request != nil {
				workers.Add(1)
				go func() {
					defer workers.Done()
					read, cancel := context.WithTimeout(ctx, 4*time.Second)
					defer cancel()
					loaded <- loadWindow(read, m.terrain, s.game, *request)
				}()
			}
			stats.chunks = max(stats.chunks, len(w.grid))
			stats.npcs = max(stats.npcs, len(w.actors))
			if time.Since(start) > 50*time.Millisecond {
				stats.slow++
			}
		}
	}
}
