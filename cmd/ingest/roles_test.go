package main

import (
	"fws/internal/grid"
	"testing"
)

func TestInferRolesIgnoresRosterOrder(t *testing.T) {
	g := new(grid.Game)
	positions := [5][2]float32{{13800, 1450}, {7320, 7200}, {4600, 7760}, {13500, 1440}, {1300, 12750}}
	for t := 100.; t < 425; t += 5 {
		sn := grid.Snapshot{T: t}
		for i, p := range positions {
			sn.P[i] = grid.PlayerSnap{Known: true, Alive: true, X: p[0], Y: p[1], NetWorth: 2200}
		}
		sn.P[0].NetWorth = 1200 // support in the first roster slot
		g.Snapshots = append(g.Snapshots, sn)
	}
	got := inferRoles(g, false)
	if got != [10]int{4, 2, 1, 3, 0, -1, -1, -1, -1, -1} {
		t.Fatal("unexpected roles or missing data handling", got)
	}
}
