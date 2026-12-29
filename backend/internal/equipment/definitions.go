package equipment

import "game/backend/internal/damage"

const MainHand = "main_hand"

type Definition struct {
	Slot  string
	Bonus damage.Bonuses
}

var definitions = map[string]Definition{
	"flail":         {Slot: MainHand},
	"wood-hoe":      {Slot: MainHand},
	"stone-hoe":     {Slot: MainHand},
	"stone-sickle":  {Slot: MainHand},
	"stone-shovel":  {Slot: MainHand},
	"torch":         {Slot: MainHand},
	"wood-axe":      {MainHand, damage.Bonuses{damage.Chopping: 1}},
	"stone-axe":     {MainHand, damage.Bonuses{damage.Chopping: 3}},
	"wood-pickaxe":  {MainHand, damage.Bonuses{damage.Mining: 1}},
	"stone-pickaxe": {MainHand, damage.Bonuses{damage.Mining: 3}},
}

func Find(slug string) Definition { return definitions[slug] }
