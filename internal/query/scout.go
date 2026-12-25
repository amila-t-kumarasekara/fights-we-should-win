package query

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"fws/internal/mapgeo"
)

// ScoutFilter applies to the opponent. Pick order is independent of map side.
type ScoutFilter struct {
	Team, Opponent, Patch, Order, Side, Champion, Status string
	Game, Last                                           int
	HeadToHead, MeetingsOnly                             bool
	Challenge                                            string
	Reveal                                               bool
}

type Record struct {
	Games  int `json:"games"`
	Wins   int `json:"wins"`
	Losses int `json:"losses"`
	Even   int `json:"even"`
}
type Example struct {
	ID   string  `json:"id"`
	Date string  `json:"date"`
	Game int     `json:"game"`
	Zone string  `json:"zone"`
	Time float64 `json:"time"`
	Won  *bool   `json:"won"`
}
type Pattern struct {
	Name string `json:"name"`
	Record
	Examples []Example `json:"examples"`
}
type Meeting struct {
	ID   string `json:"id"`
	Date string `json:"date"`
}
type Reveal struct {
	Picks   []string `json:"picks"`
	Bans    []string `json:"bans"`
	Against []string `json:"against"`
	First   bool     `json:"first"`
	Record
	Examples []Example `json:"examples"`
}
type Advice struct {
	Title    string    `json:"title"`
	Evidence string    `json:"evidence"`
	Action   string    `json:"action"`
	Examples []Example `json:"examples"`
}
type JunglePoint struct {
	Mark int     `json:"mark"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zone string  `json:"zone"`
}
type Rotation struct {
	Date    string        `json:"date"`
	Game    int           `json:"game"`
	Side    string        `json:"side"`
	Route   []JunglePoint `json:"route"`
	Nearby  *int          `json:"nearby"`
	Secured bool          `json:"secured"`
}
type Scout struct {
	Rotations []Rotation `json:"rotations"`
	Record
	Patches  []string  `json:"patches"`
	Series   int       `json:"series"`
	Meetings []Meeting `json:"meetings"`
	Target   *Meeting  `json:"target,omitempty"`
	Actual   *Reveal   `json:"actual,omitempty"`
	Openers  []Pattern `json:"openers"`
	First    []Pattern `json:"first"`
	Bans     []Pattern `json:"bans"`
	Pairs    []Pattern `json:"pairs"`
	Players  []Pattern `json:"players"`
	Picks    []Pattern `json:"picks"`
	Zones    []Pattern `json:"zones"`
	Advice   []Advice  `json:"advice"`
}

type draftGame struct {
	rotation                      Rotation
	id, series, patch, side       string
	date                          time.Time
	first, sawPick                bool
	picks, bans, against, players []string
	allPicks                      []string
	locked                        bool
	fights                        []Example
}

func (g *draftGame) matches(f ScoutFilter) bool {
	if len(g.picks) != 5 || f.Patch != "" && g.patch != f.Patch ||
		f.Side != "" && g.side != f.Side || f.Order == "first" && !g.first || f.Order == "second" && g.first {
		return false
	}
	if f.Champion == "" {
		return true
	}
	banned := slices.Contains(g.against, f.Champion)
	switch f.Status {
	case "banned":
		return banned
	case "picked":
		return slices.Contains(g.picks, f.Champion)
	case "open":
		return !g.locked && !banned && !slices.Contains(g.bans, f.Champion)
	}
	return true
}

func (s *Store) Champions(ctx context.Context) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT DISTINCT champion FROM draft WHERE champion <> '' ORDER BY 1")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// A single census of games. Fetching actions, rosters and fights separately
// prevents the cross-product of many-to-many joins from inflating counts.
func (s *Store) draftGames(ctx context.Context, f ScoutFilter, before time.Time, target string) ([]*draftGame, error) {
	w := where{}
	w.add("? IN (g.blue_team_id,g.red_team_id)", f.Opponent)
	if f.HeadToHead || target != "" {
		w.add("? IN (g.blue_team_id,g.red_team_id)", f.Team)
	}
	if !before.IsZero() {
		w.add("s.scheduled_start < ?", before)
	}
	if target != "" {
		w.add("g.game_id = ?", target)
	}
	limit := f.Last
	if limit < 1 || limit > 100 {
		limit = 10
	}
	base := `WITH eligible AS (
 SELECT g.game_id, g.game_no,g.series_id,g.patch,s.scheduled_start,g.blue_team_id,
 dense_rank() OVER (ORDER BY s.scheduled_start DESC,g.series_id) AS recency
 FROM games g JOIN series s USING(series_id) WHERE ` + w.sql() + `),
 sample AS (SELECT * FROM eligible WHERE recency <= ? AND (game_no=? OR ?=0)) `
	args := append(w.args, limit, f.Game, f.Game)
	byID := map[string]*draftGame{}
	var games []*draftGame
	queries := []string{
		`SELECT game_id,series_id,patch,scheduled_start,blue_team_id,d.team_id,d.action,d.champion
 FROM sample JOIN draft d USING(game_id) ORDER BY scheduled_start DESC,game_id,seq`,
		`SELECT game_id, player_name FROM sample JOIN roster USING(game_id) WHERE team_id=? ORDER BY game_id, player_id`,
		`SELECT game_id,fight_id,sample.game_no,zone,t_start,won FROM sample JOIN team_fights tf USING(game_id)
 WHERE tf.team_id=? AND tf.kind='teamfight' ORDER BY sample.scheduled_start DESC,game_id,t_start`,
	}
	// Older caches still work without early observations.
	var setup bool
	if err := s.DB.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name='rotation')").Scan(&setup); err != nil {
		return nil, err
	}
	if setup {
		queries = append(queries, `SELECT game_id,game_no,mark,x,y,nearby,secured FROM sample JOIN rotation USING(game_id)
        WHERE team_id=? ORDER BY game_id,mark`)
	}
	for i, q := range queries {
		params := args
		if i > 0 {
			params = append(params, f.Opponent)
		}
		rows, err := s.DB.QueryContext(ctx, base+q, params...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			switch i {
			case 0:
				var series, patch, blue, team, action, name string
				var date time.Time
				if err = rows.Scan(&id, &series, &patch, &date, &blue, &team, &action, &name); err != nil {
					break
				}
				g := byID[id]
				if g == nil {
					g = &draftGame{id: id, series: series, patch: patch, date: date, side: "red"}
					if blue == f.Opponent {
						g.side = "blue"
					}
					byID[id] = g
					games = append(games, g)
				}
				switch {
				case action == "pick":
					g.allPicks = append(g.allPicks, name)
					if len(g.picks) == 0 && team == f.Opponent && !g.sawPick {
						g.first = true
					}
					g.sawPick = true
					if team == f.Opponent {
						g.picks = append(g.picks, name)
					}
				case action == "ban" && team == f.Opponent:
					g.bans = append(g.bans, name)
				case action == "ban":
					g.against = append(g.against, name)
				}
			case 1:
				var name string
				if err = rows.Scan(&id, &name); err == nil && byID[id] != nil {
					g := byID[id]
					g.players = append(g.players, name)
				}
			case 3:
				var p JunglePoint
				var number, near int
				var got bool
				if err = rows.Scan(&id, &number, &p.Mark, &p.X, &p.Y, &near, &got); err != nil {
					break
				}
				if g := byID[id]; g != nil {
					g.rotation.Date = g.date.Format("2006-01-02")
					g.rotation.Side = g.side
					g.rotation.Game = number
					if p.Mark == 0 {
						g.rotation.Nearby = &near
						g.rotation.Secured = got
					} else {
						p.Zone = mapgeo.ZoneOf(p.X, p.Y)
						g.rotation.Route = append(g.rotation.Route, p)
					}
				}
			case 2:
				var e Example
				var won sql.NullInt64
				if err = rows.Scan(&id, &e.ID, &e.Game, &e.Zone, &e.Time, &won); err != nil {
					break
				}
				if won.Valid {
					v := won.Int64 == 1
					e.Won = &v
				}
				if g := byID[id]; g != nil {
					e.Date = g.date.Format("2006-01-02")
					g.fights = append(g.fights, e)
				}
			}
			if err != nil {
				rows.Close()
				return nil, err
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	// A previously played champion is unavailable even if nobody bans it.
	if f.Champion != "" && f.Status == "open" {
		rows, err := s.DB.QueryContext(ctx, base+`SELECT DISTINCT s.game_id FROM sample s
 JOIN games prev ON prev.series_id=s.series_id AND prev.game_no<s.game_no
 JOIN draft d ON d.game_id=prev.game_id WHERE d.action='pick' AND d.champion=?`, append(args, f.Champion)...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			if g := byID[id]; g != nil {
				g.locked = true
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return games, nil
}

func (r *Record) add(fights []Example) {
	r.Games++
	for _, e := range fights {
		switch {
		case e.Won == nil:
			r.Even++
		case *e.Won:
			r.Wins++
		default:
			r.Losses++
		}
	}
}

type patterns map[string]*Pattern

func (m patterns) add(key string, fights []Example) {
	p := m[key]
	if p == nil {
		p = &Pattern{Name: key, Examples: []Example{}}
		m[key] = p
	}
	p.add(fights)
	// Keep examples of opposite outcomes for film review.
	for _, e := range fights {
		if len(p.Examples) < 3 {
			p.Examples = append(p.Examples, e)
			continue
		}
		if e.Won == nil {
			continue
		}
		found := false
		for _, ex := range p.Examples {
			if ex.Won != nil && *ex.Won == *e.Won {
				found = true
			}
		}
		if !found {
			for i, ex := range p.Examples {
				if ex.Won == nil || i == 2 {
					p.Examples[i] = e
					break
				}
			}
		}
	}
}
func (m patterns) ranked() []Pattern {
	out := make([]Pattern, 0, len(m))
	for _, p := range m {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Games != out[j].Games {
			return out[i].Games > out[j].Games
		}
		a, b := out[i], out[j]
		if a.Wins+a.Losses != b.Wins+b.Losses {
			return a.Wins+a.Losses > b.Wins+b.Losses
		}
		return a.Name < b.Name
	})
	return out
}

func pairs(m patterns, names []string, fights []Example) {
	sorted := slices.Clone(names)
	sort.Strings(sorted)
	for i, a := range sorted {
		for _, b := range sorted[i+1:] {
			m.add(a+" + "+b, fights)
		}
	}
}

func (r *Scout) summarize(games []*draftGame, f ScoutFilter) {
	opens, first, bans, picks, duos, players, zones := patterns{}, patterns{}, patterns{}, patterns{}, patterns{}, patterns{}, patterns{}
	series := map[string]bool{}
	r.Patches = []string{}
	for _, g := range games {
		if !slices.Contains(r.Patches, g.patch) {
			r.Patches = append(r.Patches, g.patch)
		}
		if !g.matches(f) {
			continue
		}
		series[g.series] = true
		if g.rotation.Game > 0 {
			r.Rotations = append(r.Rotations, g.rotation)
		}
		r.Record.add(g.fights)
		opens.add(strings.Join(g.picks[:2], " → "), g.fights)
		first.add(g.picks[0], g.fights)
		for _, name := range g.picks {
			picks.add(name, g.fights)
		}
		for _, name := range g.bans {
			bans.add(name, g.fights)
		}
		pairs(duos, g.picks, g.fights)
		pairs(players, g.players, g.fights)
		byZone := map[string][]Example{}
		for _, e := range g.fights {
			byZone[e.Zone] = append(byZone[e.Zone], e)
		}
		for z, events := range byZone {
			zones.add(z, events)
		}
	}
	r.Series = len(series)
	r.Openers, r.First, r.Bans, r.Picks = opens.ranked(), first.ranked(), bans.ranked(), picks.ranked()
	r.Pairs, r.Players, r.Zones = duos.ranked(), players.ranked(), zones.ranked()
}

func (s *Store) Scouting(ctx context.Context, f ScoutFilter) (*Scout, error) {
	if f.Team == "" || f.Opponent == "" || f.Team == f.Opponent || f.Game < 0 || f.Game > 5 ||
		!slices.Contains([]string{"", "first", "second"}, f.Order) || !slices.Contains([]string{"", "blue", "red"}, f.Side) ||
		!slices.Contains([]string{"", "banned", "open", "picked"}, f.Status) || f.Reveal && f.Challenge == "" {
		return nil, ErrFilter
	}
	r := &Scout{Meetings: []Meeting{}, Advice: []Advice{}}
	cutoff, err := s.meetings(ctx, r, &f)
	if err != nil {
		return nil, err
	}
	if f.MeetingsOnly {
		return r, nil
	}
	games, err := s.draftGames(ctx, f, cutoff, "")
	if err != nil {
		return nil, err
	}
	r.summarize(games, f)
	r.suggest(games, f)
	return r, nil
}

var ErrFilter = errors.New("invalid team or analysis parameters")

func (s *Store) meetings(ctx context.Context, r *Scout, f *ScoutFilter) (time.Time, error) {
	var cutoff time.Time
	rows, err := s.DB.QueryContext(ctx, `SELECT g.game_id,s.scheduled_start FROM games g JOIN series s USING(series_id)
 WHERE g.game_no=1 AND ? IN (blue_team_id,red_team_id) AND ? IN (blue_team_id,red_team_id)
 ORDER BY s.scheduled_start DESC,g.game_id`, f.Team, f.Opponent)
	if err != nil {
		return cutoff, err
	}
	defer rows.Close()
	for rows.Next() {
		var m Meeting
		var d time.Time
		if err := rows.Scan(&m.ID, &d); err != nil {
			return cutoff, err
		}
		m.Date = d.Format("2006-01-02")
		r.Meetings = append(r.Meetings, m)
		if m.ID == f.Challenge {
			r.Target = &m
			cutoff = d
		}
	}
	if err := rows.Err(); err != nil {
		return cutoff, err
	}
	if f.Challenge != "" {
		if r.Target == nil {
			return cutoff, ErrNotFound
		}
		f.Game = 1
		f.HeadToHead = true
		if f.Reveal {
			actual, err := s.draftGames(ctx, *f, time.Time{}, f.Challenge)
			if err != nil {
				return cutoff, err
			}
			if len(actual) != 1 || len(actual[0].picks) < 2 {
				return cutoff, ErrNotFound
			}
			a := actual[0]
			r.Actual = &Reveal{Picks: a.picks, Bans: a.bans, Against: a.against, First: a.first, Examples: a.fights}
			r.Actual.Record.add(a.fights)
		}
	}
	return cutoff, nil
}

// A sort tie is not evidence in favor of the first listed pair.
func leaders(ranked []Pattern) []Pattern {
	if len(ranked) == 0 {
		return nil
	}
	end := 1
	for end < len(ranked) && ranked[end].Games == ranked[0].Games {
		end++
	}
	return ranked[:end]
}

func (r *Scout) suggest(games []*draftGame, filter ScoutFilter) {
	add := func(title string, p Pattern, evidence, action string) {
		r.Advice = append(r.Advice, Advice{title, evidence, action, p.Examples})
	}
	if top := leaders(r.Openers); len(top) > 1 {
		p := top[0]
		p.Examples = []Example{}
		for _, pair := range top {
			if len(pair.Examples) > 0 {
				p.Examples = append(p.Examples, pair.Examples[0])
			}
			if len(p.Examples) == 3 {
				break
			}
		}
		add("Compare tied openers", p, fmt.Sprintf("%d pairs tied at %d of %d drafts each.", len(top), p.Games, r.Games), "No clear favorite. Compare the options before committing a ban.")
	} else if len(r.Openers) > 0 {
		p := r.Openers[0]
		priority := strings.Split(p.Name, " → ")[0]
		// When the coach filters on this first pick, evaluate its ban
		// alternative with the same non-champion filters and cutoff.
		if filter.Champion == priority {
			filter.Champion = ""
		}
		fallback := patterns{}
		banned := 0
		for _, g := range games {
			if g.matches(filter) && slices.Contains(g.against, priority) {
				fallback.add(strings.Join(g.picks[:2], " → "), g.fights)
				banned++
			}
		}
		action := "Scrim a response to " + p.Name + ". No matching games show a ban on " + priority + "."
		alternatives := leaders(fallback.ranked())
		if len(alternatives) > 1 {
			action = fmt.Sprintf("With %s banned, %d pairs tied at %d of %d games each. No clear fallback.", priority, len(alternatives), alternatives[0].Games, banned)
		} else if len(alternatives) == 1 {
			alt := alternatives[0]
			action = fmt.Sprintf("When %s was banned against them, they opened %s in %d of %d games. Prepare for both pairs.", priority, alt.Name, alt.Games, banned)
			if len(alt.Examples) > 0 && len(p.Examples) > 0 {
				p.Examples = []Example{p.Examples[0], alt.Examples[0]}
			}
		}
		add("Rehearse the opener", p, fmt.Sprintf("%s opened %d of %d drafts.", p.Name, p.Games, r.Games), action)
	}
	if top := leaders(r.Bans); len(top) > 1 {
		add("Check potential bans", Pattern{Examples: []Example{}}, fmt.Sprintf("%d champions tied at %d of %d games each.", len(top), top[0].Games, r.Games), "Compare their bans and protect a backup for any priority pick.")
	} else if len(r.Bans) > 0 {
		p := r.Bans[0]
		add("Protect a backup pick", p, fmt.Sprintf("They banned %s in %d of %d games.", p.Name, p.Games, r.Games),
			"Set a substitute for "+p.Name+" before locking the rest of your composition.")
	}
	if len(r.Zones) > 0 {
		z := r.Zones[0]
		for _, x := range r.Zones {
			if x.Wins+x.Losses+x.Even > z.Wins+z.Losses+z.Even {
				z = x
			}
		}
		name := strings.ReplaceAll(z.Name, "_", " ")
		move := "Rehearse a grouped entry and name the first player to check vision."
		if strings.Contains(name, "pit") || name == "river" {
			move = "Assign an early vision sweep and a second river entrance before committing."
		}
		if strings.Contains(name, "base") {
			move = "Set a disengage call before diving and track the next minion wave."
		}
		add("Prepare for "+name, z, fmt.Sprintf("Across %d games here they won %d, lost %d and tied %d fights.", z.Games, z.Wins, z.Losses, z.Even), move)
	}
}
