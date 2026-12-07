package grid

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

type player struct {
	id, name, teamID string
	champID, champ   string
	x, y             float64
	hasPos           bool
	netWorth         float64
	hp, maxHP        float64
	hasHP            bool
	alive            bool
	level            int
	lastUlt          float64
	// last emitted snapshot, for de-duplication
	lastSnapT  float64
	lastSnapNW float64
	lastSnapX  float64
	lastSnapY  float64
	lastAlive  bool
	lastLevel  int
	emitted    bool
}

type npc struct {
	id, typ string
	alive   bool
	x, y    float64
	hasPos  bool
}

type team struct {
	id, name, side string
	won            bool
}

type game struct {
	id         string
	seq        int
	startedAt  time.Time
	clockSec   float64
	clockSeen  time.Time
	hasClock   bool
	finished   bool
	rolledBack bool
	players    map[string]*player
	teams      map[string]*team
	teamOrder  []string
	npcs       map[string]*npc
	structs    map[string]*npc
	draftSeen  map[string]bool
}

// Replayer replays one series feed.
type Replayer struct {
	res   *SeriesResult
	games map[string]*game
	order []string
	cur   *game
	valid bool
	now   time.Time
}

// ReplayFile streams a .jsonl.zst feed and returns its normalized records.
func ReplayFile(path string) (*SeriesResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dec, err := zstd.NewReader(f, zstd.WithDecoderConcurrency(1))
	if err != nil {
		return nil, err
	}
	defer dec.Close()
	return Replay(dec)
}

// Replay replays an uncompressed JSON Lines stream.
func Replay(r io.Reader) (*SeriesResult, error) {
	rp := &Replayer{
		res:   &SeriesResult{Undo: map[string]int{}},
		games: map[string]*game{},
		valid: true,
	}
	br := bufio.NewReaderSize(r, 1<<20)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 1 {
			var env Envelope
			if jerr := json.Unmarshal(line, &env); jerr != nil {
				return nil, fmt.Errorf("envelope %d: %w", rp.res.Envelopes+1, jerr)
			}
			rp.envelope(&env)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	rp.finish()
	return rp.res, nil
}

func (rp *Replayer) envelope(env *Envelope) {
	rp.res.Envelopes++
	if rp.res.SeriesID == "" {
		rp.res.SeriesID = env.SeriesID
	}
	rp.now = env.OccurredAt
	for i := range env.Events {
		rp.res.Events++
		rp.event(&env.Events[i])
	}
}

func (rp *Replayer) game(id string) *game {
	g, ok := rp.games[id]
	if !ok {
		g = &game{
			id:        id,
			players:   map[string]*player{},
			teams:     map[string]*team{},
			npcs:      map[string]*npc{},
			structs:   map[string]*npc{},
			draftSeen: map[string]bool{},
		}
		rp.games[id] = g
		rp.order = append(rp.order, id)
	}
	return g
}

// t returns the current game time in seconds, with sub-second precision taken
// from occurredAt since the clock value last changed.
func (rp *Replayer) t(g *game) float64 {
	if g.hasClock {
		frac := rp.now.Sub(g.clockSeen).Seconds()
		if frac < 0 {
			frac = 0
		}
		if frac > 0.999 {
			frac = 0.999
		}
		return g.clockSec + frac
	}
	if !g.startedAt.IsZero() {
		return math.Max(0, rp.now.Sub(g.startedAt).Seconds())
	}
	return 0
}

func (rp *Replayer) event(ev *Event) {
	if strings.Contains(ev.Type, "-!") {
		rp.res.Undo[ev.Type]++
	}
	var touched []touch
	if ev.SeriesState != nil {
		if ev.SeriesState.Valid != nil {
			rp.valid = *ev.SeriesState.Valid
		}
		touched = rp.merge(ev.SeriesState)
	}
	g := rp.cur
	if g == nil {
		return
	}
	t := rp.t(g)

	switch ev.Type {
	case "series-!started-game":
		id := ev.Target.ID
		if gg, ok := rp.games[id]; ok {
			gg.rolledBack = true
		} else {
			g.rolledBack = true
		}
		return
	case "player-used-ability":
		if strings.HasSuffix(ev.Target.ID, "-r") {
			if p := g.players[ev.Actor.ID]; p != nil {
				p.lastUlt = t
			}
		}
	case "player-killed-player":
		rp.kill(g, ev, t)
	case "player-!killed-player":
		// Undo the most recent matching kill.
		for i := len(rp.res.Kills) - 1; i >= 0; i-- {
			k := rp.res.Kills[i]
			if k.GameID == g.id && k.KillerID == ev.Actor.ID && k.VictimID == ev.Target.ID {
				rp.res.Kills = append(rp.res.Kills[:i], rp.res.Kills[i+1:]...)
				break
			}
		}
	case "team-!picked-character", "team-!banned-character":
		for i := len(rp.res.Draft) - 1; i >= 0; i-- {
			d := rp.res.Draft[i]
			if d.GameID == g.id && d.TeamID == ev.Actor.ID && d.ChampionID == ev.Target.ID {
				rp.res.Draft = append(rp.res.Draft[:i], rp.res.Draft[i+1:]...)
				break
			}
		}
	case "player-killed-ATierNPC", "player-killed-STierNPC":
		rp.objective(g, ev, t, ClassifyNPC(ev.Target.ID), ev.Target.ID)
		rp.npcEvent(g, ev.Target.ID, t, false)
	case "game-respawned-ATierNPC", "game-respawned-STierNPC":
		rp.npcEvent(g, ev.Target.ID, t, true)
	case "player-destroyed-tower", "team-destroyed-tower":
		rp.objective(g, ev, t, "tower", ev.Target.ID)
	case "player-destroyed-fortifier", "team-destroyed-fortifier":
		rp.objective(g, ev, t, "inhibitor", ev.Target.ID)
	case "player-destroyed-base", "team-destroyed-base":
		rp.objective(g, ev, t, "nexus", ev.Target.ID)
	}

	for _, tc := range touched {
		if tc.g != g {
			continue
		}
		rp.snapshot(g, tc.p, t, ev.Type == "player-killed-player" || ev.Type == "game-respawned-player")
	}
}

type touch struct {
	g *game
	p *player
}

func ClassifyNPC(id string) string {
	l := strings.ToLower(id)
	switch {
	case strings.Contains(l, "elder"):
		return "elder"
	case strings.Contains(l, "drake") || strings.Contains(l, "dragon"):
		return "drake"
	case strings.Contains(l, "baron"):
		return "baron"
	case strings.Contains(l, "herald"):
		return "herald"
	case strings.Contains(l, "grub") || strings.Contains(l, "voidgrub") || strings.Contains(l, "horde"):
		return "grub"
	case strings.Contains(l, "atakhan"):
		return "atakhan"
	}
	return l
}

func (rp *Replayer) merge(ss *SeriesState) []touch {
	var touched []touch
	for i := range ss.Games {
		gs := &ss.Games[i]
		if gs.ID == "" {
			continue
		}
		g := rp.game(gs.ID)
		rp.cur = g
		if gs.SequenceNumber != nil {
			g.seq = *gs.SequenceNumber
		}
		if gs.StartedAt != nil {
			g.startedAt = *gs.StartedAt
		}
		if gs.Finished != nil {
			g.finished = *gs.Finished
		}
		if gs.Clock != nil && gs.Clock.CurrentSeconds != nil {
			if !g.hasClock || *gs.Clock.CurrentSeconds != g.clockSec {
				g.clockSec = *gs.Clock.CurrentSeconds
				g.clockSeen = rp.now
				g.hasClock = true
			}
		}
		for j := range gs.Teams {
			ts := &gs.Teams[j]
			tm, ok := g.teams[ts.ID]
			if !ok {
				tm = &team{id: ts.ID}
				g.teams[ts.ID] = tm
				g.teamOrder = append(g.teamOrder, ts.ID)
			}
			if ts.Name != nil {
				tm.name = *ts.Name
			}
			if ts.Side != nil {
				tm.side = *ts.Side
			}
			if ts.Won != nil {
				tm.won = *ts.Won
			}
			for k := range ts.Players {
				ps := &ts.Players[k]
				p, ok := g.players[ps.ID]
				if !ok {
					p = &player{id: ps.ID, alive: true, level: 1, lastUlt: -1, hp: -1}
					g.players[ps.ID] = p
				}
				p.teamID = ts.ID
				if mergePlayer(p, ps) {
					touched = append(touched, touch{g, p})
				}
			}
		}
		for j := range gs.NonPlayerCharacters {
			ns := &gs.NonPlayerCharacters[j]
			n, ok := g.npcs[ns.ID]
			if !ok {
				n = &npc{id: ns.ID}
				g.npcs[ns.ID] = n
			}
			if ns.Type != nil {
				n.typ = *ns.Type
			}
			if ns.Alive != nil {
				n.alive = *ns.Alive
			}
			if ns.Position != nil {
				n.x, n.y, n.hasPos = ns.Position.X, ns.Position.Y, true
			}
		}
		for j := range gs.Structures {
			st := &gs.Structures[j]
			n, ok := g.structs[st.ID]
			if !ok {
				n = &npc{id: st.ID}
				g.structs[st.ID] = n
			}
			if st.Position != nil {
				n.x, n.y, n.hasPos = st.Position.X, st.Position.Y, true
			}
		}
		for _, da := range gs.DraftActions {
			if g.draftSeen[da.ID] || da.Draftable.ID == "" {
				continue
			}
			g.draftSeen[da.ID] = true
			rp.res.Draft = append(rp.res.Draft, Draft{
				GameID: g.id, Seq: da.SequenceNumber, TeamID: da.Drafter.ID,
				Action: da.Type, ChampionID: da.Draftable.ID, ChampionName: da.Draftable.Name,
			})
		}
	}
	return touched
}

// mergePlayer merges a partial player state; reports whether anything that
// feeds a snapshot changed.
func mergePlayer(p *player, ps *PlayerState) bool {
	changed := false
	if ps.Name != nil {
		p.name = *ps.Name
	}
	if ps.Character != nil && ps.Character.ID != "" {
		p.champID, p.champ = ps.Character.ID, ps.Character.Name
	}
	if ps.Position != nil {
		p.x, p.y, p.hasPos = ps.Position.X, ps.Position.Y, true
		changed = true
	}
	if ps.NetWorth != nil {
		p.netWorth = *ps.NetWorth
		changed = true
	}
	if ps.Alive != nil {
		p.alive = *ps.Alive
		changed = true
	}
	if ps.CurrentHealth != nil {
		p.hp = math.Max(0, *ps.CurrentHealth)
		p.hasHP = true
		changed = true
	}
	if ps.MaxHealth != nil && *ps.MaxHealth > 0 {
		p.maxHP = *ps.MaxHealth
	}
	for _, o := range ps.Objectives {
		if o.ID == "increaseLevel" && o.CompletionCount != nil {
			p.level = 1 + *o.CompletionCount
			changed = true
		}
	}
	return changed
}

func (rp *Replayer) snapshot(g *game, p *player, t float64, force bool) {
	if p.emitted && !force && p.alive == p.lastAlive && p.level == p.lastLevel &&
		t-p.lastSnapT < 1.0 && math.Abs(p.netWorth-p.lastSnapNW) < 1 &&
		math.Hypot(p.x-p.lastSnapX, p.y-p.lastSnapY) < 300 {
		return
	}
	hp := -1.0
	if p.hasHP && p.maxHP > 0 {
		hp = math.Min(1, p.hp/p.maxHP)
	}
	if !p.alive {
		hp = 0
	}
	rp.res.Snapshots = append(rp.res.Snapshots, Snapshot{
		GameID: g.id, T: t, PlayerID: p.id, TeamID: p.teamID,
		X: p.x, Y: p.y, HasPos: p.hasPos, NetWorth: p.netWorth, HPPct: hp,
		Alive: p.alive, Level: p.level, LastUltT: p.lastUlt,
		UltReady: UltReady(p.level, p.lastUlt, t),
	})
	p.emitted = true
	p.lastSnapT, p.lastSnapNW, p.lastSnapX, p.lastSnapY = t, p.netWorth, p.x, p.y
	p.lastAlive, p.lastLevel = p.alive, p.level
}

func (rp *Replayer) kill(g *game, ev *Event, t float64) {
	killer, victim := g.players[ev.Actor.ID], g.players[ev.Target.ID]
	k := Kill{GameID: g.id, T: t, KillerID: ev.Actor.ID, VictimID: ev.Target.ID}
	if killer != nil {
		k.KillerTeam, k.KX, k.KY = killer.teamID, killer.x, killer.y
	}
	if victim != nil {
		k.VictimTeam, k.VX, k.VY = victim.teamID, victim.x, victim.y
	}
	if d := ev.SeriesStateDelta; d != nil {
		for _, gs := range d.Games {
			if gs.ID != g.id {
				continue
			}
			for _, ts := range gs.Teams {
				for _, ps := range ts.Players {
					if ps.KillAssistsGiven != nil && ps.ID != k.KillerID {
						k.Assists = append(k.Assists, ps.ID)
					}
				}
			}
		}
	}
	rp.res.Kills = append(rp.res.Kills, k)
}

func (rp *Replayer) objective(g *game, ev *Event, t float64, typ, sub string) {
	o := Objective{GameID: g.id, T: t, Type: typ, Subtype: sub}
	switch ev.Actor.Type {
	case "player":
		o.PlayerID = ev.Actor.ID
		if p := g.players[ev.Actor.ID]; p != nil {
			o.TeamID, o.X, o.Y = p.teamID, p.x, p.y
		}
	case "team":
		o.TeamID = ev.Actor.ID
	}
	if n := g.npcs[sub]; n != nil && n.hasPos {
		o.X, o.Y = n.x, n.y
	} else if s := g.structs[sub]; s != nil && s.hasPos {
		o.X, o.Y = s.x, s.y
	}
	rp.res.Objectives = append(rp.res.Objectives, o)
}

func (rp *Replayer) npcEvent(g *game, id string, t float64, alive bool) {
	e := NPCEvent{GameID: g.id, T: t, NPCID: id, Alive: alive}
	if n := g.npcs[id]; n != nil && n.hasPos {
		e.X, e.Y = n.x, n.y
	}
	rp.res.NPCEvents = append(rp.res.NPCEvents, e)
}

func (rp *Replayer) finish() {
	rp.res.Valid = rp.valid
	rolled := map[string]bool{}
	for _, id := range rp.order {
		g := rp.games[id]
		gi := GameInfo{GameID: id, SeriesID: rp.res.SeriesID, Seq: g.seq, DurationS: g.clockSec,
			Finished: g.finished, RolledBack: g.rolledBack}
		for _, tid := range g.teamOrder {
			tm := g.teams[tid]
			switch tm.side {
			case "blue":
				gi.BlueTeam = tid
			case "red":
				gi.RedTeam = tid
			}
			if tm.won {
				gi.Winner = tid
			}
		}
		rp.res.Games = append(rp.res.Games, gi)
		if g.rolledBack {
			rolled[id] = true
			continue
		}
		for _, p := range g.players {
			side := ""
			if tm := g.teams[p.teamID]; tm != nil {
				side = tm.side
			}
			rp.res.Roster = append(rp.res.Roster, RosterEntry{GameID: id, PlayerID: p.id, PlayerName: p.name,
				TeamID: p.teamID, Side: side, ChampionID: p.champID, ChampionName: p.champ})
		}
	}
	if len(rolled) == 0 {
		return
	}
	rp.res.Snapshots = filter(rp.res.Snapshots, func(s Snapshot) bool { return !rolled[s.GameID] })
	rp.res.Kills = filter(rp.res.Kills, func(s Kill) bool { return !rolled[s.GameID] })
	rp.res.Objectives = filter(rp.res.Objectives, func(s Objective) bool { return !rolled[s.GameID] })
	rp.res.NPCEvents = filter(rp.res.NPCEvents, func(s NPCEvent) bool { return !rolled[s.GameID] })
	rp.res.Draft = filter(rp.res.Draft, func(s Draft) bool { return !rolled[s.GameID] })
}

func filter[T any](in []T, keep func(T) bool) []T {
	out := in[:0]
	for _, v := range in {
		if keep(v) {
			out = append(out, v)
		}
	}
	return out
}
