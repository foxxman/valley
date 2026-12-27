package vitals

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"time"

	"game/backend/internal/mapstate"
	"game/backend/internal/realtime"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrTired = errors.New("player needs rest")

type key struct{ game, player string }

type live struct {
	State
	Rest                       Rest
	client                     *realtime.Client
	loaded, busy, water, ready bool
	x, y, travel               float64
	last, sent                 time.Time
	edits                      uint64
}

type Service struct {
	mu               sync.Mutex
	db               *pgxpool.Pool
	players          map[key]*live
	seats            map[seat]string
	wake, stop, done chan struct{}
}

func New(db *pgxpool.Pool, router *realtime.Router) *Service {
	s := &Service{db: db, seats: map[seat]string{}, players: map[key]*live{}, wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	router.Handle("rest", s.command)
	go s.persist()
	return s
}

func (s *Service) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Share poses only. The physiological snapshot stays private.
func pose(game, player string, r Rest) realtime.Envelope {
	env, _ := realtime.NewEnvelope("rest_pose", "game:"+game, struct {
		Player string `json:"playerId"`
		Rest
	}{player, r})
	return env
}

func (s *Service) changeRest(game string, p *live, r Rest) {
	if p.Rest.Kind == r.Kind {
		return
	}
	p.Rest = r
	env := pose(game, p.client.PlayerID(), r)
	for k, other := range s.players {
		if k.game == game && other != p && other.client != nil {
			other.client.Send(env)
		}
	}
}

func (s *Service) Join(game string, c *realtime.Client, x, y float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := key{game, c.PlayerID()}
	p := s.players[k]
	if p == nil {
		p = &live{}
		s.players[k] = p
	}
	p.client, p.x, p.y, p.last = c, x, y, time.Now()
	p.ready, p.travel = false, 0
	s.changeRest(game, p, Rest{})
	for id, other := range s.players {
		if id.game == game && other.Rest.Kind != "" {
			c.Send(pose(game, id.player, other.Rest))
		}
	}
	p.sent = time.Time{}
	s.notify()
}

func (s *Service) Leave(game string, c *realtime.Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.players[key{game, c.PlayerID()}]; p != nil && p.client == c {
		s.changeRest(game, p, Rest{})
		p.client = nil
		s.notify()
	}
}

func (s *Service) Move(game string, c *realtime.Client, x, y float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.players[key{game, c.PlayerID()}]; p != nil && p.client == c && (p.x != x || p.y != y) {
		p.travel += math.Hypot(x-p.x, y-p.y)
		if math.Floor(x/32) != math.Floor(p.x/32) || math.Floor(y/32) != math.Floor(p.y/32) {
			p.ready = false
		}
		p.x, p.y = x, y
		s.changeRest(game, p, Rest{})
	}
}

func (p *live) send(game, msg string) {
	if p.client == nil || !p.loaded {
		return
	}
	eta := 0
	if rule, ok := rules[p.Rest.Kind]; ok {
		eta = int(math.Ceil(max(0, p.Fatigue-rule.limit) / p.Rest.speed()))
	}
	env, _ := realtime.NewEnvelope("vitals", "game:"+game, struct {
		State
		Rest    Rest    `json:"rest"`
		Max     float64 `json:"max"`
		Seconds int     `json:"seconds"`
		Error   string  `json:"error,omitempty"`
	}{p.State, p.Rest, p.Capacity(), eta, msg})
	p.client.Send(env)
}

// Sample accepted movement and water from the simulation's loaded terrain.
func (s *Service) Step(game string, c *realtime.Client, x, y float64, water, known bool, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.players[key{game, c.PlayerID()}]
	if p == nil || p.client != c || !p.loaded {
		return
	}
	if p.x == x && p.y == y {
		p.water, p.ready = water, known
	}
	dt := now.Sub(p.last).Seconds()
	if dt < .25 {
		return
	}
	p.last = now
	running := p.travel/dt > 195
	for left := dt; left > 0; left -= .25 {
		p.Advance(min(.25, left), &p.Rest, p.travel > 0, running, p.water)
	}
	p.travel = 0
	if now.Sub(p.sent) >= 500*time.Millisecond {
		p.send(game, "")
		p.sent = now
	}
}

func (s *Service) Changed(game string, cell mapstate.Cell) {
	_, feature := cell.Layers[mapstate.LayerFeature]
	if !feature && cell.Layers[mapstate.LayerRubble] == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.seats, seat{game, cell.X, cell.Y})
	for k, p := range s.players {
		if k.game != game || math.Abs(float64(cell.X)-math.Floor(p.x/32))+math.Abs(float64(cell.Y)-math.Floor(p.y/32)) > 1 {
			continue
		}
		p.edits++
		if p.Rest.Kind != "" && p.Rest.X == cell.X && p.Rest.Y == cell.Y {
			s.changeRest(game, p, Rest{})
			p.send(game, "Место отдыха недоступно")
		}
	}
}

func (p *live) near(r Rest) bool {
	dx, dy := float64(r.X)-math.Floor(p.x/32), float64(r.Y)-math.Floor(p.y/32)
	return math.Abs(dx)+math.Abs(dy) == 1
}

func (s *Service) command(ctx context.Context, c *realtime.Client, e realtime.Envelope) error {
	game := strings.ToLower(strings.TrimPrefix(e.Room, "game:"))
	var req struct {
		Kind string
		X, Y int
	}
	if json.Unmarshal(e.Payload, &req) != nil {
		return nil
	}
	r := Rest{Kind: req.Kind, X: req.X, Y: req.Y}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.players[key{game, c.PlayerID()}]
	if p == nil || p.client != c || !p.loaded {
		return nil
	}
	fail := func() error { p.send(game, "Здесь нельзя отдыхать"); return nil }
	if r.Kind == "wake" {
		s.changeRest(game, p, Rest{})
		p.send(game, "")
		return nil
	}
	if _, ok := rules[r.Kind]; !ok || p.busy || p.Rest.Kind != "" || !p.ready || p.water {
		return fail()
	}
	if r.Kind == "sleep" || r.Kind == "sit" {
		r.X, r.Y = int(math.Floor(p.x/32)), int(math.Floor(p.y/32))
	} else {
		if !p.near(r) {
			return fail()
		}
		version := p.edits
		s.mu.Unlock()
		kind, comfort, err := mapstate.RestSite(ctx, s.db, game, r.X, r.Y)
		allowed := true
		if err == nil && mapstate.Bed(kind) {
			err = s.db.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM bed_access WHERE game_id=$1 AND x=$2 AND y=$3 AND (occupant IS NOT NULL OR (NOT public AND owner_id<>$4)))`, game, r.X, r.Y, c.PlayerID()).Scan(&allowed)
		}
		s.mu.Lock()
		if p.client != c {
			return nil
		}
		if !allowed || s.seats[seat{game, r.X, r.Y}] != "" {
			p.send(game, "Место занято или закреплено")
			return nil
		}
		if err != nil || p.Rest.Kind != "" || version != p.edits || kind != r.Kind || !p.near(r) || p.busy || !p.ready || p.water {
			return fail()
		}
		for k, other := range s.players {
			if k.game == game && other.Rest.Kind == kind && other.Rest.X == r.X && other.Rest.Y == r.Y {
				p.send(game, "Место занято")
				return nil
			}
		}
		r.Comfort = comfort
	}
	r.Start = p.Fatigue
	p.travel = 0
	s.changeRest(game, p, r)
	p.send(game, "")
	return nil
}

// Reserve one action per player. Failed transactions release it without debit.
func (s *Service) Begin(game, player string, cost, fatigue float64) (func(bool), error) {
	if s == nil {
		return func(bool) {}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.players[key{strings.ToLower(game), player}]
	if p == nil || !p.loaded || p.client == nil || p.busy || p.Rest.Kind != "" || p.Stamina < cost || (cost >= 2 && p.Fatigue >= 100) {
		return nil, ErrTired
	}
	p.busy = true
	return func(ok bool) {
		s.mu.Lock()
		defer s.mu.Unlock()
		p.busy = false
		if ok {
			p.Effort(cost, fatigue)
			p.send(game, "")
		}
		if p.client == nil {
			s.notify()
		}
	}, nil
}

// Reserve an item for an approaching NPC under the same lock as player rest.
type seat struct {
	game string
	x, y int
}

func (s *Service) Reserve(game, id string, x, y int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := seat{game, x, y}
	if v := s.seats[k]; v != "" && v != id {
		return false
	}
	for key, p := range s.players {
		if key.game == game && p.Rest.Kind != "" && p.Rest.X == x && p.Rest.Y == y {
			return false
		}
	}
	s.seats[k] = id
	return true
}
func (s *Service) Release(game, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.seats {
		if k.game == game && v == id {
			delete(s.seats, k)
		}
	}
}

func (s *Service) Feed(game, player string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.players[key{strings.ToLower(game), player}]; p != nil {
		p.Food = min(100, p.Food+25)
	}
}
