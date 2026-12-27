package mapstate

import (
	"fmt"
	"slices"
	"strings"
)

// One paid tile per relative coordinate. Compare the canonical footprint,
// not just its price: an equally sized room may have a different shape.
// Relative offsets stay within ±44, fitting the 4 KiB HTTP body limit.
func footprint(origin point, cells []point) string {
	sorted := slices.Clone(cells)
	slices.SortFunc(sorted, func(a, b point) int {
		if a.x != b.x {
			return a.x - b.x
		}
		return a.y - b.y
	})
	var plan strings.Builder
	for i, c := range sorted {
		if i > 0 {
			plan.WriteByte(';')
		}
		fmt.Fprintf(&plan, "%d,%d", c.x-origin.x, c.y-origin.y)
	}
	return plan.String()
}
