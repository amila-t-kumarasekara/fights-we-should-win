package main

import (
	"context"
	"fmt"
	"math"
	"time"

	"fws/internal/fights"
	"fws/internal/grid"
	"fws/internal/store"
)

// writeDemo never opens a feed. The demo uses invented teams, player names,
// champions and movements with the same detector and storage as local mode.
func writeDemo(path string) error {
	ctx := context.Background()
	w, err := store.Create(ctx, path)
	if err != nil {
		return err
	}
	for _, name := range []string{"Atlas", "Boreal"} {
		if err := w.Append("teams", name, name, ""); err != nil {
			return err
		}
	}
	for n := 0; n < 8; n++ {
		date := time.Date(2026, 3, 1+n*3, 12, 0, 0, 0, time.UTC)
		id := fmt.Sprintf("practice%d", n)
		if err := w.Append("series", id, "Training", "Practice league", "Finals", date, "Atlas vs Boreal"); err != nil {
			return err
		}
		for game := 0; game < 5; game++ {
			g := practiceGame(n, game, id)
			meta := gameMeta{Practice: true, GameNo: game + 1, StartedAt: date.Add(time.Duration(game) * time.Hour), Patch: fmt.Sprintf("D.%d", 1+n/4), Winner: g.WinnerID}
			if err := writeGame(w, g, meta, fights.Detect(g, fights.Default)); err != nil {
				return err
			}
		}
	}
	return w.Close(ctx)
}

func practiceGame(n, game int, series string) *grid.Game {
	teams := []string{"Atlas", "Boreal"}
	if (n+game)%2 == 1 {
		teams[0], teams[1] = teams[1], teams[0]
	}
	g := &grid.Game{ID: fmt.Sprintf("demo%02d%02d", n, game), SeriesID: series, BlueTeamID: teams[0], RedTeamID: teams[1], NumPlayers: [2]int{5, 5}}
	g.WinnerID = "Atlas"
	if (game+n%2)%2 == 1 {
		g.WinnerID = "Boreal"
	}
	pool := []string{}
	for _, name := range []string{"Ashen", "Brine", "Cove", "Dune", "Ember", "Flint", "Gale", "Hush", "Ivory", "Jade"} {
		for _, role := range []string{"Fox", "Owl", "Ray", "Elk", "Cat", "Bee", "Hare", "Wolf", "Crane", "Hawk"} {
			pool = append(pool, role+" "+name)
		}
	}
	picks := [2]int{}
	for i, c := range "abababABBAABbabaBAAB" {
		first := c == 'a' || c == 'A'
		side := 0
		if (teams[0] == "Atlas") != first {
			side = 1
		}
		action := "ban"
		offset := i
		// Change the response in two meetings by exchanging an opening ban and a pick.
		if n%4 == 1 {
			if i == 0 {
				offset = 7
			} else if i == 7 {
				offset = 0
			} else if i == 8 {
				offset = 3
			} else if i == 3 {
				offset = 8
			}
		}
		// Shift preferences between practice patches so even a deciding
		// game has observed substitutes at every position.
		if game > 0 && n%2 == 0 {
			offset = []int{6, 7, 8, 9, 10, 11, 0, 1, 2, 3, 4, 5, 16, 17, 18, 19, 12, 13, 14, 15}[i]
		}
		champ := pool[game*20+offset]
		if c == 'A' || c == 'B' {
			action = "pick"
			slot := 5*side + picks[side]
			player := fmt.Sprintf("%s %d", teams[side], picks[side]+1)
			g.Players[slot] = grid.PlayerInfo{ID: player, Name: player, TeamID: teams[side], Side: []string{"blue", "red"}[side], Character: champ}
			picks[side]++
		}
		g.Draft = append(g.Draft, grid.DraftAction{SequenceNumber: i + 1, Type: action, Drafter: grid.Ref{ID: teams[side]}, Draftable: grid.Ref{Name: champ}})
	}
	g.IndexRoster()
	for i, t := range []float64{120, 180, 240, 580} {
		sn := grid.Snapshot{T: t}
		for k := range sn.P {
			x, y := 3400+1100*i, 7500-1650*i
			if (n+game)%3 == 1 {
				x, y = y, x
			}
			if k >= 5 {
				x, y = 15000-x, 15000-y
			}
			if t == 580 && (k%5 < 2+(n+k/5)%3) {
				x, y = 9200, 4800
			}
			sn.P[k] = grid.PlayerSnap{Known: true, X: float32(x), Y: float32(y), Alive: true, HPPct: 1}
		}
		g.Snapshots = append(g.Snapshots, sn)
	}
	g.Objectives = []grid.ObjectiveEvent{{T: 610, Type: "drake", TeamID: teams[1-(n+game)%2], HasPos: true, Pos: grid.Pos{X: 9866, Y: 4414}}}
	for j, center := range [][2]float64{{9850, 4400}, {7350, 7350}, {4900, 10400}, {11700, 11700}} {
		start := 600 + j*360
		losing := (n + game + j) % 2
		lead := []int{800, -600, 0, 300}[j]
		for tick := -15; tick <= 12; tick++ {
			sn := grid.Snapshot{T: float64(start + tick)}
			for k := range sn.P {
				side := k / 5
				d := 1. - 2*float64(side)
				dx := float64(max(-tick, 0))*55 + 450 + float64(k%3)*155
				if j == 0 && k == 4 {
					dx += float64(max(0, 9-tick)) * 300
				}
				x := center[0] - d*dx
				y := center[1] + float64(k%5-2)*350 + math.Sin(float64(tick)/4+float64(k))*200
				worth := 5000 + j*2400 + k%5*150
				if side == 0 {
					worth += lead
				}
				alive := side != losing || k%5 > 2 || tick < (k%5)*3
				sn.P[k] = grid.PlayerSnap{Known: true, Alive: alive, X: float32(x), Y: float32(y), NetWorth: float32(worth), Level: uint8(7 + j*3), UltReady: k%5 < 4, HPPct: 1}
			}
			g.Snapshots = append(g.Snapshots, sn)
			if tick >= 0 && tick <= 6 && tick%3 == 0 {
				a, b := (1-losing)*5+tick/3, losing*5+tick/3
				pos := func(slot int) grid.Pos { return grid.Pos{X: float64(sn.P[slot].X), Y: float64(sn.P[slot].Y)} }
				g.Kills = append(g.Kills, grid.Kill{T: sn.T, KillerID: g.Players[a].ID, VictimID: g.Players[b].ID, KillerPos: pos(a), VictimPos: pos(b)})
			}
		}
	}
	return g
}
