package worldgen

// Meadow overlays the versioned terrain without changing its RNG stream.
// One interior 2x2 patch at most, so even diagonally adjacent chunks never merge.
func Meadow(version int, seed int64, cx, cy int) ([ChunkSize * ChunkSize]Cell, error) {
	cells, err := Chunk(version, seed, cx, cy)
	h := uint32(seed) ^ uint32(cx)*73856093 ^ uint32(cy)*19349663
	if err != nil || cx == 0 && cy == 0 || h%3 == 0 || h%10 < 3 {
		return cells, err
	}
	for j := 0; j < 169; j++ {
		n := (int(h%169) + j*37) % 169
		x, y := 1+n%13, 1+n/13
		i := y*16 + x
		if cells[i].Terrain != "grass" || cells[i].Tree || cells[i].Flora != "" {
			continue
		}
		if h%11 != 0 {
			near := false
			for dy := -3; dy <= 3 && !near; dy++ {
				for dx := -3; dx <= 3; dx++ {
					if x+dx >= 0 && x+dx < 16 && y+dy >= 0 && y+dy < 16 && cells[i+dy*16+dx].Terrain == "water" {
						near = true
						break
					}
				}
			}
			if !near {
				continue
			}
		}
		for k, d := range []int{0, 1, 16, 17} {
			c := &cells[i+d]
			if k <= int(h%4) && c.Terrain == "grass" && !c.Tree && c.Flora == "" {
				c.Flora = "wild-wheat"
			}
		}
		break
	}
	return cells, nil
}
func MeadowAt(version int, seed int64, x, y int) (Cell, error) {
	c, err := Meadow(version, seed, x>>4, y>>4)
	return c[(y&15)*16+(x&15)], err
}
