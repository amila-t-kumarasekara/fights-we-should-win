package fights

import (
	"slices"
	"testing"

	"fws/internal/grid"
)

// synthetic builds a game with ten players standing at (x, y) per side and
// one snapshot per second for the given duration.
func synthetic(blueXY, redXY [2]float32, dur int) *grid.Game {
	g := &grid.Game{ID: "00000000-test", BlueTeamID: "B", RedTeamID: "R"}
	for s := 0; s < 10; s++ {
		side, team := "blue", "B"
		if s >= 5 {
			side, team = "red", "R"
		}
		g.Players[s] = grid.PlayerInfo{ID: string(rune('a' + s)), TeamID: team, Side: side}
	}
	g.NumPlayers = [2]int{5, 5}
	for t := 0; t <= dur; t++ {
		var sn grid.Snapshot
		sn.T = float64(t)
		for s := 0; s < 10; s++ {
			xy := blueXY
			if s >= 5 {
				xy = redXY
			}
			sn.P[s] = grid.PlayerSnap{X: xy[0], Y: xy[1], NetWorth: 5000, HPPct: 1, Level: 10, Alive: true, UltReady: true, Known: true}
			if s < 5 {
				sn.P[s].NetWorth = 6000 // blue ahead by 5k
			}
		}
		g.Snapshots = append(g.Snapshots, sn)
	}
	return g
}

// SlotOf needs the private slot map; tests go through IDs a..j.
func kill(t float64, killer, victim int, x, y float64) grid.Kill {
	k := grid.Kill{T: t, VictimPos: grid.Pos{X: x, Y: y}, KillerPos: grid.Pos{X: x, Y: y}}
	if killer >= 0 {
		k.KillerID = string(rune('a' + killer))
	}
	k.VictimID = string(rune('a' + victim))
	return k
}

func TestDetectGroupsKillsIntoFights(t *testing.T) {
	g := synthetic([2]float32{7000, 7000}, [2]float32{7300, 7300}, 600)
	g.IndexRoster()
	g.Kills = []grid.Kill{
		kill(300, 0, 5, 7100, 7100),
		kill(305, 1, 6, 7200, 7000),
		kill(312, 7, 2, 7000, 7300),
		kill(318, 3, 8, 7150, 7150),  // within 15 s of the previous kill
		kill(320, 9, 4, 13000, 1500), // far away: separate pick
		kill(400, 5, 0, 7000, 7000),  // much later: separate pick
	}
	fs := Detect(g, Default)
	if len(fs) != 3 {
		t.Fatalf("want 3 fights, got %d", len(fs))
	}
	f := fs[0]
	if len(f.KillIdx) != 4 || f.Kind != "teamfight" {
		t.Fatalf("first fight: %d kills, kind %s", len(f.KillIdx), f.Kind)
	}
	if f.KillsBlue != 3 || f.KillsRed != 1 || f.Outcome != "blue" {
		t.Errorf("score: blue %d red %d outcome %s", f.KillsBlue, f.KillsRed, f.Outcome)
	}
	if f.Features.NWDiffK != 5 {
		t.Errorf("nw diff: got %v want 5", f.Features.NWDiffK)
	}
	if f.NBlue != 5 || f.NRed != 5 {
		t.Errorf("participants: %d v %d", f.NBlue, f.NRed)
	}
	for _, other := range fs[1:] {
		if other.Kind != "pick" {
			t.Errorf("fight %s should be a pick, got %s", other.ID, other.Kind)
		}
	}
}

func TestObjectiveAfterFightCountsTowardOutcome(t *testing.T) {
	g := synthetic([2]float32{9800, 4400}, [2]float32{9900, 4500}, 600)
	g.IndexRoster()
	g.Kills = []grid.Kill{
		kill(300, 0, 5, 9866, 4414),
		kill(302, 6, 1, 9866, 4414),
		kill(304, 7, 2, 9866, 4414),
	}
	// Blue loses 2-1 in kills but takes the dragon right after: 1 + 1.5 > 2.
	g.Objectives = []grid.ObjectiveEvent{{T: 320, Type: "drake", Subtype: "infernal", TeamID: "B", Pos: grid.DragonPit, HasPos: true}}
	fs := Detect(g, Default)
	if len(fs) != 1 {
		t.Fatalf("want 1 fight, got %d", len(fs))
	}
	if fs[0].Outcome != "blue" || len(fs[0].ObjBlue) != 1 {
		t.Errorf("outcome %s obj %v (score %.1f v %.1f)", fs[0].Outcome, fs[0].ObjBlue, fs[0].ScoreBlue, fs[0].ScoreRed)
	}
	if fs[0].Zone != "dragon_pit" {
		t.Errorf("zone %s", fs[0].Zone)
	}
}

func TestCarryCaughtFirstTag(t *testing.T) {
	g := synthetic([2]float32{7000, 7000}, [2]float32{7100, 7100}, 600)
	g.IndexRoster()
	for i := range g.Snapshots {
		g.Snapshots[i].P[3].NetWorth = 12000 // blue's carry
	}
	g.Kills = []grid.Kill{
		kill(300, 5, 3, 7000, 7000), // carry dies first
		kill(303, 6, 0, 7000, 7000),
		kill(306, 1, 7, 7000, 7000),
	}
	fs := Detect(g, Default)
	if !has(fs[0].TagsBlue, TagCarryCaught) {
		t.Errorf("blue tags %v: want %s", fs[0].TagsBlue, TagCarryCaught)
	}
	if has(fs[0].TagsRed, TagCarryCaught) {
		t.Errorf("red tags %v should not include %s", fs[0].TagsRed, TagCarryCaught)
	}
}

func has(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func TestReviewSignals(t *testing.T) {
	g := synthetic([2]float32{12500, 12500}, [2]float32{12600, 12600}, 150)
	g.IndexRoster()
	g.Kills = []grid.Kill{kill(100, 5, 0, 12500, 12500), kill(105, 6, 1, 12550, 12550)}
	g.Snapshots[95].P[0].X = 10800
	g.Snapshots[95].P[0].NetWorth = 8500
	g.Objectives = []grid.ObjectiveEvent{{T: 120, Type: "tower", TeamID: "R", HasPos: true, Pos: grid.Pos{X: 12500, Y: 12500}}}
	f := Detect(g, Default)[0]
	for _, tag := range []string{TagIsolated, TagBase, TagObjective, TagBurst} {
		if !has(f.TagsBlue, tag) || has(f.TagsRed, tag) {
			t.Fatalf("incorrect side for %s: %+v %+v", tag, f.TagsBlue, f.TagsRed)
		}
	}
	g.Snapshots[95].P[0].X = 12500
	g.Kills[1].T = 106
	f = Detect(g, Default)[0]
	if has(f.TagsBlue, TagIsolated) || has(f.TagsBlue, TagBurst) {
		t.Fatal("false positive")
	}
}

func TestLaterKillsCannotChangeSetup(t *testing.T) {
	// Both endings are within 2,500 of the first death. Only the second
	// moves the kill centroid outside 3,000 units of the dragon.
	g := synthetic([2]float32{7500, 4400}, [2]float32{7600, 4400}, 150)
	g.IndexRoster()
	g.Snapshots[95].NPC.Dragon = true
	g.Kills = []grid.Kill{kill(100, 5, 0, 7500, 4400), kill(103, 6, 1, 7500, 4400)}
	a := Detect(g, Default)
	g.Kills[1].VictimPos.X = 5400
	b := Detect(g, Default)
	if len(a) != 1 || len(b) != 1 || a[0].CX == b[0].CX {
		t.Fatal("expected two different endings of the same fight")
	}
	if a[0].Features.ObjNear != 1 || a[0].Features != b[0].Features {
		t.Fatal("later victim positions changed the model inputs")
	}
}

func TestReviewTags(t *testing.T) {
	g := synthetic([2]float32{10500, 10500}, [2]float32{10500, 10500}, 180)
	g.IndexRoster()
	g.Kills = []grid.Kill{kill(90, 0, 9, 2000, 3000)}
	f := &Fight{TStart: 100, TEnd: 110, Parts: []Participant{{Slot: 0}, {Slot: 5}}}
	f.Features.NearBlue = 5
	f.Features.NearRed = 4
	f.Features.NWBlue = 30000
	f.Features.NWRed = 25000
	g.Snapshots[99].P[9].Alive = false
	g.Objectives = []grid.ObjectiveEvent{{T: 170, Type: "drake", TeamID: "B"}}
	red := tags(g, f, 1, g.SnapshotAt(95), Default)
	blue := tags(g, f, 0, g.SnapshotAt(95), Default)
	for _, tag := range []string{TagOutnumbered, TagPicked, TagGaveUpObj} {
		if !slices.Contains(red, tag) || slices.Contains(blue, tag) {
			t.Fatalf("tag %s: %v / %v", tag, red, blue)
		}
	}
	if !slices.Contains(blue, TagOverextend) || slices.Contains(red, TagOverextend) || slices.Contains(red, TagObjective) {
		t.Fatal(blue, red)
	}
	g.Snapshots[99].P[9].Alive = true
	g.Objectives[0].T = 171
	red = tags(g, f, 1, g.SnapshotAt(95), Default)
	if slices.Contains(red, TagPicked) || slices.Contains(red, TagGaveUpObj) {
		t.Fatal(red)
	}
	g.Snapshots[99].P[9].Alive = false
	f.Features.NearRed = 5
	if slices.Contains(tags(g, f, 1, g.SnapshotAt(95), Default), TagPicked) {
		t.Fatal("picked without a numbers disadvantage")
	}
}
