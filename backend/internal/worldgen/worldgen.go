// Package worldgen reproduces the immutable terrain under the map_cells journal.
package worldgen

import "fmt"

const ChunkSize = 16

type Cell struct {
	Terrain string
	Tree    bool
	Flora   string
}

// At resolves a world tile, including negative coordinates. New algorithms
// must be dispatched by version so old games never change under their journals.
func At(version int, seed int64, x, y int) (Cell, error) {
	generate := generateV1
	if version == 3 {
		generate = generateV3
	} else if version == 2 {
		generate = generateV2
	} else if version != 1 {
		return Cell{}, fmt.Errorf("unsupported world generator version %d", version)
	}
	cx, lx := locate(x)
	cy, ly := locate(y)
	chunk := generate(uint32(seed), cx, cy)
	return chunk[ly*ChunkSize+lx], nil
}

func locate(coord int) (chunk, local int) {
	chunk, local = coord/ChunkSize, coord%ChunkSize
	if local < 0 {
		chunk--
		local += ChunkSize
	}
	return
}
