package worldgen

import (
	"slices"
	"testing"
)

func TestMeadowParity(t *testing.T) {
	for cx := -20; cx <= 20; cx++ {
		c, err := Meadow(3, 1, cx, 1)
		if err != nil {
			t.Fatal(err)
		}
		base, _ := Chunk(3, 1, cx, 1)
		var found []int
		for i, b := range c {
			if b.Flora != "wild-wheat" {
				continue
			}
			if i < 16 || i >= 240 || i%16 == 0 || i%16 == 15 || base[i].Tree || base[i].Terrain != "grass" || base[i].Flora != "" {
				t.Fatal(cx, i)
			}
			found = append(found, i)
		}
		if (uint32(1)^uint32(cx)*73856093^19349663)%10 < 3 && len(found) != 0 || len(found) > 4 || cx == -11 && !slices.Equal(found, []int{20, 36, 37}) || cx == 5 && !slices.Equal(found, []int{156, 157, 172, 173}) {
			t.Fatal(cx, found)
		}
	}
}
