package worldgen

import "math"

// Keep lattice samples, fixed-point interpolation and thresholds in sync
// with frontend/src/game/world/generate-chunk/water.ts.
func sample(seed uint32, x, y int) int {
	h := seed ^ uint32(x)*0x9e3779b1 ^ uint32(y)*0x85ebca77
	h = (h ^ (h >> 16)) * 0x7feb352d
	h = (h ^ (h >> 15)) * 0x846ca68b
	return int((h^(h>>16))&2047) - 1024
}

func fade(t float64) int { return int(math.Round(t * t * (3 - 2*t) * 1024)) }

func noise(seed uint32, x, y, size float64) int {
	i, j := int(math.Floor(x/size)), int(math.Floor(y/size))
	u, v := fade(x/size-float64(i)), fade(y/size-float64(j))
	a := sample(seed, i, j)*(1024-u) + sample(seed, i+1, j)*u
	b := sample(seed, i, j+1)*(1024-u) + sample(seed, i+1, j+1)*u
	return (a*(1024-v) + b*v) >> 20
}

func waterAt(seed uint32, x, y float64) bool {
	seed *= 0x27d4eb2d
	d := max(math.Abs(x-8), math.Abs(y-8))
	if d <= 4 {
		return false
	}
	pad := max(0, 12-int(d)) * 100
	u := x + float64(noise(seed+1, x, y, 32))/64 + float64(noise(seed+2, x, y, 8))/512
	v := y + float64(noise(seed+3, x, y, 32))/64 + float64(noise(seed+4, x, y, 8))/512
	basin := noise(seed+5, u, v, 64) + int(math.Floor(float64(noise(seed+6, u, v, 16))/3))
	if basin < -685-pad {
		return true
	}
	width := 48 + int(math.Floor(float64(noise(seed+7, x, y, 64))/9)) - pad
	main := noise(seed+8, u, v, 64) + (noise(seed+9, u, v, 32) >> 2)
	if width > 0 && max(main, -main) < max(48, width) {
		return true
	}
	branch := noise(seed+10, u, v, 64)
	side := int(math.Floor(float64(noise(seed+11, x, y, 64))/10)) - pad
	return side > 0 && max(branch, -branch) < max(45, side)
}

func generateV2(seed uint32, cx, cy int) [ChunkSize * ChunkSize]Cell {
	return generateWetWorld(seed, cx, cy, false)
}

func generateWetWorld(seed uint32, cx, cy int, regionalRocks bool) [ChunkSize * ChunkSize]Cell {
	g := newGenerator(seed, cx, cy)
	const stride = ChunkSize + 2
	var mask [stride * stride]int
	for i := range mask {
		if waterAt(seed, float64(cx*ChunkSize+i%stride-1), float64(cy*ChunkSize+i/stride-1)) {
			mask[i] = 1
		}
	}
	var interior [ChunkSize * ChunkSize]bool
	for i := range g.cells {
		center := (i/ChunkSize+1)*stride + i%ChunkSize + 1
		count := 0
		for j := center - stride; j <= center+stride; j += stride {
			count += mask[j-1] + mask[j] + mask[j+1]
		}
		interior[i] = count == 9
		if count >= 5 {
			g.cells[i].Terrain = "water"
		}
	}
	if regionalRocks {
		g.rocks(seed, cx, cy)
	} else if g.draw() < 0.5 {
		g.ridge()
	}
	g.decorate(&interior)
	return g.cells
}
