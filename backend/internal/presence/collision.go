package presence

import "math"

type tile struct{ x, y int }

func overlaps(px, py float64, at tile) bool {
	return math.Abs(px/32-(float64(at.x)+0.5)) <= 0.8 && math.Abs(py/32-(float64(at.y)+0.5)) <= 0.8
}

func (s *Service) occupiedLocked(room string, at tile) bool {
	for _, p := range s.occupants[room] {
		if overlaps(p.x, p.y, at) {
			return true
		}
	}
	return false
}

// CommitPassability closes the interval between the final occupancy check
// and durable placement. Reserve only this tile under the position mutex,
// then release the mutex before talking to PostgreSQL. A successful blocker
// outlives the transaction to reject positions sent before the map event.
// The caller already holds the DB cell lock. A newer edit may supersede
// this one immediately after commit, so cleanup checks the token.
func (s *Service) CommitPassability(gameID string, x, y int, blocking bool, commit func() error) (bool, error) {
	room, at := Room(gameID), tile{x, y}
	s.mu.Lock()
	if blocking && s.occupiedLocked(room, at) {
		s.mu.Unlock()
		return false, nil
	}
	cells := s.barriers[room]
	if cells == nil {
		cells = make(map[tile]*barrier)
		s.barriers[room] = cells
	}
	prev := cells[at]
	token := &barrier{closed: blocking || prev != nil && prev.closed}
	cells[at] = token
	s.committing[room]++
	s.mu.Unlock()

	err := commit()
	s.mu.Lock()
	if cells[at] == token {
		if err != nil && prev != nil && prev.closed {
			cells[at] = prev
		} else if err != nil || !blocking {
			delete(cells, at)
		}
	}
	s.committing[room]--
	if s.committing[room] == 0 {
		delete(s.committing, room)
		if len(s.occupants[room]) == 0 {
			delete(s.barriers, room)
		}
	}
	s.mu.Unlock()
	return err == nil, err
}

type barrier struct{ closed bool }

func (s *Service) blockedLocked(room string, p point) bool {
	return s.crossesBarrierLocked(room, &occupant{x: p.x, y: p.y}, p)
}

type correction struct {
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	Ack uint32  `json:"ack,omitempty"`
}

// Reconnect may arrive between reserving a tile and the associated map
// event. Use the previous live position where possible. Otherwise choose
// a clear centre and let the client check terrain against its snapshot.
func (s *Service) admissionPointLocked(room, player string, p point) (point, bool) {
	if !s.blockedLocked(room, p) {
		return p, true
	}
	if previous := s.occupants[room][player]; previous != nil {
		return point{x: previous.x, y: previous.y}, true
	}
	cx, cy := math.Floor(p.x/32), math.Floor(p.y/32)
	for radius := 0; radius <= 64; radius++ {
		for dx := -radius; dx <= radius; dx++ {
			dy := radius - max(dx, -dx)
			for _, offset := range []int{dy, -dy} {
				candidate := point{x: (cx + float64(dx) + 0.5) * 32, y: (cy + float64(offset) + 0.5) * 32}
				if validCoord(candidate.x) && validCoord(candidate.y) && !s.blockedLocked(room, candidate) {
					return candidate, true
				}
			}
		}
	}
	return point{}, false
}

// Intersect the movement segment with the tile expanded by the player's
// half width. A delayed message may have crossed a closing door entirely.
func crossesTile(from *occupant, to point, at tile) bool {
	start, end := 0.0, 1.0
	intersects := func(a, b float64, cell int) bool {
		pos := a/32 - (float64(cell) + 0.5)
		delta := (b - a) / 32
		if delta == 0 {
			return math.Abs(pos) <= 0.8
		}
		t1, t2 := (-0.8-pos)/delta, (0.8-pos)/delta
		start = max(start, min(t1, t2))
		end = min(end, max(t1, t2))
		return start <= end
	}
	return intersects(from.x, to.x, at.x) && intersects(from.y, to.y, at.y)
}

func (s *Service) crossesBarrierLocked(room string, from *occupant, to point) bool {
	cells := s.barriers[room]
	if len(cells) == 0 {
		return false
	}
	left, right := int(math.Floor(min(from.x, to.x)/32))-1, int(math.Floor(max(from.x, to.x)/32))+1
	top, bottom := int(math.Floor(min(from.y, to.y)/32))-1, int(math.Floor(max(from.y, to.y)/32))+1
	// For short steps look up only nearby cells. A long jump must not
	// require a scan of all the empty space between the endpoints.
	if int64(right-left+1)*int64(bottom-top+1) > int64(len(cells)) {
		for at, b := range cells {
			if b.closed && crossesTile(from, to, at) {
				return true
			}
		}
		return false
	}
	for x := left; x <= right; x++ {
		for y := top; y <= bottom; y++ {
			at := tile{x, y}
			if b := cells[at]; b != nil && b.closed && crossesTile(from, to, at) {
				return true
			}
		}
	}
	return false
}
