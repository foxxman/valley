package mapstate

import "testing"

func TestComfortBoundaries(t *testing.T) {
	c := interior{}
	for y := -1; y <= 4; y++ {
		for x := -1; x <= 4; x++ {
			p := point{x, y}
			if x < 0 || x == 4 || y < 0 || y == 4 {
				c[p] = map[string]string{LayerFeature: "wood-wall"}
			} else {
				c[p] = map[string]string{LayerFloor: "wood-floor", LayerRoof: "roof-tile"}
			}
		}
	}
	start := point{0, 0}
	if c.comfort(start) != 0 {
		t.Fatal("missing door")
	}
	c[point{0, -1}][LayerFeature] = "wood-door-open"
	c[point{1, -1}][LayerFeature] = "window"
	c[point{0, 0}][LayerFloor] = "rug"
	for i, k := range []string{"bed", "table", "chair", "chair", "stove", "nightstand", "wardrobe", "planter", "painting"} {
		c[point{i % 4, i / 4}][LayerFeature] = k
	}
	if got := c.comfort(start); got != 100 {
		t.Fatal(got)
	}
	c[point{0, 2}][LayerRubble] = "1"
	c[point{0, 5}] = map[string]string{LayerFeature: "painting"}
	delete(c[start], LayerRoof)
	if got := c.comfort(start); got != 80 {
		t.Fatal(got)
	}
	delete(c, point{4, 2})
	if got := c.comfort(start); got != 0 {
		t.Fatal(got)
	}
}
