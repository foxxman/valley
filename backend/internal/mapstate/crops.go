package mapstate

import "time"

type Phase struct {
	Name     string
	Duration time.Duration
}
type Crop struct {
	Seed, Harvest, Wild, Picked string
	Regrowth                    time.Duration
	Phases                      []Phase
}

var Wheat = Crop{
	Seed: "wheat-grain", Harvest: "wheat-sheaf", Wild: "wild-wheat", Picked: "wheat-cut",
	Regrowth: 120 * time.Minute,
	Phases:   []Phase{{"wheat-sown", 4 * time.Minute}, {"wheat-sprout", 24 * time.Minute}, {"wheat-heading", 20 * time.Minute}, {"wheat-ripe", 0}},
}
var crops = []Crop{Wheat}

func Field(value string) bool {
	if value == "tilled" || value == "stubble" {
		return true
	}
	for _, c := range crops {
		for _, p := range c.Phases {
			if p.Name == value {
				return true
			}
		}
	}
	return false
}

// Advance from the original deadline, including after a delayed batch.
func advance(value string, due, now int64) (string, *int64) {
	for _, c := range crops {
		if value == c.Picked {
			return c.Wild, nil
		}
		for i, p := range c.Phases {
			if value != p.Name {
				continue
			}
			for _, next := range c.Phases[i+1:] {
				value = next.Name
				if next.Duration == 0 {
					return value, nil
				}
				due += next.Duration.Milliseconds()
				if due > now {
					return value, &due
				}
			}
			return value, nil
		}
	}
	return "grass-1", nil
}
