package grid

import (
	"bufio"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	json "github.com/goccy/go-json"
	"github.com/klauspost/compress/zstd"
)

// PlayerInfo is static per game. Slots 0-4 are blue, 5-9 red.
type PlayerInfo struct {
	ID          string
	Name        string
	TeamID      string
	Side        string
	CharacterID string
	Character   string
}

// PlayerSnap is one player's state at one game second.
type PlayerSnap struct {
	X, Y     float32
	NetWorth float32
	HPPct    float32
	Level    uint8
	Alive    bool
	UltReady bool
	Known    bool // position has been seen at least once
}

// NPCStatus marks which major objectives are alive at a moment.
type NPCStatus struct {
	Dragon, Elder, Baron, Herald, Grubs, Atakhan bool
	AtakhanPos                                   Pos
}

type Snapshot struct {
	T   float64
	P   [10]PlayerSnap
	NPC NPCStatus
}

type Kill struct {
	T         float64
	KillerID  string // empty for executes (team-killed-player)
	VictimID  string
	AssistIDs []string
	KillerPos Pos
	VictimPos Pos
}

type ObjectiveEvent struct {
	T        float64
	Type     string // drake, elder, baron, herald, grub, atakhan, tower, inhibitor, nexus
	Subtype  string // e.g. infernal for drakes
	TeamID   string
	PlayerID string
	Pos      Pos
	HasPos   bool
}

type Game struct {
	ID         string
	SeriesID   string
	StartedAt  time.Time
	Players    [10]PlayerInfo
	NumPlayers [2]int // per side
	BlueTeamID string
	RedTeamID  string
	BlueName   string
	RedName    string
	WinnerID   string
	DurationS  float64
	Snapshots  []Snapshot
	Kills      []Kill
	Objectives []ObjectiveEvent
	Draft      []DraftAction
	RolledBack bool

	slot      map[string]int
	teamSide  map[string]string
	teamName  map[string]string
	cur       [10]PlayerSnap
	maxHP     [10]float32
	hp        [10]float32
	lvlObj    [10]int
	lvlEvents [10]int
	npcAlive  map[string]bool
	npcPos    map[string]Pos
	lastT     float64
	haveClock bool
}

// SlotOf returns the 0-9 slot of a player, or -1.
func (g *Game) SlotOf(playerID string) int {
	if s, ok := g.slot[playerID]; ok {
		return s
	}
	return -1
}

func (g *Game) TeamOfSlot(s int) string {
	if s < 5 {
		return g.BlueTeamID
	}
	return g.RedTeamID
}

// SnapshotAt returns the latest snapshot with T <= t (or the first one).
func (g *Game) SnapshotAt(t float64) *Snapshot {
	if len(g.Snapshots) == 0 {
		return nil
	}
	i := sort.Search(len(g.Snapshots), func(i int) bool { return g.Snapshots[i].T > t })
	if i == 0 {
		return &g.Snapshots[0]
	}
	return &g.Snapshots[i-1]
}

func newGame(id, seriesID string) *Game {
	return &Game{
		ID: id, SeriesID: seriesID,
		slot: map[string]int{}, teamSide: map[string]string{}, teamName: map[string]string{},
		npcAlive: map[string]bool{}, npcPos: map[string]Pos{},
	}
}

// ReadSeries streams one feed file and returns every game it saw, keyed by
// game ID, in start order.
func ReadSeries(path string) ([]*Game, error) {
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

	r := &replayer{games: map[string]*Game{}}
	sc := bufio.NewScanner(dec)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for sc.Scan() {
		var env Envelope
		if err := json.Unmarshal(sc.Bytes(), &env); err != nil {
			return nil, fmt.Errorf("%s: decode: %w", path, err)
		}
		for i := range env.Events {
			r.apply(&env, &env.Events[i])
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s: scan: %w", path, err)
	}
	return r.order, nil
}

type replayer struct {
	games map[string]*Game
	order []*Game
	cur   *Game
}

func (r *replayer) game(id, seriesID string) *Game {
	g, ok := r.games[id]
	if !ok {
		g = newGame(id, seriesID)
		r.games[id] = g
		r.order = append(r.order, g)
	}
	return g
}

func (r *replayer) apply(env *Envelope, ev *Event) {
	ss := ev.SeriesState
	if ss != nil && len(ss.Games) > 0 {
		var pick *GameState
		for i := range ss.Games {
			gs := &ss.Games[i]
			g := r.game(gs.ID, env.SeriesID)
			g.merge(gs, ev.IncludesFullState)
			if gs.Started != nil && *gs.Started && (gs.Finished == nil || !*gs.Finished) {
				pick = gs
			}
		}
		if pick == nil && len(ss.Games) == 1 {
			pick = &ss.Games[0]
		}
		if pick != nil {
			r.cur = r.games[pick.ID]
		}
	}
	g := r.cur
	if g == nil {
		return
	}
	if !g.haveClock && !g.StartedAt.IsZero() {
		g.lastT = env.OccurredAt.Sub(g.StartedAt).Seconds()
	}

	switch {
	case ev.Type == "series-!started-game":
		// Rollback of a game start: the game ID will not appear in meta/games.csv.
		for _, gs := range deltaGames(ev) {
			if rg, ok := r.games[gs]; ok {
				rg.RolledBack = true
			}
		}
	case ev.Type == "player-killed-player" || ev.Type == "team-killed-player":
		k := Kill{T: g.lastT, VictimID: ev.Target.ID}
		if ev.Actor.Type == "player" {
			k.KillerID = ev.Actor.ID
			if p := entityPos(ev.Actor.State); p != nil {
				k.KillerPos = *p
			}
		}
		if p := entityPos(ev.Target.State); p != nil {
			k.VictimPos = *p
		} else if s := g.SlotOf(k.VictimID); s >= 0 {
			k.VictimPos = Pos{float64(g.cur[s].X), float64(g.cur[s].Y)}
		}
		if k.KillerPos == (Pos{}) {
			k.KillerPos = k.VictimPos
		}
		k.AssistIDs = assisters(ev, k.KillerID)
		g.Kills = append(g.Kills, k)
	case ev.Type == "player-completed-increaseLevel":
		if s := g.SlotOf(ev.Actor.ID); s >= 0 {
			g.lvlEvents[s]++
			g.cur[s].Level = levelOf(g.lvlObj[s], g.lvlEvents[s])
		}
	case ev.Type == "team-won-game":
		g.WinnerID = ev.Actor.ID
	case strings.HasPrefix(ev.Type, "player-completed-") || strings.HasPrefix(ev.Type, "team-completed-"):
		action := strings.TrimPrefix(strings.TrimPrefix(ev.Type, "player-completed-"), "team-completed-")
		typ, sub := objectiveType(action)
		if typ == "" {
			break
		}
		o := ObjectiveEvent{T: g.lastT, Type: typ, Subtype: sub}
		if ev.Actor.Type == "player" {
			o.PlayerID = ev.Actor.ID
			if ev.Actor.State != nil {
				o.TeamID = ev.Actor.State.TeamID
			}
			if p := entityPos(ev.Actor.State); p != nil {
				o.Pos, o.HasPos = *p, true
			}
		} else {
			o.TeamID = ev.Actor.ID
		}
		if !o.HasPos {
			if p, ok := defaultObjectivePos(typ); ok {
				o.Pos, o.HasPos = p, true
			}
		}
		g.Objectives = append(g.Objectives, o)
	}
	g.record()
}

func deltaGames(ev *Event) []string {
	var ids []string
	if ev.SeriesStateDelta != nil {
		for _, gs := range ev.SeriesStateDelta.Games {
			ids = append(ids, gs.ID)
		}
	}
	return ids
}

func entityPos(s *EntityState) *Pos {
	if s == nil {
		return nil
	}
	if s.Game != nil && s.Game.Position != nil {
		return s.Game.Position
	}
	return s.Position
}

// assisters reads the players whose killAssistsGiven changed in this event.
func assisters(ev *Event, killer string) []string {
	d := ev.SeriesStateDelta
	if d == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		if id != "" && id != killer && id != ev.Target.ID && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, t := range d.Teams {
		for _, p := range t.Players {
			if p.KillAssistsGiven != nil {
				add(p.ID)
			}
		}
	}
	for _, gs := range d.Games {
		for _, t := range gs.Teams {
			for _, p := range t.Players {
				if p.KillAssistsGiven != nil {
					add(p.ID)
				}
			}
		}
	}
	return out
}

func objectiveType(action string) (string, string) {
	switch {
	case action == "slayElderDragon":
		return "elder", ""
	case strings.HasPrefix(action, "slay") && strings.HasSuffix(action, "Drake"):
		return "drake", strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(action, "slay"), "Drake"))
	case action == "slayBaron":
		return "baron", ""
	case action == "slayRiftHerald":
		return "herald", ""
	case action == "slayVoidGrub":
		return "grub", ""
	case strings.HasPrefix(action, "slay") && strings.HasSuffix(action, "Atakhan"):
		return "atakhan", strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(action, "slay"), "Atakhan"))
	case action == "destroyTower":
		return "tower", ""
	case action == "destroyFortifier":
		return "inhibitor", ""
	case action == "destroyNexus":
		return "nexus", ""
	}
	return "", ""
}

// Pit centres on Summoner's Rift, in game units.
var (
	DragonPit = Pos{9866, 4414}
	BaronPit  = Pos{5007, 10471}
)

func defaultObjectivePos(typ string) (Pos, bool) {
	switch typ {
	case "drake", "elder":
		return DragonPit, true
	case "baron", "herald", "grub":
		return BaronPit, true
	}
	return Pos{}, false
}

func levelOf(obj, events int) uint8 {
	n := obj
	if events > n {
		n = events
	}
	l := 1 + n
	if l > 18 {
		l = 18
	}
	return uint8(l)
}

func (g *Game) merge(gs *GameState, full bool) {
	if gs.StartedAt != nil && g.StartedAt.IsZero() {
		g.StartedAt = *gs.StartedAt
	}
	if gs.Clock != nil && gs.Clock.CurrentSeconds != nil {
		g.lastT = *gs.Clock.CurrentSeconds
		g.haveClock = true
	}
	if full && len(gs.DraftActions) > 0 {
		g.Draft = gs.DraftActions
	}
	if gs.Duration != nil {
		if d, err := parseISODuration(*gs.Duration); err == nil && d > 0 {
			g.DurationS = d
		}
	}
	for ti := range gs.Teams {
		t := &gs.Teams[ti]
		if t.Side != nil {
			g.teamSide[t.ID] = *t.Side
			if *t.Side == "blue" {
				g.BlueTeamID = t.ID
			} else if *t.Side == "red" {
				g.RedTeamID = t.ID
			}
		}
		if t.Name != nil {
			g.teamName[t.ID] = *t.Name
			if g.teamSide[t.ID] == "blue" {
				g.BlueName = *t.Name
			} else if g.teamSide[t.ID] == "red" {
				g.RedName = *t.Name
			}
		}
		if t.Won != nil && *t.Won {
			g.WinnerID = t.ID
		}
		side := g.teamSide[t.ID]
		for pi := range t.Players {
			p := &t.Players[pi]
			s, ok := g.slot[p.ID]
			if !ok {
				if side == "" {
					continue
				}
				si := 0
				if side == "red" {
					si = 1
				}
				if g.NumPlayers[si] >= 5 {
					continue
				}
				s = si*5 + g.NumPlayers[si]
				g.NumPlayers[si]++
				g.slot[p.ID] = s
				g.Players[s] = PlayerInfo{ID: p.ID, TeamID: t.ID, Side: side}
				g.cur[s].Alive = true
				g.cur[s].HPPct = 1
				g.cur[s].Level = 1
			}
			info := &g.Players[s]
			if p.Name != nil {
				info.Name = strings.TrimSpace(*p.Name)
			}
			if p.Character != nil && p.Character.Name != "" {
				info.Character, info.CharacterID = p.Character.Name, p.Character.ID
			}
			c := &g.cur[s]
			if p.Position != nil {
				c.X, c.Y, c.Known = float32(p.Position.X), float32(p.Position.Y), true
			}
			if p.NetWorth != nil {
				c.NetWorth = float32(*p.NetWorth)
			}
			if p.Alive != nil {
				c.Alive = *p.Alive
			}
			if p.MaxHealth != nil && *p.MaxHealth > 0 {
				g.maxHP[s] = float32(*p.MaxHealth)
			}
			if p.CurrentHealth != nil {
				g.hp[s] = float32(*p.CurrentHealth)
			}
			if p.CurrentHealth != nil || p.MaxHealth != nil {
				if g.maxHP[s] > 0 {
					h := g.hp[s] / g.maxHP[s]
					if h < 0 {
						h = 0
					}
					if h > 1 {
						h = 1
					}
					c.HPPct = h
				}
			}
			for _, a := range p.Abilities {
				if strings.HasSuffix(a.ID, "-r") && a.Ready != nil {
					c.UltReady = *a.Ready
				}
			}
			for _, o := range p.Objectives {
				if o.ID == "increaseLevel" && o.CompletionCount != nil {
					g.lvlObj[s] = *o.CompletionCount
				}
			}
			c.Level = levelOf(g.lvlObj[s], g.lvlEvents[s])
		}
	}
	for _, n := range gs.NonPlayerCharacters {
		if n.Alive != nil {
			g.npcAlive[n.ID] = *n.Alive
		}
		if n.Position != nil {
			g.npcPos[n.ID] = *n.Position
		}
	}
}

func (g *Game) npcStatus() NPCStatus {
	var st NPCStatus
	for id, alive := range g.npcAlive {
		if !alive {
			continue
		}
		switch {
		case id == "elderDragon":
			st.Elder = true
		case strings.HasSuffix(id, "Drake"):
			st.Dragon = true
		case id == "baron":
			st.Baron = true
		case id == "riftHerald":
			st.Herald = true
		case strings.HasPrefix(id, "voidGrub"):
			st.Grubs = true
		case strings.HasSuffix(id, "Atakhan"):
			st.Atakhan = true
			st.AtakhanPos = g.npcPos[id]
		}
	}
	return st
}

// record stores the current state as the snapshot for the current second,
// overwriting an earlier snapshot from the same second.
func (g *Game) record() {
	if g.NumPlayers[0] == 0 && g.NumPlayers[1] == 0 {
		return
	}
	s := Snapshot{T: g.lastT, P: g.cur, NPC: g.npcStatus()}
	n := len(g.Snapshots)
	if n > 0 && g.Snapshots[n-1].T >= s.T {
		if g.Snapshots[n-1].T == s.T {
			g.Snapshots[n-1] = s
		}
		// Clock went backwards (pause/restore): keep the earlier snapshot.
		return
	}
	g.Snapshots = append(g.Snapshots, s)
}

// parseISODuration parses durations like PT40M32.691S.
func parseISODuration(s string) (float64, error) {
	if !strings.HasPrefix(s, "PT") {
		return 0, fmt.Errorf("bad duration %q", s)
	}
	s = s[2:]
	var total float64
	num := ""
	for _, r := range s {
		switch r {
		case 'H', 'M', 'S':
			var v float64
			if _, err := fmt.Sscan(num, &v); err != nil {
				return 0, err
			}
			total += v * map[rune]float64{'H': 3600, 'M': 60, 'S': 1}[r]
			num = ""
		default:
			num += string(r)
		}
	}
	return total, nil
}

// IndexRoster indexes Players by ID; used by synthetic games built
// without replaying a feed.
func (g *Game) IndexRoster() {
	g.slot = map[string]int{}
	for s, p := range g.Players {
		if p.ID != "" {
			g.slot[p.ID] = s
		}
	}
}
