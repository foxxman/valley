package mapstate

import "game/backend/internal/worldgen"

// Window is centred on a signed chunk coordinate. Limits are server-defined.
type Window struct{ CX, CY int }

const Radius = 5

func (w Window) bounds() (int, int, int, int) {
	const size = worldgen.ChunkSize
	return (w.CX - Radius) * size, (w.CX + Radius + 1) * size, (w.CY - Radius) * size, (w.CY + Radius + 1) * size
}
