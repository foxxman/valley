package worldgen

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

func TestMatchesTS(t *testing.T) {
	for version, generate := range map[int]func(uint32, int, int) [ChunkSize * ChunkSize]Cell{1: generateV1, 2: generateV2, 3: generateV3} {
		t.Run(fmt.Sprintf("v%d", version), func(t *testing.T) {
			data, err := os.ReadFile(fmt.Sprintf("testdata/v%d.json", version))
			if err != nil {
				t.Fatal(err)
			}
			var fixtures []struct {
				Seed   int64
				CX, CY int
				SHA256 string
			}
			if err := json.Unmarshal(data, &fixtures); err != nil || len(fixtures) == 0 {
				t.Fatalf("fixtures: %v", err)
			}
			for _, f := range fixtures {
				chunk := generate(uint32(f.Seed), f.CX, f.CY)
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
		})
	}
}

func TestAt(t *testing.T) {
	if _, err := At(4, 1, 8, 8); err == nil {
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

func TestWorldVersionsAndEdges(t *testing.T) {
	for _, v := range []int{-1, 0, 4, 100} {
		if _, err := At(v, 0, 0, 0); err == nil {
			t.Fatalf("accepted version %d", v)
		}
	}
	for _, seed := range []uint32{0, 1, 42, 0xffffffff} {
		for _, p := range []point{{-1, -1}, {-16, 16}, {-17, 15}, {2147483647, -2147483648}, {-155, 134}, {8, 8}} {
			for i, gen := range []func(uint32, int, int) [ChunkSize * ChunkSize]Cell{generateV1, generateV2, generateV3} {
				got, err := At(i+1, int64(seed), p.x, p.y)
				want := gen(seed, p.x>>4, p.y>>4)[(p.y&15)*16+(p.x&15)]
				if err != nil || got != want {
					t.Fatalf("v%d seed %d at %v got %+v (%v) want %+v", i+1, seed, p, got, err, want)
				}
			}
		}
	}
}

func TestV3KeepsWaterAndLimitsRocks(t *testing.T) {
	for _, seed := range []uint32{0, 42, 0xffffffff} {
		for cy := -8; cy < 8; cy++ {
			for cx := -8; cx < 8; cx++ {
				old, chunk := generateV2(seed, cx, cy), generateV3(seed, cx, cy)
				dry, stone, shards := 0, 0, 0
				for i, c := range chunk {
					if (c.Terrain == "water") != (old[i].Terrain == "water") {
						t.Fatalf("water changed seed %d chunk %d,%d cell %d", seed, cx, cy, i)
					}
					if cx == 0 && cy == 0 && abs(i%16-8) <= 3 && abs(i/16-8) <= 3 && c.Terrain != "grass" {
						t.Fatal("blocked spawn")
					}
					if c.Terrain != "water" {
						dry++
					}
					switch c.Terrain {
					case "stone":
						stone++
					case "stone-shards":
						shards++
					}
					if c.Terrain != "grass" && (c.Tree || c.Flora != "" && c.Flora != "lily") {
						t.Fatalf("invalid decoration %+v", c)
					}
				}
				if stone*100 > 12*dry || (stone+shards)*4 > dry {
					t.Fatalf("seed %d chunk %d,%d exceeds budget", seed, cx, cy)
				}
			}
		}
	}
}
