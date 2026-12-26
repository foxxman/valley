package mapstate

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

// The placement preview runs the same floor plans in frontend/tests/roofCases.test.ts.
func TestRoofSharedPlans(t *testing.T) {
	data, err := os.ReadFile("testdata/rooms.json")
	if err != nil {
		t.Fatal(err)
	}
	var plans []struct {
		Name, Error string
		Rows        []string
		Area        int
	}
	if err = json.Unmarshal(data, &plans); err != nil {
		t.Fatal(err)
	}
	kinds := map[rune]string{'#': "wood-wall", 'D': "wood-door", 'O': "wood-door-v-open", 'P': "wood-post", 'C': "chest", 'B': "workbench"}
	failures := map[string]error{"roof_open": ErrRoofOpen, "roof_covered": ErrRoofCovered, "roof_door": ErrRoofDoor, "roof_unsupported": ErrRoofUnsupported}
	for _, plan := range plans {
		t.Run(plan.Name, func(t *testing.T) {
			r := roofPlan{supports: map[point]string{}, covered: map[point]bool{}}
			var start point
			for y, row := range plan.Rows {
				for x, ch := range row {
					p := point{x - 17, y - 2}
					if kind := kinds[ch]; IsSupport(kind) {
						r.supports[p] = kind
					}
					if ch == 'R' {
						r.covered[p] = true
					}
					if ch == '@' {
						start = p
					}
				}
			}
			cells, err := r.room(start)
			if !errors.Is(err, failures[plan.Error]) || len(cells) != plan.Area {
				t.Fatalf("area=%d err=%v, want %d %s", len(cells), err, plan.Area, plan.Error)
			}
			if err != nil {
				return
			}
			for _, p := range cells {
				if r.covered[p] || boundary(r.supports[p]) {
					t.Fatalf("duplicate, covered or wall cell %v", p)
				}
				r.covered[p] = true
			}
			if _, err := r.room(start); !errors.Is(err, ErrRoofCovered) {
				t.Fatalf("duplicate covering: %v", err)
			}
			for _, p := range cells {
				if got := r.connectedRoof(p); len(got) != plan.Area || got[0] != p {
					t.Fatalf("removal from %v: %v", p, got)
				}
			}
		})
	}
}

func TestRoofSupportDiamond(t *testing.T) {
	for dx := -5; dx <= 5; dx++ {
		for dy := -5; dy <= 5; dy++ {
			for _, kind := range []string{"wood-wall", "wood-wall-v", "wood-door", "wood-door-v", "wood-door-open", "wood-door-v-open", "wood-post"} {
				if !IsSupport(kind) {
					t.Fatalf("%s not recognized as support", kind)
				}
				r := roofPlan{supports: map[point]string{{dx, dy}: kind}}
				want := max(dx, -dx)+max(dy, -dy) <= 3
				if got := r.supported([]point{{0, 0}}); got != want {
					t.Fatalf("%s (%d,%d): %t", kind, dx, dy, got)
				}
			}
		}
	}
}

// A 16x16 interior plus one recessed cell reaches 257 without exceeding
// the span limit. Exclude one more cell to get exactly 256.
func TestRoofAreaOneOverLimit(t *testing.T) {
	r := boxedRoom(17, 16)
	for y := 2; y <= 16; y++ {
		r.supports[point{17, y}] = "wood-wall-v"
	}
	for x := 3; x <= 15; x += 3 {
		for y := 3; y <= 15; y += 3 {
			r.supports[point{x, y}] = "wood-post"
		}
	}
	if _, err := r.room(point{17, 1}); !errors.Is(err, ErrRoofLarge) {
		t.Fatal(err)
	}
	r.supports[point{16, 16}] = "wood-wall"
	if cells, err := r.room(point{17, 1}); err != nil || len(cells) != 256 {
		t.Fatal(len(cells), err)
	}
}
