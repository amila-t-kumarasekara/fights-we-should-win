package grid

// Records emitted by the replay. One SeriesResult per feed file.

type Snapshot struct {
	GameID   string
	T        float64 // game seconds
	PlayerID string
	TeamID   string
	X, Y     float64
	HasPos   bool
	NetWorth float64
	HPPct    float64 // -1 when unknown
	Alive    bool
	Level    int
	LastUltT float64 // -1 when the ultimate was never cast
	UltReady bool    // estimated, see UltReady()
}

type Kill struct {
	GameID     string
	T          float64
	KillerID   string
	VictimID   string
	KillerTeam string
	VictimTeam string
	Assists    []string
	KX, KY     float64
	VX, VY     float64
}

type Objective struct {
	GameID   string
	T        float64
	Type     string // drake, elder, baron, herald, grub, atakhan, tower, inhibitor, nexus
	Subtype  string // e.g. oceanDrake, blue-turret-top-1
	TeamID   string // team that took it
	PlayerID string
	X, Y     float64
}

type NPCEvent struct {
	GameID string
	T      float64
	NPCID  string
	Alive  bool
	X, Y   float64
}

type Draft struct {
	GameID       string
	Seq          int
	TeamID       string
	Action       string
	ChampionID   string
	ChampionName string
}

type RosterEntry struct {
	GameID       string
	PlayerID     string
	PlayerName   string
	TeamID       string
	Side         string
	ChampionID   string
	ChampionName string
}

type GameInfo struct {
	GameID     string
	SeriesID   string
	Seq        int
	BlueTeam   string
	RedTeam    string
	Winner     string
	DurationS  float64
	Finished   bool
	RolledBack bool
}

type SeriesResult struct {
	SeriesID   string
	Valid      bool
	Games      []GameInfo
	Roster     []RosterEntry
	Draft      []Draft
	Snapshots  []Snapshot
	Kills      []Kill
	Objectives []Objective
	NPCEvents  []NPCEvent
	Envelopes  int
	Events     int
	Undo       map[string]int // counts of "!" event types seen
}

// UltCooldown is a coarse estimate of an ultimate's cooldown by champion level
// (rank 1/2/3). GRID only reports ready=false when an ultimate is cast and never
// reports when it comes back, so readiness has to be estimated.
func UltCooldown(level int) float64 {
	switch {
	case level >= 16:
		return 80
	case level >= 11:
		return 100
	default:
		return 120
	}
}

// UltReady estimates whether a player's ultimate is available at time t.
func UltReady(level int, lastUlt, t float64) bool {
	if level < 6 {
		return false
	}
	return lastUlt < 0 || t-lastUlt >= UltCooldown(level)
}
