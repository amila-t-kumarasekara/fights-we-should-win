// Package fights turns kills, snapshots and objectives into fights, pre-fight
// features and rule-based loss tags.
package fights

import (
	"fmt"
	"math"
	"sort"

	"github.com/amilak/fights-we-should-win/internal/grid"
)

// Params are the detector thresholds. Defaults follow the plan and are tuned at Gate 1.
type Params struct {
	JoinGapS      float64 // a kill joins a fight within this many seconds of its last kill
	JoinRadius    float64 // ...and within this distance of its centroid
	NearRadius    float64 // players within this distance of the centroid are participants
	PosMaxAgeS    float64 // positions older than this are not trusted
	ObjWindowS    float64 // objectives taken this long after the fight count toward its outcome
	ObjRadius     float64
	ObjValue      float64
	PreFightS     float64 // features are read this long before the first kill
	LateArrivalS  float64
	ShouldWinP    float64
	AheadGold     float64 // "ahead" for the fought-off-objective and overextended tags
	LiveObjRadius float64
	// OverextendDepth is how far past the river (in x+y map units, toward the
	// enemy base) the team's mean pre-fight position must be. The river is at 0
	// and the enemy base edge at about 7,270, so 3,600 is roughly halfway.
	OverextendDepth float64
	GiveUpWindowS   float64 // enemy epic objectives this long after the fight count as "given up"
	PickedBeforeS   float64 // a teammate death this long before the first kill explains being outnumbered
}

// DefaultParams are the starting thresholds from the plan.
var DefaultParams = Params{
	JoinGapS: 15, JoinRadius: 2500, NearRadius: 2500, PosMaxAgeS: 10,
	ObjWindowS: 30, ObjRadius: 3000, ObjValue: 1.5, PreFightS: 5,
	LateArrivalS: 5, ShouldWinP: 0.65, AheadGold: 1500, LiveObjRadius: 3000,
	OverextendDepth: 3600, GiveUpWindowS: 60, PickedBeforeS: 20,
}

// Kill, Objective, NPCEvent and Snap are the per-game inputs.
type Kill struct {
	T                      float64
	Killer, Victim         string
	KillerTeam, VictimTeam string
	Assists                []string
	KX, KY, VX, VY         float64
}

type Objective struct {
	T                     float64
	Type, Subtype, TeamID string
	X, Y                  float64
}

type NPCEvent struct {
	T     float64
	NPC   string
	Alive bool
	X, Y  float64
}

type Snap struct {
	T       float64
	X, Y    float64
	HasPos  bool
	NW, HP  float64
	Alive   bool
	Level   int
	LastUlt float64
}

// Game is everything the engine needs for one game.
type Game struct {
	ID, SeriesID string
	GameNo       int
	Blue, Red    string
	Kills        []Kill
	Objectives   []Objective
	NPC          []NPCEvent
	Snaps        map[string][]Snap // by player, sorted by T
	PlayerTeam   map[string]string
}

// Participant is one player's involvement in a fight.
type Participant struct {
	PlayerID, TeamID, Side string
	JoinedT                float64
	PreX, PreY             float64
	NW                     float64
	Level                  int
	Ult                    bool
	HP                     float64
	Died                   bool
	DiedT                  float64
	Kills                  int
	Near                   bool
	Involved               bool
}

// Features are the pre-fight features from blue's point of view.
type Features struct {
	GameMinute    float64
	NWDiff        float64
	NWTotal       float64
	LevelDiff     float64
	AliveBlue     int
	AliveRed      int
	NearBlue      int
	NearRed       int
	UltBlue       int
	UltRed        int
	HPBlue        float64
	HPRed         float64
	DrakesBlue    int
	DrakesRed     int
	SoulPointBlue bool
	SoulPointRed  bool
	TowersDiff    int
	ObjectiveUp   string
	Zone          string
	BlueHalf      bool
	Pit           bool
}

// Fight is one detected fight.
type Fight struct {
	ID           string
	No           int
	TStart, TEnd float64
	CX, CY       float64
	Zone, Kind   string
	Kills        []Kill
	BlueKills    int
	RedKills     int
	BlueObj      []string
	RedObj       []string
	BlueScore    float64
	RedScore     float64
	Outcome      string // blue, red or even
	Participants []Participant
	Features     Features
	TagsBlue     []string
	TagsRed      []string
}

// Tag identifiers and their labels.
const (
	TagOutnumbered = "outnumbered_start"
	TagLate        = "late_arrival"
	TagCarry       = "carry_caught_first"
	TagUlts        = "ults_down"
	TagOffObj      = "fought_off_objective"
	TagOverextend  = "overextended"
	TagGaveUpObj   = "objective_given_up"
	TagPicked      = "picked_before" // only ever alongside TagOutnumbered: it says why
)

// TagOrder lists every tag in display order.
var TagOrder = []string{TagOutnumbered, TagPicked, TagLate, TagCarry, TagUlts, TagOffObj, TagOverextend, TagGaveUpObj}

// epicObjectives are the neutral objectives the objective-given-up tag looks at.
var epicObjectives = map[string]bool{"drake": true, "elder": true, "baron": true, "herald": true, "atakhan": true}

var TagLabel = map[string]string{
	TagOutnumbered: "Outnumbered start",
	TagLate:        "Late arrival",
	TagCarry:       "Carry caught first",
	TagUlts:        "Ultimates down",
	TagOffObj:      "Fought off objective",
	TagOverextend:  "Overextended",
	TagGaveUpObj:   "Objective given up",
	TagPicked:      "Picked before the fight",
}

func killPos(k Kill) (float64, float64) {
	if k.VX != 0 || k.VY != 0 {
		return k.VX, k.VY
	}
	return k.KX, k.KY
}

type open struct {
	kills  []Kill
	last   float64
	sx, sy float64
}

func (o *open) centroid() (float64, float64) {
	n := float64(len(o.kills))
	return o.sx / n, o.sy / n
}

// Detect groups a game's kills into fights and fills participants, features,
// outcome and tags.
func Detect(g *Game, p Params) []Fight {
	kills := append([]Kill(nil), g.Kills...)
	sort.SliceStable(kills, func(i, j int) bool { return kills[i].T < kills[j].T })

	var opens []*open
	var groups []*open
	for _, k := range kills {
		x, y := killPos(k)
		var best *open
		bestD := math.MaxFloat64
		for _, o := range opens {
			if k.T-o.last > p.JoinGapS {
				continue
			}
			cx, cy := o.centroid()
			if d := dist(x, y, cx, cy); d <= p.JoinRadius && d < bestD {
				best, bestD = o, d
			}
		}
		if best == nil {
			best = &open{}
			opens = append(opens, best)
			groups = append(groups, best)
		}
		best.kills = append(best.kills, k)
		best.last = k.T
		best.sx += x
		best.sy += y
		// drop stale open fights
		live := opens[:0]
		for _, o := range opens {
			if k.T-o.last <= p.JoinGapS {
				live = append(live, o)
			}
		}
		opens = live
	}

	out := make([]Fight, 0, len(groups))
	for i, o := range groups {
		cx, cy := o.centroid()
		f := Fight{
			ID: fmt.Sprintf("%s-g%d-%02d", g.SeriesID, g.GameNo, i+1), No: i + 1,
			TStart: o.kills[0].T, TEnd: o.kills[len(o.kills)-1].T,
			CX: cx, CY: cy, Zone: Zone(cx, cy), Kills: o.kills,
		}
		build(g, &f, p)
		out = append(out, f)
	}
	return out
}

// at returns the latest snapshot at or before t.
func at(s []Snap, t float64) (Snap, bool) {
	i := sort.Search(len(s), func(i int) bool { return s[i].T > t })
	if i == 0 {
		return Snap{}, false
	}
	return s[i-1], true
}

func (g *Game) side(team string) string {
	switch team {
	case g.Blue:
		return "blue"
	case g.Red:
		return "red"
	}
	return ""
}

func build(g *Game, f *Fight, p Params) {
	t0 := f.TStart - p.PreFightS
	parts := map[string]*Participant{}
	get := func(pid string) *Participant {
		if pp, ok := parts[pid]; ok {
			return pp
		}
		team := g.PlayerTeam[pid]
		pp := &Participant{PlayerID: pid, TeamID: team, Side: g.side(team), JoinedT: math.Inf(1), HP: -1}
		parts[pid] = pp
		return pp
	}

	// Kills, involvement and kill score.
	for _, k := range f.Kills {
		scorer := g.side(k.KillerTeam)
		if v := g.side(k.VictimTeam); v != "" && (scorer == "" || scorer == v) {
			// executions or bad attribution: credit the victim's opponent
			if v == "blue" {
				scorer = "red"
			} else {
				scorer = "blue"
			}
		}
		if scorer == "blue" {
			f.BlueKills++
		} else if scorer == "red" {
			f.RedKills++
		}
		if k.Killer != "" && g.PlayerTeam[k.Killer] != "" {
			kp := get(k.Killer)
			kp.Kills++
			kp.Involved = true
			kp.JoinedT = math.Min(kp.JoinedT, k.T)
		}
		for _, a := range k.Assists {
			if g.PlayerTeam[a] == "" {
				continue
			}
			ap := get(a)
			ap.Involved = true
			ap.JoinedT = math.Min(ap.JoinedT, k.T)
		}
		if g.PlayerTeam[k.Victim] != "" {
			vp := get(k.Victim)
			vp.Involved = true
			if !vp.Died {
				vp.Died, vp.DiedT = true, k.T
			}
			vp.JoinedT = math.Min(vp.JoinedT, k.T)
		}
	}

	// Proximity participants and pre-fight state. depthSum/depthN collect each
	// side's pre-fight positions along the blue-to-red diagonal (x+y-MapSize).
	depthSum, depthN := map[string]float64{}, map[string]int{}
	for pid, snaps := range g.Snaps {
		team := g.PlayerTeam[pid]
		side := g.side(team)
		if side == "" {
			continue
		}
		pre, okPre := at(snaps, t0)
		// position at the moment of the first kill, if fresh enough
		startPos, okStart := at(snaps, f.TStart+0.5)
		aliveAtStart, okAlive := at(snaps, f.TStart-0.5)
		near := okStart && okAlive && aliveAtStart.Alive && startPos.HasPos &&
			f.TStart-startPos.T <= p.PosMaxAgeS &&
			dist(startPos.X, startPos.Y, f.CX, f.CY) <= p.NearRadius
		// first time near during the fight window
		joined := math.Inf(1)
		i := sort.Search(len(snaps), func(i int) bool { return snaps[i].T >= f.TStart-p.PosMaxAgeS })
		for ; i < len(snaps) && snaps[i].T <= f.TEnd; i++ {
			s := snaps[i]
			if s.HasPos && s.Alive && dist(s.X, s.Y, f.CX, f.CY) <= p.NearRadius {
				joined = math.Max(s.T, f.TStart-p.PosMaxAgeS)
				break
			}
		}
		pp, involved := parts[pid]
		if !involved && !near && math.IsInf(joined, 1) {
			continue
		}
		if !involved {
			pp = get(pid)
		}
		pp.Near = near
		if near {
			pp.JoinedT = math.Min(pp.JoinedT, f.TStart)
		}
		pp.JoinedT = math.Min(pp.JoinedT, joined)
		if okPre {
			pp.PreX, pp.PreY = pre.X, pre.Y
			pp.NW, pp.Level, pp.HP = pre.NW, pre.Level, pre.HP
			pp.Ult = pre.Alive && grid.UltReady(pre.Level, pre.LastUlt, t0)
			if pre.HasPos && pre.Alive && t0-pre.T <= p.PosMaxAgeS {
				depthSum[side] += pre.X + pre.Y - MapSize
				depthN[side]++
			}
		}
	}

	// Team-wide pre-fight features from blue's point of view.
	ft := &f.Features
	ft.GameMinute = f.TStart / 60
	ft.Zone = f.Zone
	ft.BlueHalf = Half(f.CX, f.CY) == "blue"
	ft.Pit = f.Zone == "dragon_pit" || f.Zone == "baron_pit"
	var nwB, nwR, lvB, lvR float64
	var nB, nR int
	topNW := map[string]string{}
	topNWVal := map[string]float64{}
	for pid, snaps := range g.Snaps {
		side := g.side(g.PlayerTeam[pid])
		s, ok := at(snaps, t0)
		if side == "" || !ok {
			continue
		}
		ult := s.Alive && grid.UltReady(s.Level, s.LastUlt, t0)
		if side == "blue" {
			nwB += s.NW
			lvB += float64(s.Level)
			nB++
			if s.Alive {
				ft.AliveBlue++
			}
			if ult {
				ft.UltBlue++
			}
		} else {
			nwR += s.NW
			lvR += float64(s.Level)
			nR++
			if s.Alive {
				ft.AliveRed++
			}
			if ult {
				ft.UltRed++
			}
		}
		if s.Alive && s.NW > topNWVal[side] {
			topNWVal[side], topNW[side] = s.NW, pid
		}
	}
	ft.NWDiff = nwB - nwR
	ft.NWTotal = nwB + nwR
	if nB > 0 && nR > 0 {
		ft.LevelDiff = lvB/float64(nB) - lvR/float64(nR)
	}
	var hpB, hpR []float64
	for _, pp := range parts {
		if !pp.Near {
			continue
		}
		hp := pp.HP
		if hp < 0 {
			hp = 1
		}
		if pp.Side == "blue" {
			ft.NearBlue++
			hpB = append(hpB, hp)
		} else if pp.Side == "red" {
			ft.NearRed++
			hpR = append(hpR, hp)
		}
	}
	ft.HPBlue, ft.HPRed = mean(hpB, 1), mean(hpR, 1)

	for _, o := range g.Objectives {
		if o.T >= f.TStart {
			continue
		}
		s := g.side(o.TeamID)
		switch o.Type {
		case "drake":
			if s == "blue" {
				ft.DrakesBlue++
			} else if s == "red" {
				ft.DrakesRed++
			}
		case "tower":
			if s == "blue" {
				ft.TowersDiff++
			} else if s == "red" {
				ft.TowersDiff--
			}
		}
	}
	ft.SoulPointBlue = ft.DrakesBlue == 3
	ft.SoulPointRed = ft.DrakesRed == 3
	ft.ObjectiveUp = liveObjectiveNear(g, t0, f.CX, f.CY, p.LiveObjRadius)

	// Outcome: kills plus objectives taken during or shortly after the fight.
	seen := map[string]bool{}
	for _, o := range g.Objectives {
		if o.T < f.TStart || o.T > f.TEnd+p.ObjWindowS {
			continue
		}
		if dist(o.X, o.Y, f.CX, f.CY) > p.ObjRadius {
			continue
		}
		s := g.side(o.TeamID)
		key := s + ":" + o.Type
		if s == "" || seen[key] {
			continue
		}
		seen[key] = true
		if s == "blue" {
			f.BlueObj = append(f.BlueObj, o.Type)
		} else {
			f.RedObj = append(f.RedObj, o.Type)
		}
	}
	f.BlueScore = float64(f.BlueKills) + p.ObjValue*float64(len(f.BlueObj))
	f.RedScore = float64(f.RedKills) + p.ObjValue*float64(len(f.RedObj))
	switch {
	case f.BlueScore > f.RedScore:
		f.Outcome = "blue"
	case f.RedScore > f.BlueScore:
		f.Outcome = "red"
	default:
		f.Outcome = "even"
	}

	// Participants list (stable order) and kind.
	var pb, pr int
	for _, pp := range parts {
		if math.IsInf(pp.JoinedT, 1) {
			pp.JoinedT = f.TStart
		}
		f.Participants = append(f.Participants, *pp)
		if pp.Side == "blue" {
			pb++
		} else if pp.Side == "red" {
			pr++
		}
	}
	sort.Slice(f.Participants, func(i, j int) bool {
		a, b := f.Participants[i], f.Participants[j]
		if a.Side != b.Side {
			return a.Side < b.Side
		}
		return a.PlayerID < b.PlayerID
	})
	nk := len(f.Kills)
	switch {
	case nk >= 3 || (nk == 2 && pb >= 3 && pr >= 3):
		f.Kind = "teamfight"
	case nk == 2:
		f.Kind = "skirmish"
	default:
		f.Kind = "pick"
	}

	// Loss tags, computed for each side; the UI shows them on that side's losses.
	firstDeath := ""
	for _, k := range f.Kills {
		if g.PlayerTeam[k.Victim] != "" {
			firstDeath = k.Victim
			break
		}
	}
	// Deaths shortly before the fight, by side, of players still dead at the first kill.
	pickedBefore := map[string]bool{}
	for _, k := range g.Kills {
		if k.T >= f.TStart || k.T < f.TStart-p.PickedBeforeS {
			continue
		}
		side := g.side(g.PlayerTeam[k.Victim])
		if side == "" {
			continue
		}
		if s, ok := at(g.Snaps[k.Victim], f.TStart-0.5); ok && s.Alive && s.T > k.T {
			continue // already respawned
		}
		pickedBefore[side] = true
	}
	// Epic objectives the enemy took during the fight or soon after, anywhere on the map.
	tookEpic := map[string]bool{}
	for _, o := range g.Objectives {
		if epicObjectives[o.Type] && o.T >= f.TStart && o.T <= f.TEnd+p.GiveUpWindowS {
			tookEpic[g.side(o.TeamID)] = true
		}
	}
	tags := func(side string) []string {
		var t []string
		enemy := "red"
		if side == "red" {
			enemy = "blue"
		}
		near, enemyNear, ult, enemyUlt := ft.NearBlue, ft.NearRed, ft.UltBlue, ft.UltRed
		lead := ft.NWDiff
		if side == "red" {
			near, enemyNear, ult, enemyUlt = enemyNear, near, enemyUlt, ult
			lead = -lead
		}
		if near < enemyNear {
			t = append(t, TagOutnumbered)
			if pickedBefore[side] {
				t = append(t, TagPicked)
			}
		}
		for _, pp := range parts {
			if pp.Side == side && pp.JoinedT > f.TStart+p.LateArrivalS {
				t = append(t, TagLate)
				break
			}
		}
		if firstDeath != "" && firstDeath == topNW[side] {
			t = append(t, TagCarry)
		}
		if ult <= enemyUlt-2 {
			t = append(t, TagUlts)
		}
		if lead > p.AheadGold && ft.ObjectiveUp == "" {
			t = append(t, TagOffObj)
		}
		if n := depthN[side]; lead > p.AheadGold && n > 0 {
			depth := depthSum[side] / float64(n)
			if side == "red" {
				depth = -depth
			}
			if depth >= p.OverextendDepth {
				t = append(t, TagOverextend)
			}
		}
		if tookEpic[enemy] {
			t = append(t, TagGaveUpObj)
		}
		return t
	}
	f.TagsBlue, f.TagsRed = tags("blue"), tags("red")
}

func mean(v []float64, def float64) float64 {
	if len(v) == 0 {
		return def
	}
	s := 0.0
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

// defaultNPCPos gives a fallback location when the feed did not report one.
func defaultNPCPos(typ string) (float64, float64) {
	switch typ {
	case "drake", "elder":
		return DragonPit[0], DragonPit[1]
	default:
		return BaronPit[0], BaronPit[1]
	}
}

// liveObjectiveNear returns the type of the nearest epic objective that was
// alive at time t within radius of (x, y), or "".
func liveObjectiveNear(g *Game, t, x, y, radius float64) string {
	state := map[string]NPCEvent{}
	for _, e := range g.NPC {
		if e.T > t {
			break
		}
		state[e.NPC] = e
	}
	best, bestD := "", math.MaxFloat64
	for id, e := range state {
		if !e.Alive {
			continue
		}
		typ := grid.ClassifyNPC(id)
		switch typ {
		case "drake", "elder", "baron", "herald", "grub", "atakhan":
		default:
			continue
		}
		nx, ny := e.X, e.Y
		if nx == 0 && ny == 0 {
			nx, ny = defaultNPCPos(typ)
		}
		if d := dist(x, y, nx, ny); d <= radius && d < bestD {
			best, bestD = typ, d
		}
	}
	return best
}
