package mapstate

func Furniture(kind string) bool {
	switch kind {
	case "straw-mat", "sleeping-bag", "campfire", "chair", "bed", "soft-bed", "royal-bed", "window", "stove", "table", "wardrobe", "nightstand", "planter", "painting":
		return true
	}
	return false
}
