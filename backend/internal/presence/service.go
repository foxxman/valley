package presence

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strings"
	"sync"

	"game/backend/internal/game"
	"game/backend/internal/realtime"
)

const roomPrefix = "game:"

var (
	ErrInvalidMessage = errors.New("invalid message")
	ErrNotInRoom      = errors.New("not in room")
)

// Games is the lookup the presence bus needs before letting someone into a world.
type Games interface {
	Find(ctx context.Context, id string) (game.Game, error)
}

type occupant struct {
	hand   handState
	client *realtime.Client
	x      float64
	y      float64
	color  int
}

// Service tracks who is inside a game and forwards their positions.
// Active occupants and durable resume points are separate.
type Service struct {
	simulation Simulation
	// Serialize equipment notifications with reading and publishing join snapshots.
	// Position updates never wait for a database read.
	handSync   sync.RWMutex
	loadHand   func(context.Context, string, string) (handState, error)
	hub        *realtime.Hub
	games      Games
	mu         sync.Mutex
	occupants  map[string]map[string]*occupant
	barriers   map[string]map[tile]*barrier
	committing map[string]int
	positions  positionStore
	pending    map[positionKey]Coordinates
	wake       chan struct{}
	stopping   bool
}

func New(hub *realtime.Hub, games Games) *Service {
	return &Service{
		hub:        hub,
		games:      games,
		occupants:  map[string]map[string]*occupant{},
		barriers:   map[string]map[tile]*barrier{},
		committing: map[string]int{},
	}
}

// Simulation receives ordered changes under the presence lock. Callbacks must
// only enqueue data, never wait for storage or call back into presence.
type Simulation interface {
	Join(game.Game, *realtime.Client, float64, float64)
	Move(string, *realtime.Client, float64, float64)
	Leave(string, *realtime.Client)
}

func (s *Service) SetSimulation(sim Simulation) { s.simulation = sim }

func (s *Service) Register(router *realtime.Router) {
	router.Handle("subscribe", s.subscribe)
	router.Handle("position", s.position)
}

// Room is the presence channel for one game.
func Room(gameID string) string {
	return roomPrefix + gameID
}

// Position returns the last known pixel position of a player standing in the game.
// Coordinates live in memory and disappear when the connection closes.
func (s *Service) Position(gameID, playerID string) (x, y float64, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.occupants[Room(gameID)][playerID]
	if current == nil {
		return 0, 0, false
	}
	return current.x, current.y, true
}

func (s *Service) subscribe(ctx context.Context, client *realtime.Client, env realtime.Envelope) error {
	gameID, err := gameID(env.Room)
	if err != nil {
		return s.fail(client, err)
	}
	g, err := s.games.Find(ctx, gameID)
	if err != nil {
		return s.fail(client, err)
	}
	point, err := decodePoint(env.Payload)
	if err != nil {
		return s.fail(client, err)
	}
	s.handSync.RLock()
	defer s.handSync.RUnlock()
	var hand handState
	if s.loadHand != nil {
		hand, err = s.loadHand(ctx, gameID, client.PlayerID())
		if err != nil {
			return err
		}
	}
	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		return nil
	}
	requested := point
	point, ok := s.admissionPointLocked(env.Room, client.PlayerID(), point)
	if !ok {
		s.mu.Unlock()
		return s.fail(client, ErrInvalidMessage)
	}
	if old := s.occupants[env.Room][client.PlayerID()]; old != nil && old.hand.HandVersion > hand.HandVersion {
		hand = old.hand
	}
	others, color, fresh := s.admit(client, env.Room, point)
	s.occupants[env.Room][client.PlayerID()].hand = hand
	s.record(gameID, client.PlayerID(), point)
	if s.simulation != nil {
		g.ID = gameID
		s.simulation.Join(g, client, point.x, point.y)
	}
	s.mu.Unlock()

	if point != requested {
		s.send(client, "positionCorrection", env.Room, correction{X: point.x, Y: point.y})
	}
	s.send(client, "snapshot", env.Room, snapshotBody{Players: others, Color: color})
	kind := "moved"
	if fresh {
		kind = "joined"
	}
	s.publish(env.Room, kind, playerBody{
		handState: hand,
		PlayerID:  client.PlayerID(),
		Login:     client.Login(),
		X:         point.x,
		Y:         point.y,
		Color:     color,
	}, client)
	return nil
}

func (s *Service) position(_ context.Context, client *realtime.Client, env realtime.Envelope) error {
	gameID, err := gameID(env.Room)
	if err != nil {
		return s.fail(client, err)
	}
	point, err := decodePoint(env.Payload)
	if err != nil {
		return s.fail(client, err)
	}
	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		return nil
	}
	current := s.occupants[env.Room][client.PlayerID()]
	if current == nil || current.client != client {
		s.mu.Unlock()
		return s.fail(client, ErrNotInRoom)
	}
	if s.crossesBarrierLocked(env.Room, current, point) {
		safe := correction{X: current.x, Y: current.y, Ack: point.ack}
		s.mu.Unlock()
		s.send(client, "positionCorrection", env.Room, safe)
		return nil
	}
	current.x = point.x
	current.y = point.y
	if s.simulation != nil {
		s.simulation.Move(gameID, client, point.x, point.y)
	}
	s.record(gameID, client.PlayerID(), point)
	body := playerBody{
		handState: current.hand,
		PlayerID:  client.PlayerID(),
		Login:     client.Login(),
		X:         point.x,
		Y:         point.y,
		Color:     current.color,
	}
	s.mu.Unlock()

	if point.ack != 0 {
		s.send(client, "positionAck", env.Room, point.ack)
	}
	s.publish(env.Room, "moved", body, client)
	return nil
}

// Disconnect drops the connection from every game and tells the others.
func (s *Service) Disconnect(client *realtime.Client) {
	s.mu.Lock()
	rooms := make([]string, 0, 1)
	for room, occupants := range s.occupants {
		current := occupants[client.PlayerID()]
		if current == nil || current.client != client {
			continue
		}
		delete(occupants, client.PlayerID())
		if s.simulation != nil {
			s.simulation.Leave(strings.TrimPrefix(room, roomPrefix), client)
		}
		if len(occupants) == 0 {
			delete(s.occupants, room)
			if s.committing[room] == 0 {
				delete(s.barriers, room)
			}
		}
		rooms = append(rooms, room)
	}
	s.mu.Unlock()

	if len(rooms) > 0 && s.wake != nil {
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
	client.LeaveAll()
	for _, room := range rooms {
		s.publish(room, "left", map[string]string{"playerId": client.PlayerID()}, nil)
	}
}

func (s *Service) admit(client *realtime.Client, room string, point point) ([]playerBody, int, bool) {
	occupants := s.occupants[room]
	if occupants == nil {
		occupants = map[string]*occupant{}
		s.occupants[room] = occupants
	}
	previous := occupants[client.PlayerID()]
	fresh := previous == nil
	if previous != nil && previous.client != client {
		previous.client.Leave(room)
		s.send(previous.client, "error", "", map[string]string{"code": "replaced"})
	}
	color := pickColor(colorsInUse(occupants, client.PlayerID()))
	if previous != nil && previous.client == client {
		color = previous.color
	}
	client.Join(room)
	occupants[client.PlayerID()] = &occupant{client: client, x: point.x, y: point.y, color: color}

	others := make([]playerBody, 0, len(occupants))
	for id, item := range occupants {
		if id == client.PlayerID() {
			continue
		}
		others = append(others, playerBody{
			handState: item.hand,
			PlayerID:  id,
			Login:     item.client.Login(),
			X:         item.x,
			Y:         item.y,
			Color:     item.color,
		})
	}
	return others, color, fresh
}

func colorsInUse(occupants map[string]*occupant, except string) map[int]struct{} {
	used := make(map[int]struct{}, len(occupants))
	for id, item := range occupants {
		if id == except || item.color == 0 {
			continue
		}
		used[item.color] = struct{}{}
	}
	return used
}

func (s *Service) fail(client *realtime.Client, err error) error {
	code := "invalid_message"
	if errors.Is(err, ErrNotInRoom) {
		code = "not_in_room"
	}
	if errors.Is(err, game.ErrNotFound) {
		code = "game_not_found"
	}
	s.send(client, "error", "", map[string]string{"code": code})
	return nil
}

func (s *Service) publish(room, typ string, payload any, except *realtime.Client) {
	env, err := realtime.NewEnvelope(typ, room, payload)
	if err != nil {
		return
	}
	s.hub.Publish(room, env, except)
}

func (s *Service) send(client *realtime.Client, typ, room string, payload any) {
	env, err := realtime.NewEnvelope(typ, room, payload)
	if err != nil {
		return
	}
	client.Send(env)
}

type playerBody struct {
	handState
	PlayerID string  `json:"playerId"`
	Login    string  `json:"login"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Color    int     `json:"color"`
}

type snapshotBody struct {
	Players []playerBody `json:"players"`
	Color   int          `json:"color"`
}

type point struct {
	ack uint32
	x   float64
	y   float64
}

func gameID(room string) (string, error) {
	id, ok := strings.CutPrefix(room, roomPrefix)
	if !ok || !game.ValidID(id) {
		return "", ErrInvalidMessage
	}
	return id, nil
}

func decodePoint(raw json.RawMessage) (point, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return point{}, ErrInvalidMessage
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var body struct {
		Ack uint32   `json:"ack,omitempty"`
		X   *float64 `json:"x"`
		Y   *float64 `json:"y"`
	}
	if err := decoder.Decode(&body); err != nil {
		return point{}, ErrInvalidMessage
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return point{}, ErrInvalidMessage
	}
	if body.X == nil || body.Y == nil || !validCoord(*body.X) || !validCoord(*body.Y) {
		return point{}, ErrInvalidMessage
	}
	return point{x: *body.X, y: *body.Y, ack: body.Ack}, nil
}

func validCoord(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && math.Abs(value) <= 1e7
}

// Occupied checks live player centres, not disconnected players' resume points.
func (s *Service) Occupied(gameID string, x, y int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.occupiedLocked(Room(gameID), tile{x, y})
}

type handState struct {
	MainHand    string `json:"mainHand"`
	HandVersion int64  `json:"handVersion"`
}

func (s *Service) Equipment(gameID, playerID, slug string, version int64) {
	s.handSync.Lock()
	defer s.handSync.Unlock()
	room := Room(gameID)
	s.mu.Lock()
	current := s.occupants[room][playerID]
	if current == nil || current.hand.HandVersion >= version {
		s.mu.Unlock()
		return
	}
	hand := handState{slug, version}
	current.hand = hand
	s.mu.Unlock()
	s.publish(room, "equipment", struct {
		PlayerID string `json:"playerId"`
		handState
	}{playerID, hand}, nil)
}
