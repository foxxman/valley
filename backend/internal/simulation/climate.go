package simulation

import (
	"math"
	"math/rand/v2"
	"time"
)

type climate struct {
	Kind               string `json:"kind"`
	Previous           string `json:"previous"`
	Since              int64  `json:"since"`
	night, crepuscular bool
}

func (c climate) shelter() bool { return c.night || c.Kind == "rain" || c.Kind == "storm" }

// One reproducible front every twelve minutes. Shared cloudy endpoints
// allow random access after a restart without replaying the weather history.
func weatherAt(seed int64, now time.Duration) climate {
	const cycle = 12 * time.Minute
	phase := now % cycle
	hour := (8 + int(now/time.Minute)) % 24
	rng := rand.New(rand.NewPCG(uint64(seed), uint64(now/cycle)))
	type stage struct {
		at   time.Duration
		kind string
	}
	stages := []stage{{0, "clouds"}}
	switch roll := rng.IntN(10); {
	case roll < 4:
		stages = append(stages, stage{time.Minute, "overcast"}, stage{3 * time.Minute, "rain"})
		if roll == 0 {
			stages = append(stages, stage{5 * time.Minute, "storm"}, stage{7 * time.Minute, "rain"})
		}
		stages = append(stages, stage{9 * time.Minute, "overcast"})
	case roll < 6:
		stages = append(stages, stage{2 * time.Minute, "fog"}, stage{6 * time.Minute, "clouds"}, stage{8 * time.Minute, "clear"})
	default:
		stages = append(stages, stage{2 * time.Minute, "clear"})
	}
	stages = append(stages, stage{11 * time.Minute, "clouds"})
	c := climate{Kind: "clouds", night: hour >= 21 || hour < 5, crepuscular: hour >= 5 && hour < 7 || hour >= 17 && hour < 19}
	for _, s := range stages {
		if phase < s.at {
			break
		}
		c.Previous, c.Kind, c.Since = c.Kind, s.kind, (now - phase + s.at).Milliseconds()
	}
	return c
}

func (g grid) has(t tile, mask flags) bool {
	c := g[region(t)]
	return c != nil && c.cells[index(t)]&mask == mask
}
func (g grid) closed(t tile) bool { return g.has(t, doorway|feature) && !g.has(t, buried) }

func refuge(pos point, g grid, seek, human bool) []tile {
	nearTree := func(t tile) bool {
		for _, d := range cardinal {
			if g.has(tile{t.x + d.x, t.y + d.y}, tree) {
				return true
			}
		}
		return false
	}
	if human && g.has(pos.tile(), covered) == seek || !human && nearTree(pos.tile()) {
		return nil
	}
	return route(pos, maxSteps, func(t tile) bool { return g.walkable(t) || human && g.closed(t) }, func(t tile, n int) float64 {
		if human && !g.has(t, doorway) && g.has(t, covered) == seek {
			return 30 - float64(n)
		}
		if seek && nearTree(t) && !g.has(t, doorway) {
			return -float64(n)
		}
		return math.Inf(-1)
	})
}
