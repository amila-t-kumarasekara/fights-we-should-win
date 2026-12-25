// Package fights turns a replayed game into fights: it groups kills,
// finds participants, labels the outcome, computes setup features
// (blue side's point of view) and tags likely loss reasons.
package fights

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"fws/internal/grid"
	"fws/internal/mapgeo"
)

// Params are the detector thresholds. Defaults follow the plan; all are
// starting values to tune against hand-checked fights.
type Params struct {
	JoinWindowS     float64 // a kill joins a fight within this many seconds of its last kill
	JoinRadius      float64 // ...and this close to its centroid
	PresenceRadius  float64 // players this close to the centroid count as present
	ObjWindowS      float64 // objectives taken this soon after a fight count toward it
	ObjRadius       float64
	ObjWeight       float64
	EconLeadS       float64 // econ snapshot taken this long before the first kill
	LateArrivalS    float64
	OffObjRadius    float64
	SnapshotPadPreS float64
	SnapshotPadPost float64
}

var Default = Params{
	JoinWindowS: 15, JoinRadius: 2500, PresenceRadius: 2500,
	ObjWindowS: 30, ObjRadius: 3000, ObjWeight: 1.5,
	EconLeadS: 5, LateArrivalS: 5, OffObjRadius: 3000,
	SnapshotPadPreS: 15, SnapshotPadPost: 5,
}

type Participant struct {
	Slot        int
	PlayerID    string
	TeamID      string
	Side        string
	Kills       int
	Deaths      int
	Assists     int
	ArrivalT    float64 // first moment inside the fight radius
	NearAtStart bool
	NetWorth    float64 // at the econ snapshot
}

type Fight struct {
	ID         string
	GameID     string
	Seq        int
	TStart     float64
	TEnd       float64
	CX, CY     float64
	Zone       string
	Kind       string // teamfight, skirmish, pick
	KillsBlue  int    // kills scored by blue
	KillsRed   int
	ObjBlue    []string
	ObjRed     []string
	ScoreBlue  float64
	ScoreRed   float64
	Outcome    string // blue, red, even
	KillIdx    []int  // indexes into game.Kills
	Parts      []Participant
	NBlue      int // participants per side
	NRed       int
	Features   Features
	TagsBlue   []string
	TagsRed    []string
	FirstDeath string // player ID
}

// Features describe the opening from blue's point of view (blue minus red).
type Features struct {
	NWDiffK       float64 `json:"nw_diff_k"`
	LevelDiff     float64 `json:"level_diff"`
	AliveDiff     float64 `json:"alive_diff"`
	NearDiff      float64 `json:"near_diff"`
	UltDiff       float64 `json:"ult_diff"`
	HPDiff        float64 `json:"hp_diff"`
	Minute        float64 `json:"minute"`
	Depth         float64 `json:"depth"` // >0: fight on red's half
	ZonePit       float64 `json:"zone_pit"`
	ZoneRiver     float64 `json:"zone_river"`
	ZoneJungle    float64 `json:"zone_jungle"`
	ZoneBase      float64 `json:"zone_base"`
	ObjNear       float64 `json:"obj_near"`
	DrakeDiff     float64 `json:"drake_diff"`
	SoulPointDiff float64 `json:"soul_point_diff"`
	BaronBuffDiff float64 `json:"baron_buff_diff"`
	ElderBuffDiff float64 `json:"elder_buff_diff"`
	TowerDiff     float64 `json:"tower_diff"`
	// Raw context, not model inputs.
	NWBlue    float64 `json:"nw_blue"`
	NWRed     float64 `json:"nw_red"`
	NearBlue  int     `json:"near_blue"`
	NearRed   int     `json:"near_red"`
	UltsBlue  int     `json:"ults_blue"`
	UltsRed   int     `json:"ults_red"`
	AliveBlue int     `json:"alive_blue"`
	AliveRed  int     `json:"alive_red"`
}

// FeatureNames is the model input order. It must match training/train.py.
var FeatureNames = []string{
	"nw_diff_k", "level_diff", "alive_diff", "near_diff", "ult_diff", "hp_diff",
	"minute", "depth", "zone_pit", "zone_river", "zone_jungle", "zone_base",
	"obj_near", "drake_diff", "soul_point_diff", "baron_buff_diff", "elder_buff_diff", "tower_diff",
}

func (f Features) Vector() []float64 {
	return []float64{
		f.NWDiffK, f.LevelDiff, f.AliveDiff, f.NearDiff, f.UltDiff, f.HPDiff,
		f.Minute, f.Depth, f.ZonePit, f.ZoneRiver, f.ZoneJungle, f.ZoneBase,
		f.ObjNear, f.DrakeDiff, f.SoulPointDiff, f.BaronBuffDiff, f.ElderBuffDiff, f.TowerDiff,
	}
}

// Loss tags.
const (
	TagOutnumbered = "outnumbered_start"
	TagLate        = "late_arrival"
	TagCarryCaught = "carry_caught_first"
	TagUltsDown    = "ultimates_down"
	TagOffObj      = "fought_off_objective"
	TagIsolated    = "isolated_carry"
	TagBase        = "enemy_base"
	TagObjective   = "objective_conceded"
	TagBurst       = "two_early_deaths"
	TagPicked      = "picked_before"
	TagOverextend  = "overextended"
	TagGaveUpObj   = "objective_given_up"
)

var TagLabels = map[string]string{
	TagOutnumbered: "Outnumbered start",
	TagLate:        "Late arrival",
	TagCarryCaught: "Carry caught first",
	TagUltsDown:    "Ultimates down",
	TagOffObj:      "Fought off objective",
	TagIsolated:    "Isolated carry",
	TagBase:        "Inside enemy base",
	TagObjective:   "Objective conceded",
	TagBurst:       "Two early deaths",
	TagPicked:      "Picked before the fight",
	TagOverextend:  "Overextended",
	TagGaveUpObj:   "Epic objective given up",
}

var TagOrder = []string{TagOutnumbered, TagLate, TagCarryCaught, TagUltsDown, TagOffObj, TagIsolated, TagBase, TagObjective, TagBurst, TagPicked, TagOverextend, TagGaveUpObj}

type openFight struct {
	kills  []int
	sx, sy float64
	last   float64
}

func (o *openFight) centroid() (float64, float64) {
	n := float64(len(o.kills))
	return o.sx / n, o.sy / n
}

// Detect finds all fights (including picks and skirmishes) in a game.
func Detect(g *grid.Game, p Params) []*Fight {
	kills := g.Kills
	order := make([]int, len(kills))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return kills[order[a]].T < kills[order[b]].T })

	var open, done []*openFight
	for _, ki := range order {
		k := kills[ki]
		var best *openFight
		bestD := math.Inf(1)
		for _, o := range open {
			if k.T-o.last > p.JoinWindowS {
				continue
			}
			cx, cy := o.centroid()
			d := mapgeo.Dist(k.VictimPos.X, k.VictimPos.Y, cx, cy)
			if d <= p.JoinRadius && d < bestD {
				best, bestD = o, d
			}
		}
		if best == nil {
			best = &openFight{}
			open = append(open, best)
		}
		best.kills = append(best.kills, ki)
		best.sx += k.VictimPos.X
		best.sy += k.VictimPos.Y
		best.last = k.T
		// Retire stale fights.
		keep := open[:0]
		for _, o := range open {
			if k.T-o.last > p.JoinWindowS {
				done = append(done, o)
			} else {
				keep = append(keep, o)
			}
		}
		open = keep
	}
	done = append(done, open...)
	sort.Slice(done, func(a, b int) bool { return kills[done[a].kills[0]].T < kills[done[b].kills[0]].T })

	out := make([]*Fight, 0, len(done))
	for i, o := range done {
		f := build(g, o, p)
		f.Seq = i + 1
		f.ID = fmt.Sprintf("%s-%02d", shortID(g.ID), f.Seq)
		out = append(out, f)
	}
	return out
}

func shortID(id string) string {
	id = strings.ReplaceAll(id, "-", "")
	if len(id) > 10 {
		return id[:10]
	}
	return id
}

func sideOfSlot(s int) int {
	if s < 5 {
		return 0
	}
	return 1
}

func build(g *grid.Game, o *openFight, p Params) *Fight {
	cx, cy := o.centroid()
	f := &Fight{GameID: g.ID, CX: cx, CY: cy, Zone: mapgeo.ZoneOf(cx, cy), KillIdx: o.kills}
	f.TStart = g.Kills[o.kills[0]].T
	f.TEnd = g.Kills[o.kills[len(o.kills)-1]].T

	parts := map[int]*Participant{}
	part := func(s int) *Participant {
		if s < 0 {
			return nil
		}
		pp, ok := parts[s]
		if !ok {
			info := g.Players[s]
			pp = &Participant{Slot: s, PlayerID: info.ID, TeamID: info.TeamID, Side: info.Side, ArrivalT: math.Inf(1)}
			parts[s] = pp
		}
		return pp
	}
	for n, ki := range o.kills {
		k := g.Kills[ki]
		vs := g.SlotOf(k.VictimID)
		if v := part(vs); v != nil {
			v.Deaths++
			v.ArrivalT = math.Min(v.ArrivalT, k.T)
		}
		if n == 0 {
			f.FirstDeath = k.VictimID
		}
		killerSide := -1
		if ks := g.SlotOf(k.KillerID); ks >= 0 {
			kp := part(ks)
			kp.Kills++
			kp.ArrivalT = math.Min(kp.ArrivalT, k.T)
			killerSide = sideOfSlot(ks)
		} else if vs >= 0 {
			killerSide = 1 - sideOfSlot(vs) // execute: credit the enemy
		}
		switch killerSide {
		case 0:
			f.KillsBlue++
		case 1:
			f.KillsRed++
		}
		for _, a := range k.AssistIDs {
			if ap := part(g.SlotOf(a)); ap != nil {
				ap.Assists++
				ap.ArrivalT = math.Min(ap.ArrivalT, k.T)
			}
		}
	}

	// Presence from positions during the fight window.
	from := f.TStart - 10
	for i := range g.Snapshots {
		sn := &g.Snapshots[i]
		if sn.T < from {
			continue
		}
		if sn.T > f.TEnd {
			break
		}
		for s := 0; s < 10; s++ {
			ps := sn.P[s]
			if !ps.Known || !ps.Alive || g.Players[s].ID == "" {
				continue
			}
			if mapgeo.Dist(float64(ps.X), float64(ps.Y), cx, cy) <= p.PresenceRadius {
				pp := part(s)
				pp.ArrivalT = math.Min(pp.ArrivalT, math.Max(sn.T, from))
			}
		}
	}

	econ := g.SnapshotAt(f.TStart - p.EconLeadS)
	eng := g.SnapshotAt(f.TStart - 1)
	firstKill := g.Kills[o.kills[0]]
	fx, fy := firstKill.VictimPos.X, firstKill.VictimPos.Y

	var nearAtStart [2]int
	if eng != nil {
		for s := 0; s < 10; s++ {
			ps := eng.P[s]
			if ps.Known && ps.Alive && mapgeo.Dist(float64(ps.X), float64(ps.Y), fx, fy) <= p.PresenceRadius+500 {
				nearAtStart[sideOfSlot(s)]++
				part(s).NearAtStart = true
			}
		}
	}

	for s := 0; s < 10; s++ {
		pp, ok := parts[s]
		if !ok {
			continue
		}
		if math.IsInf(pp.ArrivalT, 1) {
			pp.ArrivalT = f.TStart
		}
		if econ != nil {
			pp.NetWorth = float64(econ.P[s].NetWorth)
		}
		f.Parts = append(f.Parts, *pp)
		if s < 5 {
			f.NBlue++
		} else {
			f.NRed++
		}
	}

	nk := len(o.kills)
	switch {
	case nk >= 3 || (nk >= 2 && f.NBlue >= 3 && f.NRed >= 3):
		f.Kind = "teamfight"
	case nk >= 2:
		f.Kind = "skirmish"
	default:
		f.Kind = "pick"
	}

	// Objectives right after the fight.
	seen := map[string]bool{}
	for _, ob := range g.Objectives {
		if ob.T < f.TStart || ob.T > f.TEnd+p.ObjWindowS || !ob.HasPos || ob.Type == "nexus" {
			continue
		}
		if mapgeo.Dist(ob.Pos.X, ob.Pos.Y, cx, cy) > p.ObjRadius {
			continue
		}
		key := ob.TeamID + "/" + ob.Type
		if seen[key] {
			continue
		}
		seen[key] = true
		name := ob.Type
		if ob.Subtype != "" {
			name += ":" + ob.Subtype
		}
		if ob.TeamID == g.BlueTeamID {
			f.ObjBlue = append(f.ObjBlue, name)
		} else if ob.TeamID == g.RedTeamID {
			f.ObjRed = append(f.ObjRed, name)
		}
	}
	f.ScoreBlue = float64(f.KillsBlue) + p.ObjWeight*float64(len(f.ObjBlue))
	f.ScoreRed = float64(f.KillsRed) + p.ObjWeight*float64(len(f.ObjRed))
	switch {
	case f.ScoreBlue > f.ScoreRed:
		f.Outcome = "blue"
	case f.ScoreRed > f.ScoreBlue:
		f.Outcome = "red"
	default:
		f.Outcome = "even"
	}

	f.Features = features(g, f, econ, eng, nearAtStart, p)
	f.TagsBlue = tags(g, f, 0, econ, p)
	f.TagsRed = tags(g, f, 1, econ, p)
	return f
}

func features(g *grid.Game, f *Fight, econ, eng *grid.Snapshot, near [2]int, p Params) Features {
	var x Features
	x.Minute = f.TStart / 60
	// Location features must not depend on how the fight ended: the kill
	// centroid drifts toward the loser's base as they die retreating. Use
	// where the first kill happened and where players stood beforehand.
	fk := g.Kills[f.KillIdx[0]]
	px, py := fk.VictimPos.X, fk.VictimPos.Y
	if econ != nil {
		var sx, sy float64
		var n int
		for s := 0; s < 10; s++ {
			ps := econ.P[s]
			if ps.Known && ps.Alive && mapgeo.Dist(float64(ps.X), float64(ps.Y), px, py) <= 3000 {
				sx += float64(ps.X)
				sy += float64(ps.Y)
				n++
			}
		}
		if n > 0 {
			px, py = sx/float64(n), sy/float64(n)
		}
	}
	x.Depth = (px + py - 14800) / 14800
	switch mapgeo.Group(mapgeo.ZoneOf(fk.VictimPos.X, fk.VictimPos.Y)) {
	case "pit":
		x.ZonePit = 1
	case "river":
		x.ZoneRiver = 1
	case "jungle":
		x.ZoneJungle = 1
	case "base":
		x.ZoneBase = 1
	}
	if econ != nil {
		var nw, lvl [2]float64
		var alive, ults [2]int
		for s := 0; s < 10; s++ {
			ps := econ.P[s]
			sd := sideOfSlot(s)
			nw[sd] += float64(ps.NetWorth)
			lvl[sd] += float64(ps.Level)
			if ps.Alive {
				alive[sd]++
				if ps.UltReady {
					ults[sd]++
				}
			}
		}
		x.NWBlue, x.NWRed = nw[0], nw[1]
		x.NWDiffK = (nw[0] - nw[1]) / 1000
		x.LevelDiff = (lvl[0] - lvl[1]) / 5
		x.UltsBlue, x.UltsRed = ults[0], ults[1]
		x.UltDiff = float64(ults[0] - ults[1])
		x.AliveBlue, x.AliveRed = alive[0], alive[1]
		x.ObjNear = boolF(objectiveNear(econ.NPC, px, py, p.OffObjRadius))
	}
	if eng != nil {
		var alive [2]int
		var hp [2]float64
		var hpn [2]int
		for s := 0; s < 10; s++ {
			ps := eng.P[s]
			sd := sideOfSlot(s)
			if ps.Alive {
				alive[sd]++
				if ps.Known && mapgeo.Dist(float64(ps.X), float64(ps.Y), fk.VictimPos.X, fk.VictimPos.Y) <= p.PresenceRadius+500 {
					hp[sd] += float64(ps.HPPct)
					hpn[sd]++
				}
			}
		}
		x.AliveDiff = float64(alive[0] - alive[1])
		x.AliveBlue, x.AliveRed = alive[0], alive[1]
		x.HPDiff = avg(hp[0], hpn[0]) - avg(hp[1], hpn[1])
	}
	x.NearBlue, x.NearRed = near[0], near[1]
	x.NearDiff = float64(near[0] - near[1])

	var drakes, towers [2]int
	var baron, elder [2]bool
	for _, ob := range g.Objectives {
		if ob.T >= f.TStart {
			break
		}
		sd := -1
		if ob.TeamID == g.BlueTeamID {
			sd = 0
		} else if ob.TeamID == g.RedTeamID {
			sd = 1
		}
		if sd < 0 {
			continue
		}
		switch ob.Type {
		case "drake":
			drakes[sd]++
		case "tower":
			towers[sd]++
		case "baron":
			if f.TStart-ob.T <= 180 {
				baron[sd] = true
			}
		case "elder":
			if f.TStart-ob.T <= 150 {
				elder[sd] = true
			}
		}
	}
	x.DrakeDiff = float64(drakes[0] - drakes[1])
	x.SoulPointDiff = boolF(drakes[0] >= 3) - boolF(drakes[1] >= 3)
	x.TowerDiff = float64(towers[0] - towers[1])
	x.BaronBuffDiff = boolF(baron[0]) - boolF(baron[1])
	x.ElderBuffDiff = boolF(elder[0]) - boolF(elder[1])
	return x
}

func objectiveNear(n grid.NPCStatus, x, y, r float64) bool {
	return minObjectiveDist(n, x, y) <= r
}

func minObjectiveDist(n grid.NPCStatus, x, y float64) float64 {
	d := math.Inf(1)
	if n.Dragon || n.Elder {
		d = math.Min(d, mapgeo.Dist(x, y, mapgeo.DragonPit[0], mapgeo.DragonPit[1]))
	}
	if n.Baron || n.Herald || n.Grubs {
		d = math.Min(d, mapgeo.Dist(x, y, mapgeo.BaronPit[0], mapgeo.BaronPit[1]))
	}
	if n.Atakhan && n.AtakhanPos != (grid.Pos{}) {
		d = math.Min(d, mapgeo.Dist(x, y, n.AtakhanPos.X, n.AtakhanPos.Y))
	}
	return d
}

func tags(g *grid.Game, f *Fight, side int, econ *grid.Snapshot, p Params) []string {
	var out []string
	enemy := 1 - side
	near := [2]int{f.Features.NearBlue, f.Features.NearRed}
	if near[side] < near[enemy] {
		out = append(out, TagOutnumbered)
		// Only attach a prior pick if the team actually started outnumbered.
		snap := g.SnapshotAt(f.TStart - 0.5)
		for _, k := range g.Kills {
			if k.T < f.TStart-20 || k.T >= f.TStart {
				continue
			}
			slot := g.SlotOf(k.VictimID)
			if slot < 0 || sideOfSlot(slot) != side {
				continue
			}
			if snap != nil && snap.T > k.T && snap.P[slot].Known && snap.P[slot].Alive {
				continue
			}
			out = append(out, TagPicked)
			break
		}
	}
	for _, pp := range f.Parts {
		if sideOfSlot(pp.Slot) == side && pp.ArrivalT > f.TStart+p.LateArrivalS {
			out = append(out, TagLate)
			break
		}
	}
	if econ != nil {
		carry, best := -1, float32(-1)
		for s := side * 5; s < side*5+5; s++ {
			if econ.P[s].Alive && econ.P[s].NetWorth > best {
				carry, best = s, econ.P[s].NetWorth
			}
		}
		if carry >= 0 && isolatedCarry(g, f, econ, carry, side) {
			out = append(out, TagIsolated)
		}
		if carry >= 0 && f.FirstDeath == g.Players[carry].ID {
			out = append(out, TagCarryCaught)
		}
		ults := [2]int{f.Features.UltsBlue, f.Features.UltsRed}
		if ults[side] <= ults[enemy]-2 {
			out = append(out, TagUltsDown)
		}
		lead := f.Features.NWBlue - f.Features.NWRed
		if side == 1 {
			lead = -lead
		}
		if lead > 1500 && overextended(f, side, econ) {
			out = append(out, TagOverextend)
		}
		d := minObjectiveDist(econ.NPC, f.CX, f.CY)
		if lead > 1000 && !math.IsInf(d, 1) && d > p.OffObjRadius {
			out = append(out, TagOffObj)
		}
	}
	if (side == 0 && f.Zone == mapgeo.ZoneRedBase) || (side == 1 && f.Zone == mapgeo.ZoneBlueBase) {
		out = append(out, TagBase)
	}
	if side == 0 && len(f.ObjRed) > 0 || side == 1 && len(f.ObjBlue) > 0 {
		out = append(out, TagObjective)
	}
	// Unlike the nearby objective tag, this includes cross-map trades and
	// never affects the model features or outcome.
	opponent := g.RedTeamID
	if side == 1 {
		opponent = g.BlueTeamID
	}
	for _, o := range g.Objectives {
		if opponent == "" || o.TeamID != opponent || o.T < f.TStart || o.T > f.TEnd+60 {
			continue
		}
		if o.Type == "drake" || o.Type == "elder" || o.Type == "baron" || o.Type == "herald" || o.Type == "atakhan" {
			out = append(out, TagGaveUpObj)
			break
		}
	}
	if len(f.KillIdx) >= 2 {
		a, b := g.Kills[f.KillIdx[0]], g.Kills[f.KillIdx[1]]
		if b.T-a.T <= 5 && g.SlotOf(a.VictimID) >= 0 && g.SlotOf(b.VictimID) >= 0 &&
			sideOfSlot(g.SlotOf(a.VictimID)) == side && sideOfSlot(g.SlotOf(b.VictimID)) == side {
			out = append(out, TagBurst)
		}
	}
	return out
}

// A carry death is reviewable as isolated only with known ally positions.
func isolatedCarry(g *grid.Game, f *Fight, sn *grid.Snapshot, carry, side int) bool {
	p := sn.P[carry]
	if !p.Known {
		return false
	}
	allies := 0
	for i := side * 5; i < side*5+5; i++ {
		q := sn.P[i]
		if i == carry || !q.Alive {
			continue
		}
		allies++
		if !q.Known || mapgeo.Dist(float64(p.X), float64(p.Y), float64(q.X), float64(q.Y)) <= 1400 {
			return false
		}
	}
	if allies == 0 {
		return false
	}
	for _, idx := range f.KillIdx {
		k := g.Kills[idx]
		if k.VictimID == g.Players[carry].ID && k.T <= f.TStart+5 {
			return true
		}
	}
	return false
}

func boolF(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func avg(sum float64, n int) float64 {
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

// Average participant depth at the economic snapshot, relative to their own base.
func overextended(f *Fight, side int, econ *grid.Snapshot) bool {
	depth, count := 0.0, 0
	for _, player := range f.Parts {
		if sideOfSlot(player.Slot) != side {
			continue
		}
		pos := econ.P[player.Slot]
		if !pos.Known || !pos.Alive || (pos.X == 0 && pos.Y == 0) {
			continue
		}
		depth += float64(pos.X+pos.Y) - 14870
		count++
	}
	if side == 1 {
		depth = -depth
	}
	return count > 0 && depth >= 3600*float64(count)
}
