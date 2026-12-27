package mapstate

func Bed(k string) bool { return k == "bed" || k == "soft-bed" || k == "royal-bed" }

func Furniture(kind string) bool {
	switch kind {
	case "straw-mat", "sleeping-bag", "campfire", "chair", "bed", "soft-bed", "royal-bed", "window", "stove", "table", "wardrobe", "nightstand", "planter", "painting":
		return true
	}
	return false
}

// Berries are a collectible overlay on one third of wild grass tufts.
// The underlying versioned terrain and generator sequence stay unchanged.
func Berries(flora string, x, y int) bool { return flora == "grass-1" && (x+2*y)%3 == 0 }
