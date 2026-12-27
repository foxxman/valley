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
	cx, lx := locate(x)
	cy, ly := locate(y)
	chunk, err := Chunk(version, seed, cx, cy)
	return chunk[ly*ChunkSize+lx], err
}

// Chunk uses the same version dispatch as At for bulk reads by the simulation.
func Chunk(version int, seed int64, cx, cy int) ([ChunkSize * ChunkSize]Cell, error) {
	generate := generateV1
	if version == 3 {
		generate = generateV3
	} else if version == 2 {
		generate = generateV2
	} else if version != 1 {
		return [ChunkSize * ChunkSize]Cell{}, fmt.Errorf("unsupported world generator version %d", version)
	}
	return generate(uint32(seed), cx, cy), nil
}

func locate(coord int) (chunk, local int) {
	chunk, local = coord/ChunkSize, coord%ChunkSize
	if local < 0 {
		chunk--
		local += ChunkSize
	}
	return
}
