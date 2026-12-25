package main

import (
	"fws/internal/grid"
	"fws/internal/mapgeo"
)

// inferRoles returns lane indexes by roster slot. Feeds can order players
// arbitrarily. Match five distinct roles per team using early lane presence
// and relative income. The lower income of the duo helps identify support.
// Omit teams with sparse coverage rather than trusting roster order.
func inferRoles(g *grid.Game, practice bool) [10]int {
	var out [10]int
	for i := range out {
		out[i] = -1
		if practice {
			out[i] = i % 5
		} // the fixture generator explicitly assigns roles
	}
	if practice {
		return out
	}
	for _, offset := range []int{0, 5} {
		var score [5][5]float64
		samples := 0
		for t := 105.; t <= 420; t += 5 {
			sn := g.SnapshotAt(t)
			if sn == nil || sn.T > t || t-sn.T > 8 {
				continue
			}
			team := sn.P[offset : offset+5]
			known := true
			for _, p := range team {
				if !p.Known || p.NetWorth <= 0 {
					known = false
				}
			}
			if !known {
				continue
			}
			samples++
			for i, p := range team {
				if t >= 240 {
					for _, other := range team {
						if p.NetWorth < other.NetWorth {
							score[i][4] += .38
						}
					}
				}
				if !p.Alive {
					continue
				}
				zone := mapgeo.ZoneOf(float64(p.X), float64(p.Y))
				switch zone {
				case mapgeo.ZoneTopLane:
					score[i][0] += 2
				case mapgeo.ZoneBotLane:
					score[i][3] += 2
					score[i][4] += 1.45
				case mapgeo.ZoneMidLane:
					score[i][2] += 2
				case mapgeo.ZoneRedBase, mapgeo.ZoneBlueBase:
				default:
					score[i][1] += 2
				}
			}
		}
		if samples < 20 {
			continue
		}
		var roles [5]int
		best := 0.
		var visit func(int, int, float64)
		visit = func(i, mask int, total float64) {
			if i == 5 {
				if total > best {
					copy(out[offset:offset+5], roles[:])
					best = total
				}
				return
			}
			for r, v := range score[i] {
				if mask&(1<<r) != 0 {
					continue
				}
				roles[i] = r
				visit(i+1, mask|(1<<r), total+v)
			}
		}
		visit(0, 0, 0)
	}
	return out
}
