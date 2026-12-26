package mapstate

import (
	"errors"
	"testing"
)

func boxedRoom(width, height int) roofPlan {
	r := roofPlan{supports: make(map[point]string), covered: make(map[point]bool)}
	for x := 0; x <= width+1; x++ {
		r.supports[point{x, 0}] = "wood-wall"
		r.supports[point{x, height + 1}] = "wood-wall"
	}
	for y := 1; y <= height; y++ {
		r.supports[point{0, y}] = "wood-wall-v"
		r.supports[point{width + 1, y}] = "wood-wall-v"
	}
	r.supports[point{0, 1}] = "wood-door-v-open"
	return r
}

func TestRoofBoundaries(t *testing.T) {
	start := point{1, 1}
	r := boxedRoom(4, 3)
	if _, err := r.room(point{0, 1}); !errors.Is(err, ErrRoofOpen) {
		t.Fatal(err)
	}
	cells, err := r.room(start)
	if err != nil || len(cells) != 12 || cells[0] != start {
		t.Fatal(cells, err)
	}
	delete(r.supports, point{0, 1})
	if _, err := r.room(start); !errors.Is(err, ErrRoofOpen) {
		t.Fatal(err)
	}
	r.supports[point{0, 1}] = "wood-wall"
	if _, err := r.room(start); !errors.Is(err, ErrRoofDoor) {
		t.Fatal(err)
	}
	r.supports[point{0, 1}] = "wood-door-v"
	r.covered[point{4, 3}] = true
	if _, err := r.room(start); !errors.Is(err, ErrRoofCovered) {
		t.Fatal(err)
	}
	if cells, err := boxedRoom(45, 1).room(start); err != nil || len(cells) != 45 {
		t.Fatal(len(cells), err)
	}
	if _, err := boxedRoom(46, 1).room(start); !errors.Is(err, ErrRoofLarge) {
		t.Fatal(err)
	}
}

func TestRoofAreaLimit(t *testing.T) {
	if _, err := boxedRoom(17, 16).room(point{1, 1}); !errors.Is(err, ErrRoofLarge) {
		t.Fatal(err)
	}
	r := boxedRoom(16, 16)
	for x := 3; x <= 15; x += 3 {
		for y := 3; y <= 15; y += 3 {
			r.supports[point{x, y}] = "wood-post"
		}
	}
	if cells, err := r.room(point{1, 1}); err != nil || len(cells) != 256 {
		t.Fatal(len(cells), err)
	}
}

func TestRoofManhattanSupport(t *testing.T) {
	start := point{4, 4}
	r := boxedRoom(7, 7)
	// Only the centre is too far from the perimeter. (2,2) is four, not two, steps away.
	r.supports[point{2, 2}] = "wood-post"
	if _, err := r.room(start); !errors.Is(err, ErrRoofUnsupported) {
		t.Fatal(err)
	}
	r.supports[point{2, 3}] = "wood-post"
	cells, err := r.room(start)
	if err != nil || len(cells) != 49 {
		t.Fatal(len(cells), err)
	}
	for _, p := range cells {
		r.covered[p] = true
	}
	delete(r.supports, point{2, 2})
	if got := r.fallen(point{2, 2}, "wood-post"); len(got) != 0 {
		t.Fatal("redundant support", got)
	}
	delete(r.supports, point{2, 3})
	if got := r.fallen(point{2, 3}, "wood-post"); len(got) != 49 {
		t.Fatal("critical support", got)
	}
}

func TestRoofOnlyAdjacentRoomsFall(t *testing.T) {
	r := boxedRoom(8, 2)
	for x := 1; x <= 8; x++ {
		for y := 1; y <= 2; y++ {
			p := point{x, y}
			if x%3 == 0 {
				r.supports[p] = "wood-wall-v"
			} else {
				r.covered[p] = true
			}
		}
	}
	if n := len(r.fallen(point{0, 1}, "wood-door-v-open")); n != 4 {
		t.Fatal(n)
	}
	if n := len(r.fallen(point{3, 1}, "wood-wall-v")); n != 8 {
		t.Fatal(n)
	}
	if n := len(r.fallen(point{0, 0}, "wood-wall")); n != 0 {
		t.Fatal(n)
	}
}
