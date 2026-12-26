package worldgen

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

func TestV1MatchesTS(t *testing.T) {
	data, err := os.ReadFile("testdata/v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []struct {
		Seed   int64
		CX, CY int
		SHA256 string
	}
	if err := json.Unmarshal(data, &fixtures); err != nil || len(fixtures) == 0 {
		t.Fatalf("v1 fixtures: %v", err)
	}
	for _, f := range fixtures {
		chunk := generateV1(uint32(f.Seed), f.CX, f.CY)
		var cells [ChunkSize * ChunkSize][3]any
		for i, c := range chunk {
			cells[i] = [3]any{c.Terrain, c.Tree, c.Flora}
		}
		encoded, err := json.Marshal(cells)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(encoded)); got != f.SHA256 {
			t.Errorf("seed %d chunk (%d,%d): %s want %s", f.Seed, f.CX, f.CY, got, f.SHA256)
		}
	}
}

func TestAt(t *testing.T) {
	if _, err := At(2, 1, 8, 8); err == nil {
		t.Fatal("unknown version fell back to v1")
	}
	chunk := generateV1(1, -1, -2)
	for y := -32; y <= -17; y++ {
		for x := -16; x <= -1; x++ {
			got, err := At(1, 1, x, y)
			want := chunk[(y+32)*16+x+16]
			if err != nil || got != want {
				t.Fatalf("(%d,%d): got %+v (%v) want %+v", x, y, got, err, want)
			}
		}
	}
}
