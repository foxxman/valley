package damage

type Type string

const (
	Chopping Type = "chopping"
	Mining   Type = "mining"
)

type Bonuses map[Type]int

// Strike uses the strongest matching bonus once, even on multi-type targets.
func Strike(b Bonuses, effective ...Type) int {
	bonus := 0
	for _, kind := range effective {
		bonus = max(bonus, b[kind])
	}
	return 1 + bonus
}
