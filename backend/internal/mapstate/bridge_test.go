package mapstate

import (
	"slices"
	"testing"
)

func river() bridgeSite {
	b := bridgeSite{map[point]bool{}, map[point]bool{}, map[point]bool{}, map[point]bool{}}
	for x := -6; x <= 6; x++ {
		for y := -6; y <= 6; y++ {
			b.water[point{x, y}] = true
		}
	}
	return b
}

func TestBridgePlan(t *testing.T) {
	for _, axis := range []point{{1, 0}, {0, 1}} {
		for width := 1; width <= 4; width++ {
			for _, posts := range []bool{false, true} {
				b := river()
				for _, n := range []int{0, width + 1} {
					p := point{}.shift(axis, n)
					if posts {
						b.posts[p] = true
					} else {
						delete(b.water, p)
					}
				}
				for n := 1; n <= width; n++ {
					p := point{}.shift(axis, n)
					tiles := b.plan(p, axis.y == 1)
					want := width
					if width > 2 {
						want = 0
					}
					if len(tiles) != want || want > 0 && tiles[0] != p {
						t.Fatalf("axis %v width %d posts %v: %v", axis, width, posts, tiles)
					}
				}
			}
		}
	}
}

func TestBridgeFootprint(t *testing.T) {
	b := river()
	b.posts[point{-1, 0}] = true
	delete(b.water, point{2, 0})
	if b.plan(point{2, 0}, false) != nil || len(b.plan(point{-1, 0}, true)) != 1 {
		t.Fatal("bank or pile")
	}
	b.deck[point{0, 1}] = true
	b.deck[point{1, 1}] = true
	if len(b.plan(point{}, false)) != 0 {
		t.Fatal("2x2 decking")
	}
	delete(b.deck, point{1, 1})
	b.deck[point{1, 0}] = true
	if len(b.plan(point{}, false)) != 1 || len(b.plan(point{1, 0}, false)) != 0 {
		t.Fatal("must only pay for missing deck")
	}
}

func TestBridgeJunctionCollapse(t *testing.T) {
	b := river()
	b.deck[point{}] = true
	for _, axis := range (point{}).adjacent() {
		b.posts[point{}.shift(axis, 3)] = true
		for n := 1; n <= 5; n++ {
			b.deck[point{}.shift(axis, n)] = true
		}
	}
	fallen := b.fallen(point{})
	if len(fallen) != 9 {
		t.Fatal(fallen)
	}
	for _, axis := range (point{}).adjacent() {
		for n := 1; n <= 5; n++ {
			if slices.Contains(fallen, point{}.shift(axis, n)) != (n <= 2) {
				t.Fatal(fallen)
			}
		}
	}
}

func TestCrossingWithOtherSupportsSurvives(t *testing.T) {
	b := river()
	b.deck[point{1, 0}] = true
	b.deck[point{2, 0}] = true
	b.posts[point{3, 0}] = true
	b.posts[point{1, -1}] = true
	b.posts[point{1, 1}] = true
	if got := b.fallen(point{}); !slices.Equal(got, []point{{2, 0}}) {
		t.Fatal(got)
	}
}
