// Package query is the single read layer behind the REST API, the MCP
// server and the coach agent, so all three always report the same numbers.
package query

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"fws/internal/fights"
	"fws/internal/model"
)

// ShouldWinP is the retrospective win estimate at which a lost fight counts as
// one the team should have won.
const ShouldWinP = 0.65

var ErrNotFound = errors.New("not found")

type Store struct {
	DB    *sql.DB
	Model *model.Model
}

// ---------- shared types ----------

type Reason struct {
	Feature string  `json:"feature"`
	Label   string  `json:"label"`
	Value   float64 `json:"value"`
	Contrib float64 `json:"contrib"` // log-odds toward this team
}

type FightRow struct {
	FightID      string    `json:"fight_id"`
	GameID       string    `json:"game_id"`
	SeriesID     string    `json:"series_id"`
	GameNo       int       `json:"game_no"`
	League       string    `json:"league"`
	Event        string    `json:"event"`
	Stage        string    `json:"stage"`
	Date         time.Time `json:"date"`
	TeamID       string    `json:"team_id"`
	TeamName     string    `json:"team_name"`
	OppID        string    `json:"opp_id"`
	OppName      string    `json:"opp_name"`
	Side         string    `json:"side"`
	Kind         string    `json:"kind"`
	TStart       float64   `json:"t_start"`
	TEnd         float64   `json:"t_end"`
	Zone         string    `json:"zone"`
	X            float64   `json:"x"`
	Y            float64   `json:"y"`
	PWin         float64   `json:"p_win"`
	Won          *bool     `json:"won"` // nil = even
	KillsFor     int       `json:"kills_for"`
	KillsAgainst int       `json:"kills_against"`
	Tags         []string  `json:"tags"`
	GameWon      bool      `json:"game_won"`
	ShouldWin    bool      `json:"should_win"` // favored (p >= 0.65) and lost
	Reasons      []Reason  `json:"reasons,omitempty"`
}

type FightFilter struct {
	TeamID    string  `json:"team_id,omitempty"`
	OppID     string  `json:"opponent_id,omitempty"`
	Outcome   string  `json:"outcome,omitempty"` // won, lost, even, any
	MinP      float64 `json:"min_p,omitempty"`
	MaxP      float64 `json:"max_p,omitempty"`
	Zone      string  `json:"zone,omitempty"`
	MinMinute float64 `json:"min_minute,omitempty"`
	MaxMinute float64 `json:"max_minute,omitempty"`
	Event     string  `json:"event,omitempty"` // substring of the event (split) name
	League    string  `json:"league,omitempty"`
	Year      int     `json:"year,omitempty"`
	Kind      string  `json:"kind,omitempty"` // teamfight (default), skirmish, pick, any
	Tag       string  `json:"tag,omitempty"`
	ShouldWin bool    `json:"should_win,omitempty"`
	LastN     int     `json:"last_n,omitempty"` // only the team's last N series
	Sort      string  `json:"sort,omitempty"`   // p_desc (default), date_desc, time
	Limit     int     `json:"limit,omitempty"`
}

// ---------- filter → SQL ----------

type where struct {
	parts []string
	args  []any
}

func (w *where) add(cond string, args ...any) {
	w.parts = append(w.parts, cond)
	w.args = append(w.args, args...)
}

func (w *where) sql() string {
	if len(w.parts) == 0 {
		return "TRUE"
	}
	return strings.Join(w.parts, " AND ")
}

func (f FightFilter) where() *where {
	w := &where{}
	w.add("tf.p_win IS NOT NULL")
	switch f.Kind {
	case "", "teamfight":
		w.add("tf.kind = 'teamfight'")
	case "any":
	default:
		w.add("tf.kind = ?", f.Kind)
	}
	if f.TeamID != "" {
		w.add("tf.team_id = ?", f.TeamID)
	}
	if f.OppID != "" {
		w.add("tf.opp_id = ?", f.OppID)
	}
	switch f.Outcome {
	case "won":
		w.add("tf.won = 1")
	case "lost":
		w.add("tf.won = 0")
	case "even":
		w.add("tf.won IS NULL")
	}
	if f.ShouldWin {
		w.add("tf.won = 0 AND tf.p_win >= ?", ShouldWinP)
	}
	if f.MinP > 0 {
		w.add("tf.p_win >= ?", f.MinP)
	}
	if f.MaxP > 0 && f.MaxP < 1 {
		w.add("tf.p_win <= ?", f.MaxP)
	}
	if f.Zone != "" {
		w.add("tf.zone = ?", f.Zone)
	}
	if f.MinMinute > 0 {
		w.add("tf.t_start >= ?", f.MinMinute*60)
	}
	if f.MaxMinute > 0 {
		w.add("tf.t_start < ?", f.MaxMinute*60)
	}
	if f.Event != "" {
		w.add("tf.event ILIKE ?", "%"+f.Event+"%")
	}
	if f.League != "" {
		w.add("tf.league = ?", f.League)
	}
	if f.Year > 0 {
		w.add("year(tf.scheduled_start) = ?", f.Year)
	}
	if f.Tag != "" {
		w.add("list_contains(string_split(tf.tags, ','), ?)", f.Tag)
	}
	if f.LastN > 0 && f.TeamID != "" {
		w.add(`tf.series_id IN (SELECT series_id FROM (
			SELECT DISTINCT series_id, scheduled_start FROM team_fights WHERE team_id = ?
			ORDER BY scheduled_start DESC LIMIT ?))`, f.TeamID, f.LastN)
	}
	return w
}

const fightCols = `tf.fight_id, tf.game_id, tf.series_id, tf.game_no, tf.league, tf.event, tf.stage,
	tf.scheduled_start, tf.team_id, coalesce(t1.name, tf.team_id), tf.opp_id, coalesce(t2.name, tf.opp_id),
	tf.side, tf.kind, tf.t_start, tf.t_end, tf.zone, tf.cx, tf.cy, tf.p_win, tf.won,
	tf.kills_for, tf.kills_against, coalesce(tf.tags, ''), coalesce(tf.game_won, false), tf.sign, coalesce(tf.contribs, '[]')`

const fightFrom = `FROM team_fights tf
	LEFT JOIN teams t1 ON t1.team_id = tf.team_id
	LEFT JOIN teams t2 ON t2.team_id = tf.opp_id`

func (s *Store) labels() map[string]string {
	if s.Model != nil {
		return s.Model.Labels
	}
	return nil
}

func scanFight(rows interface{ Scan(...any) error }, labels map[string]string, nReasons int) (FightRow, error) {
	var r FightRow
	var won sql.NullInt64
	var tags, contribs string
	var sign float64
	err := rows.Scan(&r.FightID, &r.GameID, &r.SeriesID, &r.GameNo, &r.League, &r.Event, &r.Stage,
		&r.Date, &r.TeamID, &r.TeamName, &r.OppID, &r.OppName, &r.Side, &r.Kind, &r.TStart, &r.TEnd,
		&r.Zone, &r.X, &r.Y, &r.PWin, &won, &r.KillsFor, &r.KillsAgainst, &tags, &r.GameWon, &sign, &contribs)
	if err != nil {
		return r, err
	}
	if won.Valid {
		b := won.Int64 == 1
		r.Won = &b
	}
	r.Tags = splitTags(tags)
	r.ShouldWin = r.Won != nil && !*r.Won && r.PWin >= ShouldWinP
	if nReasons > 0 {
		r.Reasons = reasons(contribs, sign, labels, nReasons)
	}
	return r, nil
}

func reasons(contribs string, sign float64, labels map[string]string, n int) []Reason {
	var cs []model.Contribution
	_ = json.Unmarshal([]byte(contribs), &cs)
	out := make([]Reason, 0, len(cs))
	for _, c := range cs {
		v := c.Value
		// Diff features flip sign for red's point of view.
		if sign < 0 && isDiff(c.Feature) {
			v = -v
		}
		out = append(out, Reason{Feature: c.Feature, Label: c.Label, Value: round(v, 2), Contrib: round(c.Contrib*sign, 3)})
	}
	sort.SliceStable(out, func(a, b int) bool { return math.Abs(out[a].Contrib) > math.Abs(out[b].Contrib) })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func isDiff(f string) bool {
	return strings.HasSuffix(f, "_diff") || strings.HasSuffix(f, "_diff_k") || f == "depth" || f == "nw_x_minute"
}

func splitTags(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, ",")
}

// FindFights lists fights from a team's point of view.
func (s *Store) FindFights(ctx context.Context, f FightFilter) ([]FightRow, error) {
	w := f.where()
	order := "tf.p_win DESC"
	switch f.Sort {
	case "date_desc":
		order = "tf.scheduled_start DESC, tf.game_no, tf.t_start"
	case "time":
		order = "tf.scheduled_start, tf.game_no, tf.t_start"
	}
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := fmt.Sprintf("SELECT %s %s WHERE %s ORDER BY %s LIMIT %d", fightCols, fightFrom, w.sql(), order, limit)
	rows, err := s.DB.QueryContext(ctx, q, w.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FightRow{}
	for rows.Next() {
		r, err := scanFight(rows, s.labels(), 3)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---------- teams ----------

type TeamSummary struct {
	TeamID        string   `json:"team_id"`
	Name          string   `json:"name"`
	Leagues       []string `json:"leagues"`
	Series        int      `json:"series"`
	Games         int      `json:"games"`
	Fights        int      `json:"fights"`
	Wins          int      `json:"wins"`
	WinRate       float64  `json:"win_rate"`
	ExpectedWins  float64  `json:"expected_wins"`
	FPAE          float64  `json:"fpae"`
	FPAEPer10     float64  `json:"fpae_per_10"`
	Favored       int      `json:"favored"`
	ShouldWinLost int      `json:"should_win_lost"`
	FavoredLoss   float64  `json:"favored_loss_rate"`
	LastPlayed    string   `json:"last_played"`
}

type TeamFilter struct {
	League string `json:"league,omitempty"`
	Event  string `json:"event,omitempty"`
	Year   int    `json:"year,omitempty"`
	Query  string `json:"query,omitempty"` // name search
	TeamID string `json:"team_id,omitempty"`
	LastN  int    `json:"last_n,omitempty"`
}

func (s *Store) Teams(ctx context.Context, tf TeamFilter) ([]TeamSummary, error) {
	f := FightFilter{League: tf.League, Event: tf.Event, Year: tf.Year, TeamID: tf.TeamID, LastN: tf.LastN}
	w := f.where()
	if tf.Query != "" {
		w.add("(t1.name ILIKE ? OR t1.other_names ILIKE ?)", "%"+tf.Query+"%", "%"+tf.Query+"%")
	}
	q := fmt.Sprintf(`SELECT tf.team_id, any_value(coalesce(t1.name, tf.team_id)),
		string_agg(DISTINCT tf.league, ','), count(DISTINCT tf.series_id), count(DISTINCT tf.game_id),
		count(*) FILTER (WHERE tf.won IS NOT NULL), coalesce(sum(tf.won), 0),
		coalesce(sum(tf.p_win) FILTER (WHERE tf.won IS NOT NULL), 0),
		count(*) FILTER (WHERE tf.p_win >= %[1]v AND tf.won IS NOT NULL),
		count(*) FILTER (WHERE tf.p_win >= %[1]v AND tf.won = 0),
		strftime(max(tf.scheduled_start), '%%Y-%%m-%%d')
		%[2]s WHERE %[3]s GROUP BY tf.team_id ORDER BY 2`, ShouldWinP, fightFrom, w.sql())
	rows, err := s.DB.QueryContext(ctx, q, w.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TeamSummary{}
	for rows.Next() {
		var t TeamSummary
		var leagues string
		if err := rows.Scan(&t.TeamID, &t.Name, &leagues, &t.Series, &t.Games, &t.Fights, &t.Wins,
			&t.ExpectedWins, &t.Favored, &t.ShouldWinLost, &t.LastPlayed); err != nil {
			return nil, err
		}
		t.Leagues = strings.Split(leagues, ",")
		sort.Strings(t.Leagues)
		t.FPAE = round(float64(t.Wins)-t.ExpectedWins, 2)
		t.ExpectedWins = round(t.ExpectedWins, 2)
		if t.Fights > 0 {
			t.WinRate = round(float64(t.Wins)/float64(t.Fights), 3)
			t.FPAEPer10 = round(10*t.FPAE/float64(t.Fights), 2)
		}
		if t.Favored > 0 {
			t.FavoredLoss = round(float64(t.ShouldWinLost)/float64(t.Favored), 3)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ResolveTeam finds a team ID from an ID or a (partial) name.
func (s *Store) ResolveTeam(ctx context.Context, idOrName string) (string, string, error) {
	var id, name string
	err := s.DB.QueryRowContext(ctx, `SELECT team_id, name FROM teams
		WHERE team_id = ? OR name ILIKE ? OR other_names ILIKE ?
		ORDER BY (team_id = ?) DESC, (lower(name) = lower(?)) DESC, length(name) LIMIT 1`,
		idOrName, "%"+idOrName+"%", "%"+idOrName+"%", idOrName, idOrName).Scan(&id, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", fmt.Errorf("team %q: %w", idOrName, ErrNotFound)
	}
	return id, name, err
}

func round(v float64, d int) float64 {
	p := math.Pow(10, float64(d))
	return math.Round(v*p) / p
}

// TagLabel gives the display label for a loss tag.
func TagLabel(t string) string {
	if l, ok := fights.TagLabels[t]; ok {
		return l
	}
	return t
}
