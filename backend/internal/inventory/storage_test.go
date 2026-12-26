package inventory

import "testing"

func TestPlanTransfer(t *testing.T) {
	item := Item{ID: "a", MaxStack: 10}
	src := []Slot{{Index: 3, Quantity: 6, Item: item}}
	dst := []Slot{{Index: 0, Quantity: 9, Item: item}}
	move := Transfer{Slot: 3, ItemID: "a", Expected: 6, Quantity: 4}
	rest, next, err := planTransfer(src, dst, move)
	if err != nil || len(next) != 2 || next[0].Quantity != 10 || next[1].Quantity != 3 || rest[0].Quantity != 2 || src[0].Quantity != 6 || dst[0].Quantity != 9 {
		t.Fatalf("%+v %+v %v", rest, next, err)
	}
	for _, bad := range []Transfer{{Slot: 3, ItemID: "b", Expected: 6, Quantity: 1}, {Slot: 3, ItemID: "a", Expected: 5, Quantity: 1}, {Slot: 3, ItemID: "a", Expected: 6, Quantity: 7}} {
		if _, _, err := planTransfer(src, dst, bad); err != ErrSlotChanged {
			t.Fatal(err)
		}
	}
}
