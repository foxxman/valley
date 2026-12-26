package inventory

import (
	"slices"
	"testing"
)

func TestConsumeStackSelectedFirst(t *testing.T) {
	tile := Item{ID: "tile", Slug: "roof-tile", MaxStack: 99}
	before := []Slot{
		{Index: 0, Item: tile, Quantity: 99},
		{Index: 1, Item: Item{Slug: "stone"}, Quantity: 42},
		{Index: 5, Item: tile, Quantity: 16},
		{Index: 9, Item: tile, Quantity: 80},
	}
	snapshot := slices.Clone(before)
	for _, tc := range []struct{ slot, cost int }{
		{5, 0}, {5, -1}, {5, 196}, {1, 2}, {8, 4},
	} {
		if _, ok := planConsumeStack(before, tc.slot, "roof-tile", tc.cost); ok {
			t.Fatalf("accepted %+v", tc)
		}
	}
	next, ok := planConsumeStack(before, 5, "roof-tile", 15)
	if !ok || len(next) != 4 || next[2].Quantity != 1 || next[0].Quantity != 99 {
		t.Fatalf("single stack: %+v", next)
	}
	next, ok = planConsumeStack(before, 5, "roof-tile", 120)
	if !ok || len(next) != 2 || next[0] != before[1] || next[1].Index != 9 || next[1].Quantity != 75 {
		t.Fatalf("multi stack: %+v", next)
	}
	if !slices.Equal(snapshot, before) {
		t.Fatal("mutated slots")
	}
}

func TestPartialGrantCapacity(t *testing.T) {
	slots := make([]Slot, Capacity-1)
	for i := range slots {
		slots[i] = Slot{Index: i, Item: Item{ID: "stone"}, Quantity: 1}
	}
	slots[0] = Slot{Item: Item{ID: "tile"}, Quantity: 97}
	if space := availableSpace(slots, "tile", 99); space != 101 {
		t.Fatal(space)
	}
}
