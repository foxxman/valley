package mapstate

import "testing"

func TestChunkLockOrdering(t *testing.T) {
	for value, want := range map[int]int{-17: -2, -16: -1, -1: -1, 0: 0, 15: 0, 16: 1} {
		if got := chunkIndex(value); got != want {
			t.Fatalf("chunk for %d: %d", value, got)
		}
	}
	// On a seam the chunk order dominates the order of individual tiles.
	if !CellLockLess(3, -1, 2, 0) || CellLockLess(2, 0, 3, -1) {
		t.Fatal("chests acquired in reverse chunk order")
	}
}

func TestRoofPlanCanonicalOrder(t *testing.T) {
	origin := point{-1234, 42}
	tiles := []point{{-1234, 43}, {-1234, 42}, {-1235, 42}, {-1234, 41}}
	if got := roofConfirmation(origin, tiles); got != "-1,0;0,-1;0,0;0,1" {
		t.Fatalf("signature %q", got)
	}
	if tiles[0] != (point{-1234, 43}) {
		t.Fatal("reordered response cells")
	}
}
