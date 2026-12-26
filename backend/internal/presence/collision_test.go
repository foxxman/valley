package presence

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestCommitReservesOnlyTheBlockingTile(t *testing.T) {
	s, fox, owl := newRoom(t)
	subscribe(t, s, fox, 16, 16)
	take(t, fox)
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		ok, err := s.CommitPassability(sampleGameID, 1, 0, true, func() error { close(started); <-release; return nil })
		if !ok && err == nil {
			err = errors.New("reservation failed")
		}
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("reservation timeout")
	}
	checkRejected := func(x float64) {
		t.Helper()
		env := pointMessage(x, 16)
		env.Payload, _ = json.Marshal(map[string]any{"x": x, "y": 16, "ack": 8})
		if err := s.position(context.Background(), fox, env); err != nil {
			t.Fatal(err)
		}
		msg := take(t, fox)
		var body correction
		if msg.Type != "positionCorrection" || json.Unmarshal(msg.Payload, &body) != nil || body.X != 16 || body.Y != 16 || body.Ack != 8 {
			t.Fatal(msg)
		}
		if px, py, _ := s.Position(sampleGameID, fox.PlayerID()); px != 16 || py != 16 {
			t.Fatal(px, py)
		}
	}
	checkRejected(25) // footprint overlaps before centre enters
	subscribe(t, s, owl, 48, 16)
	if msg := take(t, owl); msg.Type != "positionCorrection" {
		t.Fatal(msg)
	}
	take(t, owl)
	take(t, fox)
	if s.Occupied(sampleGameID, 1, 0) {
		t.Fatal("subscription entered reservation")
	}
	if err := s.position(context.Background(), owl, pointMessage(-16, 16)); err != nil {
		t.Fatal(err)
	}
	if msg := take(t, fox); msg.Type != "moved" {
		t.Fatal(msg)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	checkRejected(48)
	checkRejected(80) // already crossed before the correction arrived
	if ok, err := s.CommitPassability(sampleGameID, 1, 0, false, func() error { return nil }); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := s.position(context.Background(), fox, pointMessage(48, 16)); err != nil {
		t.Fatal(err)
	}
	if !s.Occupied(sampleGameID, 1, 0) {
		t.Fatal("door did not reopen")
	}
	if ok, err := s.CommitPassability(sampleGameID, 1, 0, true, func() error { t.Fatal("closed occupied door"); return nil }); ok || err != nil {
		t.Fatal(ok, err)
	}
}

func TestReservationRollsBackAndCleansUp(t *testing.T) {
	s, fox, _ := newRoom(t)
	subscribe(t, s, fox, 16, 16)
	take(t, fox)
	fail := errors.New("rollback")
	for _, tc := range []struct{ block, fail, want bool }{
		{true, true, false}, {true, false, true}, {false, true, true}, {false, false, false},
	} {
		ok, err := s.CommitPassability(sampleGameID, 1, 0, tc.block, func() error {
			if tc.fail {
				return fail
			}
			return nil
		})
		if ok == tc.fail || errors.Is(err, fail) != tc.fail {
			t.Fatal(tc, ok, err)
		}
		if s.blockedLocked(room(), point{x: 48, y: 16}) != tc.want {
			t.Fatal(tc)
		}
	}
	s.Disconnect(fox)
	if len(s.barriers) != 0 || len(s.committing) != 0 {
		t.Fatal("room leaked")
	}
}

func TestLastPlayerReconnectDuringCommit(t *testing.T) {
	s, fox, _ := newRoom(t)
	subscribe(t, s, fox, 16, 16)
	take(t, fox)
	replacement := s.hub.Add(fox.PlayerID(), fox.Login())
	ok, err := s.CommitPassability(sampleGameID, 1, 0, true, func() error {
		s.Disconnect(fox)
		subscribe(t, s, replacement, 48, 16)
		var corrected correction
		msg := take(t, replacement)
		if msg.Type != "positionCorrection" || json.Unmarshal(msg.Payload, &corrected) != nil || overlaps(corrected.X, corrected.Y, tile{1, 0}) {
			t.Fatal(msg)
		}
		return nil
	})
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	if s.Occupied(sampleGameID, 1, 0) {
		t.Fatal("reconnect over blocker")
	}
	s.Disconnect(replacement)
}

func TestCrossingBarrierSegment(t *testing.T) {
	for _, tc := range []struct {
		ax, ay, bx, by float64
		hit            bool
	}{
		{16, 16, 16, 16, true}, {-16, -16, 48, 48, true}, {16, -48, 16, 80, true},
		{-99999, 16, 99999, 16, true}, {-99999, 48, 99999, 48, false},
		{-16, -16, -16, 16, false}, {-16, -16, -9.5, -9.5, true}, {-16, -16, -9.7, -9.7, false},
	} {
		if got := crossesTile(&occupant{x: tc.ax, y: tc.ay}, point{x: tc.bx, y: tc.by}, tile{0, 0}); got != tc.hit {
			t.Fatal(tc, got)
		}
	}
}
