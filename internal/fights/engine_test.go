package fights

import (
	"slices"
	"testing"
)

func TestZone(t *testing.T) {
	cases := map[string][2]float64{
		"dragon_pit": {9866, 4414},
		"baron_pit":  {5007, 10471},
		"blue_base":  {1500, 1500},
		"red_base":   {13400, 13400},
		"top_lane":   {1000, 9000},
		"bot_lane":   {9000, 1000},
		"mid_lane":   {6000, 6200},
	}
	for want, p := range cases {
		if got := Zone(p[0], p[1]); got != want {
			t.Errorf("Zone(%v) = %s, want %s", p, got, want)
		}
	}
}

// A synthetic game: a 3-for-1 teamfight near dragon, then an unrelated pick 60 s later.
func synthetic() *Game {
	g := &Game{ID: "g", SeriesID: "1", GameNo: 1, Blue: "B", Red: "R",
		Snaps: map[string][]Snap{}, PlayerTeam: map[string]string{}}
	for i, p := range []string{"b1", "b2", "b3", "b4", "b5"} {
		g.PlayerTeam[p] = "B"
		g.Snaps[p] = []Snap{{T: 590, X: 9500 + float64(i)*50, Y: 4300, HasPos: true, NW: 8000 + float64(i)*1000, HP: 1, Alive: true, Level: 9, LastUlt: -1}}
	}
	for i, p := range []string{"r1", "r2", "r3", "r4", "r5"} {
		g.PlayerTeam[p] = "R"
		x := 10000 + float64(i)*50
		if p == "r5" {
			x = 2000 // far away: not near the fight
		}
		g.Snaps[p] = []Snap{{T: 590, X: x, Y: 4500, HasPos: true, NW: 7000, HP: 1, Alive: true, Level: 8, LastUlt: -1}}
	}
	g.Kills = []Kill{
		{T: 600, Killer: "b1", Victim: "r1", KillerTeam: "B", VictimTeam: "R", Assists: []string{"b2"}, KX: 9600, KY: 4400, VX: 9900, VY: 4450},
		{T: 603, Killer: "r2", Victim: "b5", KillerTeam: "R", VictimTeam: "B", KX: 10000, KY: 4500, VX: 9800, VY: 4400},
		{T: 608, Killer: "b3", Victim: "r2", KillerTeam: "B", VictimTeam: "R", KX: 9700, KY: 4400, VX: 9950, VY: 4500},
		{T: 611, Killer: "b4", Victim: "r3", KillerTeam: "B", VictimTeam: "R", KX: 9750, KY: 4450, VX: 10050, VY: 4500},
		{T: 680, Killer: "r4", Victim: "b1", KillerTeam: "R", VictimTeam: "B", KX: 2000, KY: 12000, VX: 2100, VY: 12100},
	}
	g.Objectives = []Objective{{T: 625, Type: "drake", Subtype: "oceanDrake", TeamID: "B", X: 9866, Y: 4414}}
	return g
}

func TestDetect(t *testing.T) {
	fs := Detect(synthetic(), DefaultParams)
	if len(fs) != 2 {
		t.Fatalf("got %d fights, want 2", len(fs))
	}
	f := fs[0]
	if f.ID != "1-g1-01" || f.Kind != "teamfight" || len(f.Kills) != 4 {
		t.Fatalf("first fight = %s %s with %d kills", f.ID, f.Kind, len(f.Kills))
	}
	if f.Zone != "dragon_pit" {
		t.Errorf("zone = %s", f.Zone)
	}
	if f.BlueKills != 3 || f.RedKills != 1 || !slices.Contains(f.BlueObj, "drake") || f.Outcome != "blue" {
		t.Errorf("score blue %d+%v red %d outcome %s", f.BlueKills, f.BlueObj, f.RedKills, f.Outcome)
	}
	if f.Features.NearBlue != 5 || f.Features.NearRed != 4 {
		t.Errorf("near = %d v %d", f.Features.NearBlue, f.Features.NearRed)
	}
	if !slices.Contains(f.TagsRed, TagOutnumbered) {
		t.Errorf("red tags = %v, want outnumbered", f.TagsRed)
	}
	if f.Features.NWDiff != 5*8000+10000-5*7000 {
		t.Errorf("nw diff = %v", f.Features.NWDiff)
	}
	if fs[1].Kind != "pick" {
		t.Errorf("second fight kind = %s", fs[1].Kind)
	}
	// Model inputs exist for every fight.
	if v := Vector(&f); v["nw_diff_k"] != 15 || v["near_diff"] != 1 {
		t.Errorf("vector = %v", v)
	}
}

func TestNewTags(t *testing.T) {
	// The base fight: blue takes the drake during the fight, so red gave it up.
	f := Detect(synthetic(), DefaultParams)[0]
	if !slices.Contains(f.TagsRed, TagGaveUpObj) || slices.Contains(f.TagsBlue, TagGaveUpObj) {
		t.Errorf("objective given up: blue %v red %v", f.TagsBlue, f.TagsRed)
	}
	if slices.Contains(f.TagsRed, TagPicked) || slices.Contains(f.TagsBlue, TagOverextend) {
		t.Errorf("unexpected tags: blue %v red %v", f.TagsBlue, f.TagsRed)
	}

	// r5 was picked far away 10 s before the fight and is still dead: red was
	// outnumbered because of the pick.
	g := synthetic()
	g.Kills = append([]Kill{{T: 590, Killer: "b1", Victim: "r5", KillerTeam: "B", VictimTeam: "R", KX: 2000, KY: 4500, VX: 2000, VY: 4500}}, g.Kills...)
	g.Snaps["r5"] = append(g.Snaps["r5"], Snap{T: 590, X: 2000, Y: 4500, HasPos: true, NW: 7000, Alive: false, Level: 8, LastUlt: -1})
	fs := Detect(g, DefaultParams)
	f = fs[1] // fs[0] is the pick itself
	if !slices.Contains(f.TagsRed, TagOutnumbered) || !slices.Contains(f.TagsRed, TagPicked) {
		t.Errorf("picked before: red %v", f.TagsRed)
	}

	// Blue fights deep on red's half while 15k ahead: overextended.
	g = synthetic()
	for _, pid := range []string{"b1", "b2", "b3", "b4", "b5"} {
		g.Snaps[pid][0].X += 2000
		g.Snaps[pid][0].Y += 3500
	}
	f = Detect(g, DefaultParams)[0]
	if !slices.Contains(f.TagsBlue, TagOverextend) || slices.Contains(f.TagsRed, TagOverextend) {
		t.Errorf("overextended: blue %v red %v", f.TagsBlue, f.TagsRed)
	}
}
