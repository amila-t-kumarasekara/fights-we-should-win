// Package query is the single read layer over the DuckDB cache. The REST API
// and the MCP server both call it, so the UI and agents always see the same numbers.
package query

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/amilak/fights-we-should-win/internal/fights"
	"github.com/amilak/fights-we-should-win/internal/model"
)

// ShouldWinP is the pre-fight win chance above which a lost fight is "should-win".
const ShouldWinP = 0.65

// Q runs queries against a read-only DuckDB.
type Q struct {
	DB *sql.DB
}

func New(db *sql.DB) *Q { return &Q{DB: db} }

// ---------- teams ----------

// TeamSummary is one team's fight record.
type TeamSummary struct {
	TeamID        string  `json:"team_id"`
	Name          string  `json:"name"`
	Leagues       string  `json:"leagues"`
	Series        int     `json:"series"`
	Games         int     `json:"games"`
	Fights        int     `json:"fights"`
	Won           int     `json:"won"`
	Lost          int     `json:"lost"`
	WinRate       float64 `json:"win_rate"`
	Expected      float64 `json:"expected_wins"`
	FPAE          float64 `json:"fpae"`
	FPAEPerGame   float64 `json:"fpae_per_game"`
	ShouldWinLost int     `json:"should_win_lost"`
	Favored       int     `json:"favored"`
	LastPlayed    string  `json:"last_played"`
}

// Scope narrows team-level aggregates.
type Scope struct {
	League string `json:"league,omitempty"`
	Split  string `json:"split,omitempty"`  // event name, e.g. "LCS - Split 3 2026"
	Year   string `json:"year,omitempty"`   // e.g. "2026"
	LastN  int    `json:"last_n,omitempty"` // only the team's last N series
}

func (s Scope) where(alias string, args *[]any) string {
	var w []string
	if s.League != "" {
		w = append(w, alias+"league = ?")
		*args = append(*args, s.League)
	}
	if s.Split != "" {
		w = append(w, alias+"split = ?")
		*args = append(*args, s.Split)
	}
	if s.Year != "" {
		w = append(w, alias+"split LIKE ?")
		*args = append(*args, "%"+s.Year+"%")
	}
	if len(w) == 0 {
		return "TRUE"
	}
	return strings.Join(w, " AND ")
}

const teamAgg = `
  count(DISTINCT tf.series_id) AS series, count(DISTINCT tf.game_id) AS games,
  count(*) FILTER (WHERE result <> 'even') AS fights,
  count(*) FILTER (WHERE result = 'won') AS won,
  count(*) FILTER (WHERE result = 'lost') AS lost,
  coalesce(sum(p_win) FILTER (WHERE result <> 'even'), 0) AS expected,
  coalesce(sum(CASE result WHEN 'won' THEN 1 - p_win WHEN 'lost' THEN -p_win END), 0) AS fpae,
  count(*) FILTER (WHERE result = 'lost' AND p_win >= ?) AS sw_lost,
  count(*) FILTER (WHERE result <> 'even' AND p_win >= ?) AS favored,
  strftime(max(tf.date), '%Y-%m-%d') AS last_played`

// lastNFilter restricts to a team's last N series when n > 0.
func lastNFilter(n int, teamCol string, args *[]any) string {
	if n <= 0 {
		return "TRUE"
	}
	*args = append(*args, n)
	return fmt.Sprintf(`tf.series_id IN (
	  SELECT series_id FROM (SELECT DISTINCT tf2.series_id, tf2.date FROM team_fights tf2 WHERE tf2.team_id = %s)
	  ORDER BY date DESC LIMIT ?)`, teamCol)
}

func scanTeam(r interface{ Scan(...any) error }, t *TeamSummary, withHead bool) error {
	dest := []any{}
	if withHead {
		dest = append(dest, &t.TeamID, &t.Name, &t.Leagues)
	}
	var last sql.NullString
	dest = append(dest, &t.Series, &t.Games, &t.Fights, &t.Won, &t.Lost, &t.Expected, &t.FPAE, &t.ShouldWinLost, &t.Favored, &last)
	if err := r.Scan(dest...); err != nil {
		return err
	}
	t.LastPlayed = last.String
	if t.Fights > 0 {
		t.WinRate = float64(t.Won) / float64(t.Fights)
	}
	if t.Games > 0 {
		t.FPAEPerGame = t.FPAE / float64(t.Games)
	}
	return nil
}

// ListTeams returns every team with teamfights in scope, optionally filtered by name.
func (q *Q) ListTeams(ctx context.Context, sc Scope, name string) ([]TeamSummary, error) {
	args := []any{ShouldWinP, ShouldWinP}
	where := sc.where("tf.", &args)
	nameW := "TRUE"
	if name != "" {
		nameW = "(t.name ILIKE ? OR t.other_names ILIKE ?)"
		args = append(args, "%"+name+"%", "%"+name+"%")
	}
	rows, err := q.DB.QueryContext(ctx, `SELECT tf.team_id, t.name, string_agg(DISTINCT tf.league, ', ' ORDER BY tf.league), `+teamAgg+`
		FROM team_fights tf JOIN teams t ON t.team_id = tf.team_id
		WHERE tf.kind = 'teamfight' AND `+where+` AND `+nameW+`
		GROUP BY tf.team_id, t.name ORDER BY fpae DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TeamSummary
	for rows.Next() {
		var t TeamSummary
		if err := scanTeam(rows, &t, true); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Team returns one team's summary in scope.
func (q *Q) Team(ctx context.Context, teamID string, sc Scope) (*TeamSummary, error) {
	args := []any{ShouldWinP, ShouldWinP, teamID}
	where := sc.where("tf.", &args)
	ln := lastNFilter(sc.LastN, "'"+sqlEsc(teamID)+"'", &args)
	t := TeamSummary{TeamID: teamID}
	row := q.DB.QueryRowContext(ctx, `SELECT `+teamAgg+` FROM team_fights tf
		WHERE tf.kind = 'teamfight' AND tf.team_id = ? AND `+where+` AND `+ln, args...)
	if err := scanTeam(row, &t, false); err != nil {
		return nil, err
	}
	_ = q.DB.QueryRowContext(ctx, `SELECT name FROM teams WHERE team_id = ?`, teamID).Scan(&t.Name)
	// Leagues in scope, most fights first: the first one is the team's baseline league.
	largs := []any{teamID}
	lw := sc.where("tf.", &largs)
	if err := q.DB.QueryRowContext(ctx, `SELECT coalesce(string_agg(league, ', ' ORDER BY n DESC), '') FROM (
		SELECT league, count(*) AS n FROM team_fights tf WHERE tf.team_id = ? AND `+lw+` GROUP BY league)`, largs...).Scan(&t.Leagues); err != nil || t.Leagues == "" {
		_ = q.DB.QueryRowContext(ctx, `SELECT coalesce(string_agg(league, ', ' ORDER BY n DESC), '') FROM (
			SELECT league, count(*) AS n FROM team_fights WHERE team_id = ? GROUP BY league)`, teamID).Scan(&t.Leagues)
	}
	return &t, nil
}

func sqlEsc(s string) string { return strings.ReplaceAll(s, "'", "''") }

// ---------- fights ----------

// FightFilter selects fights from one team's point of view.
type FightFilter struct {
	TeamID     string  `json:"team_id"`
	OpponentID string  `json:"opponent_id,omitempty"`
	Outcome    string  `json:"outcome,omitempty"` // won, lost, even
	MinP       float64 `json:"min_p,omitempty"`
	MaxP       float64 `json:"max_p,omitempty"`
	Zone       string  `json:"zone,omitempty"`
	MinMinute  float64 `json:"min_minute,omitempty"`
	MaxMinute  float64 `json:"max_minute,omitempty"`
	Kind       string  `json:"kind,omitempty"` // teamfight (default), skirmish, pick, all
	Tag        string  `json:"tag,omitempty"`
	SeriesID   string  `json:"series_id,omitempty"`
	ShouldWin  bool    `json:"should_win,omitempty"`
	Sort       string  `json:"sort,omitempty"` // p_desc (default), date_desc, fpae
	Limit      int     `json:"limit,omitempty"`
	Scope
}

// FightRow is one fight seen from the filtered team.
type FightRow struct {
	FightID      string   `json:"fight_id"`
	SeriesID     string   `json:"series_id"`
	GameID       string   `json:"game_id"`
	GameNo       int      `json:"game_no"`
	Date         string   `json:"date"`
	League       string   `json:"league"`
	Split        string   `json:"split"`
	Stage        string   `json:"stage"`
	TeamID       string   `json:"team_id"`
	TeamName     string   `json:"team_name"`
	OpponentID   string   `json:"opponent_id"`
	OpponentName string   `json:"opponent_name"`
	Side         string   `json:"side"`
	Minute       float64  `json:"minute"`
	Zone         string   `json:"zone"`
	ZoneLabel    string   `json:"zone_label"`
	Kind         string   `json:"kind"`
	PWin         float64  `json:"p_win"`
	Result       string   `json:"result"`
	KillsFor     int      `json:"kills_for"`
	KillsAgainst int      `json:"kills_against"`
	GoldLeadK    float64  `json:"gold_lead_k"`
	ObjFor       string   `json:"objectives_for"`
	ObjAgainst   string   `json:"objectives_against"`
	ObjectiveUp  string   `json:"objective_up"`
	Tags         []string `json:"tags"`
	TagLabels    []string `json:"tag_labels"`
	WonGame      bool     `json:"won_game"`
	ShouldWin    bool     `json:"should_win"`
	CX           float64  `json:"cx"`
	CY           float64  `json:"cy"`
}

// FightPage is a filtered list with totals.
type FightPage struct {
	Total  int        `json:"total"`
	Fights []FightRow `json:"fights"`
}

const fightCols = `tf.fight_id, tf.series_id, tf.game_id, tf.game_no, strftime(tf.date, '%Y-%m-%d'), tf.league, tf.split, tf.stage,
	tf.team_id, t.name, tf.opp_id, o.name, tf.side, tf.minute, tf.zone, tf.kind, tf.p_win, tf.result,
	tf.kills_for, tf.kills_against, tf.gold_lead_k, tf.objectives_for, tf.objectives_against, coalesce(tf.objective_up, ''),
	tf.tags, tf.won_game, tf.cx, tf.cy`

func scanFight(r interface{ Scan(...any) error }) (FightRow, error) {
	var f FightRow
	var tags string
	var wonGame sql.NullBool
	err := r.Scan(&f.FightID, &f.SeriesID, &f.GameID, &f.GameNo, &f.Date, &f.League, &f.Split, &f.Stage,
		&f.TeamID, &f.TeamName, &f.OpponentID, &f.OpponentName, &f.Side, &f.Minute, &f.Zone, &f.Kind, &f.PWin, &f.Result,
		&f.KillsFor, &f.KillsAgainst, &f.GoldLeadK, &f.ObjFor, &f.ObjAgainst, &f.ObjectiveUp, &tags, &wonGame, &f.CX, &f.CY)
	if err != nil {
		return f, err
	}
	f.WonGame = wonGame.Bool
	f.ZoneLabel = fights.ZoneLabel[f.Zone]
	f.Tags = []string{}
	f.TagLabels = []string{}
	if f.Result == "lost" && tags != "" {
		for _, t := range strings.Split(tags, ",") {
			f.Tags = append(f.Tags, t)
			f.TagLabels = append(f.TagLabels, fights.TagLabel[t])
		}
	}
	f.ShouldWin = f.Result == "lost" && f.PWin >= ShouldWinP
	return f, nil
}

// FindFights lists fights for a team with filters.
func (q *Q) FindFights(ctx context.Context, f FightFilter) (*FightPage, error) {
	if f.TeamID == "" {
		return nil, fmt.Errorf("team_id is required")
	}
	args := []any{f.TeamID}
	w := []string{"tf.team_id = ?"}
	switch f.Kind {
	case "", "teamfight":
		w = append(w, "tf.kind = 'teamfight'")
	case "all":
	default:
		w = append(w, "tf.kind = ?")
		args = append(args, f.Kind)
	}
	if f.ShouldWin {
		f.Outcome = "lost"
		if f.MinP < ShouldWinP {
			f.MinP = ShouldWinP
		}
	}
	if f.OpponentID != "" {
		w = append(w, "tf.opp_id = ?")
		args = append(args, f.OpponentID)
	}
	if f.Outcome != "" {
		w = append(w, "tf.result = ?")
		args = append(args, f.Outcome)
	}
	if f.MinP > 0 {
		w = append(w, "tf.p_win >= ?")
		args = append(args, f.MinP)
	}
	if f.MaxP > 0 && f.MaxP < 1 {
		w = append(w, "tf.p_win <= ?")
		args = append(args, f.MaxP)
	}
	if f.Zone != "" {
		zones := strings.Split(f.Zone, ",")
		ph := strings.TrimSuffix(strings.Repeat("?,", len(zones)), ",")
		w = append(w, "tf.zone IN ("+ph+")")
		for _, z := range zones {
			args = append(args, strings.TrimSpace(z))
		}
	}
	if f.MinMinute > 0 {
		w = append(w, "tf.minute >= ?")
		args = append(args, f.MinMinute)
	}
	if f.MaxMinute > 0 {
		w = append(w, "tf.minute < ?")
		args = append(args, f.MaxMinute)
	}
	if f.Tag != "" {
		w = append(w, "tf.result = 'lost' AND list_contains(string_split(tf.tags, ','), ?)")
		args = append(args, f.Tag)
	}
	if f.SeriesID != "" {
		w = append(w, "tf.series_id = ?")
		args = append(args, f.SeriesID)
	}
	w = append(w, f.Scope.where("tf.", &args))
	w = append(w, lastNFilter(f.LastN, "'"+sqlEsc(f.TeamID)+"'", &args))
	where := strings.Join(w, " AND ")

	var page FightPage
	if err := q.DB.QueryRowContext(ctx, `SELECT count(*) FROM team_fights tf WHERE `+where, args...).Scan(&page.Total); err != nil {
		return nil, err
	}
	order := "tf.p_win DESC, tf.date DESC"
	switch f.Sort {
	case "date_desc":
		order = "tf.date DESC, tf.game_no DESC, tf.t_start DESC"
	case "date_asc":
		order = "tf.date, tf.game_no, tf.t_start"
	case "p_asc":
		order = "tf.p_win ASC"
	}
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := q.DB.QueryContext(ctx, `SELECT `+fightCols+` FROM team_fights tf
		JOIN teams t ON t.team_id = tf.team_id JOIN teams o ON o.team_id = tf.opp_id
		WHERE `+where+` ORDER BY `+order+fmt.Sprintf(" LIMIT %d", limit), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page.Fights = []FightRow{}
	for rows.Next() {
		fr, err := scanFight(rows)
		if err != nil {
			return nil, err
		}
		page.Fights = append(page.Fights, fr)
	}
	return &page, rows.Err()
}

// ---------- one fight ----------

type KillEvent struct {
	Seq         int      `json:"seq"`
	T           float64  `json:"t"`
	KillerID    string   `json:"killer_id"`
	Killer      string   `json:"killer"`
	KillerChamp string   `json:"killer_champion"`
	KillerSide  string   `json:"killer_side"`
	VictimID    string   `json:"victim_id"`
	Victim      string   `json:"victim"`
	VictimChamp string   `json:"victim_champion"`
	VictimSide  string   `json:"victim_side"`
	Assists     []string `json:"assists"`
	KX          float64  `json:"kx"`
	KY          float64  `json:"ky"`
	VX          float64  `json:"vx"`
	VY          float64  `json:"vy"`
}

type PlayerInFight struct {
	PlayerID string  `json:"player_id"`
	Name     string  `json:"name"`
	Champion string  `json:"champion"`
	Side     string  `json:"side"`
	JoinedT  float64 `json:"joined_t"`
	PreX     float64 `json:"pre_x"`
	PreY     float64 `json:"pre_y"`
	NetWorth float64 `json:"net_worth"`
	Level    int     `json:"level"`
	UltReady bool    `json:"ult_ready"`
	HPPct    float64 `json:"hp_pct"`
	Died     bool    `json:"died"`
	DiedT    float64 `json:"died_t"`
	Kills    int     `json:"kills"`
	Near     bool    `json:"near_at_start"`
}

type ObjectiveEvent struct {
	T    float64 `json:"t"`
	Type string  `json:"type"`
	Side string  `json:"side"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

type SideInfo struct {
	TeamID    string   `json:"team_id"`
	Name      string   `json:"name"`
	Kills     int      `json:"kills"`
	Objs      string   `json:"objectives"`
	Score     float64  `json:"score"`
	PWin      float64  `json:"p_win"`
	Tags      []string `json:"tags"`
	TagLabels []string `json:"tag_labels"`
}

// FightDetail is everything the replay screen needs.
type FightDetail struct {
	FightID       string               `json:"fight_id"`
	SeriesID      string               `json:"series_id"`
	GameID        string               `json:"game_id"`
	GameNo        int                  `json:"game_no"`
	Date          string               `json:"date"`
	League        string               `json:"league"`
	Split         string               `json:"split"`
	Stage         string               `json:"stage"`
	TStart        float64              `json:"t_start"`
	TEnd          float64              `json:"t_end"`
	CX            float64              `json:"cx"`
	CY            float64              `json:"cy"`
	Zone          string               `json:"zone"`
	ZoneLabel     string               `json:"zone_label"`
	Kind          string               `json:"kind"`
	Outcome       string               `json:"outcome"`
	ObjectiveUp   string               `json:"objective_up"`
	Blue          SideInfo             `json:"blue"`
	Red           SideInfo             `json:"red"`
	ModelVersion  string               `json:"model_version"`
	Contributions []model.Contribution `json:"contributions"` // blue's view
	Features      map[string]float64   `json:"features"`
	Kills         []KillEvent          `json:"kills"`
	Players       []PlayerInFight      `json:"players"`
	Objectives    []ObjectiveEvent     `json:"objectives"`
	GameWinner    string               `json:"game_winner_team_id"`
	Prev          string               `json:"prev_fight_id,omitempty"`
	Next          string               `json:"next_fight_id,omitempty"`
	Thresholds    map[string]float64   `json:"thresholds"`
}

// ErrNotFound is returned for unknown ids.
var ErrNotFound = fmt.Errorf("not found")

// GetFight returns the full replay and explanation of one fight.
func (q *Q) GetFight(ctx context.Context, id string) (*FightDetail, error) {
	d := FightDetail{FightID: id}
	var contrib, tb, tr string
	var date time.Time
	err := q.DB.QueryRowContext(ctx, `SELECT f.series_id, f.game_id, g.game_no, s.scheduled_start, s.league, s.event, s.stage,
		f.t_start, f.t_end, f.cx, f.cy, f.zone, f.kind, f.outcome, coalesce(f.objective_up, ''),
		f.blue_team_id, bt.name, f.blue_kills, f.blue_objectives, f.blue_score, f.tags_blue,
		f.red_team_id, rt.name, f.red_kills, f.red_objectives, f.red_score, f.tags_red,
		sc.model_version, sc.p_win_blue, sc.contributions, coalesce(g.winner_team_id, '')
		FROM fights f JOIN games g USING (game_id) JOIN series s ON s.series_id = f.series_id
		JOIN fight_scores sc USING (fight_id)
		JOIN teams bt ON bt.team_id = f.blue_team_id JOIN teams rt ON rt.team_id = f.red_team_id
		WHERE f.fight_id = ?`, id).Scan(&d.SeriesID, &d.GameID, &d.GameNo, &date, &d.League, &d.Split, &d.Stage,
		&d.TStart, &d.TEnd, &d.CX, &d.CY, &d.Zone, &d.Kind, &d.Outcome, &d.ObjectiveUp,
		&d.Blue.TeamID, &d.Blue.Name, &d.Blue.Kills, &d.Blue.Objs, &d.Blue.Score, &tb,
		&d.Red.TeamID, &d.Red.Name, &d.Red.Kills, &d.Red.Objs, &d.Red.Score, &tr,
		&d.ModelVersion, &d.Blue.PWin, &contrib, &d.GameWinner)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d.Blue.Tags, d.Blue.TagLabels = splitTags(tb)
	d.Red.Tags, d.Red.TagLabels = splitTags(tr)
	d.Red.PWin = 1 - d.Blue.PWin
	d.Date = date.Format("2006-01-02")
	d.ZoneLabel = fights.ZoneLabel[d.Zone]
	_ = json.Unmarshal([]byte(contrib), &d.Contributions)
	d.Thresholds = map[string]float64{
		"join_gap_s": fights.DefaultParams.JoinGapS, "join_radius": fights.DefaultParams.JoinRadius,
		"near_radius": fights.DefaultParams.NearRadius, "pre_fight_s": fights.DefaultParams.PreFightS,
		"should_win_p": ShouldWinP, "late_arrival_s": fights.DefaultParams.LateArrivalS,
	}

	// Raw feature values.
	d.Features = map[string]float64{}
	for _, c := range d.Contributions {
		d.Features[c.Feature] = c.Value
	}

	names := map[string][2]string{} // player -> name, champion
	rows, err := q.DB.QueryContext(ctx, `SELECT r.player_id, coalesce(p.name, r.player_name), r.champion
		FROM roster r LEFT JOIN players p USING (player_id) WHERE r.game_id = ?`, d.GameID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var pid, n, c string
		if err := rows.Scan(&pid, &n, &c); err == nil {
			names[pid] = [2]string{n, c}
		}
	}
	rows.Close()
	side := func(team string) string {
		if team == d.Blue.TeamID {
			return "blue"
		}
		if team == d.Red.TeamID {
			return "red"
		}
		return ""
	}

	rows, err = q.DB.QueryContext(ctx, `SELECT seq, t_s, killer_id, victim_id, killer_team, victim_team, assist_ids,
		killer_x, killer_y, victim_x, victim_y FROM fight_kills WHERE fight_id = ? ORDER BY seq`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k KillEvent
		var kt, vt, as string
		if err := rows.Scan(&k.Seq, &k.T, &k.KillerID, &k.VictimID, &kt, &vt, &as, &k.KX, &k.KY, &k.VX, &k.VY); err != nil {
			rows.Close()
			return nil, err
		}
		k.Killer, k.KillerChamp = names[k.KillerID][0], names[k.KillerID][1]
		k.Victim, k.VictimChamp = names[k.VictimID][0], names[k.VictimID][1]
		k.KillerSide, k.VictimSide = side(kt), side(vt)
		k.Assists = []string{}
		if as != "" {
			for _, a := range strings.Split(as, ",") {
				k.Assists = append(k.Assists, names[a][0])
			}
		}
		d.Kills = append(d.Kills, k)
	}
	rows.Close()

	rows, err = q.DB.QueryContext(ctx, `SELECT player_id, side, joined_t, pre_x, pre_y, net_worth, level, ult_ready,
		hp_pct, died, died_t, kills, near FROM fight_participants WHERE fight_id = ? ORDER BY side, net_worth DESC`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p PlayerInFight
		if err := rows.Scan(&p.PlayerID, &p.Side, &p.JoinedT, &p.PreX, &p.PreY, &p.NetWorth, &p.Level, &p.UltReady,
			&p.HPPct, &p.Died, &p.DiedT, &p.Kills, &p.Near); err != nil {
			rows.Close()
			return nil, err
		}
		p.Name, p.Champion = names[p.PlayerID][0], names[p.PlayerID][1]
		d.Players = append(d.Players, p)
	}
	rows.Close()

	rows, err = q.DB.QueryContext(ctx, `SELECT t_s, type, team_id, x, y FROM objectives
		WHERE game_id = ? AND t_s BETWEEN ? AND ? ORDER BY t_s`, d.GameID, d.TStart-5, d.TEnd+30)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var o ObjectiveEvent
		var team string
		if err := rows.Scan(&o.T, &o.Type, &team, &o.X, &o.Y); err == nil {
			o.Side = side(team)
			d.Objectives = append(d.Objectives, o)
		}
	}
	rows.Close()

	_ = q.DB.QueryRowContext(ctx, `SELECT
		(SELECT fight_id FROM fights WHERE game_id = ? AND kind = 'teamfight' AND t_start < ? ORDER BY t_start DESC LIMIT 1),
		(SELECT fight_id FROM fights WHERE game_id = ? AND kind = 'teamfight' AND t_start > ? ORDER BY t_start LIMIT 1)`,
		d.GameID, d.TStart, d.GameID, d.TStart).Scan(nullStr(&d.Prev), nullStr(&d.Next))
	return &d, nil
}

type nullStrScanner struct{ p *string }

func (n nullStrScanner) Scan(v any) error {
	var ns sql.NullString
	if err := ns.Scan(v); err != nil {
		return err
	}
	*n.p = ns.String
	return nil
}

func nullStr(p *string) nullStrScanner { return nullStrScanner{p} }

func splitTags(s string) ([]string, []string) {
	tags, labels := []string{}, []string{}
	if s == "" {
		return tags, labels
	}
	for _, t := range strings.Split(s, ",") {
		tags = append(tags, t)
		labels = append(labels, fights.TagLabel[t])
	}
	return tags, labels
}

// ---------- profiles, reports, baselines ----------

type Bucket struct {
	Key           string  `json:"key"`
	Label         string  `json:"label"`
	Fights        int     `json:"fights"`
	Won           int     `json:"won"`
	WinRate       float64 `json:"win_rate"`
	Expected      float64 `json:"expected_wins"`
	FPAE          float64 `json:"fpae"`
	ShouldWinLost int     `json:"should_win_lost"`
	Share         float64 `json:"share"`
	LeagueShare   float64 `json:"league_share,omitempty"`
	LeagueWinRate float64 `json:"league_win_rate,omitempty"`
}

type TagCount struct {
	Tag   string  `json:"tag"`
	Label string  `json:"label"`
	Count int     `json:"count"`
	Share float64 `json:"share"` // of the team's losses
}

type HeatPoint struct {
	FightID string  `json:"fight_id"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Result  string  `json:"result"`
	PWin    float64 `json:"p_win"`
}

type SeriesPoint struct {
	SeriesID      string  `json:"series_id"`
	Date          string  `json:"date"`
	Opponent      string  `json:"opponent"`
	Games         int     `json:"games"`
	Fights        int     `json:"fights"`
	FightsPerGame float64 `json:"fights_per_game"`
	FPAE          float64 `json:"fpae"`
	WinRate       float64 `json:"win_rate"`
}

type Pick struct {
	Champion string  `json:"champion"`
	Games    int     `json:"games"`
	WinRate  float64 `json:"win_rate"`
}

// Profile is a team's fight habits compared with its league.
type Profile struct {
	Team          TeamSummary   `json:"team"`
	Scope         Scope         `json:"scope"`
	ByZone        []Bucket      `json:"by_zone"`
	ByMinute      []Bucket      `json:"by_minute"`
	ByGold        []Bucket      `json:"by_gold_state"`
	LossTags      []TagCount    `json:"loss_tags"`
	Heat          []HeatPoint   `json:"heat"`
	Trend         []SeriesPoint `json:"trend"`
	Picks         []Pick        `json:"picks"`
	Baseline      *Baseline     `json:"league_baseline"`
	FightsPerGame float64       `json:"fights_per_game"`
	ShouldWin     []FightRow    `json:"top_should_win"`
}

var minuteBuckets = []struct {
	key   string
	lo    float64
	hi    float64
	label string
}{
	{"0-10", 0, 10, "0–10 min"}, {"10-15", 10, 15, "10–15 min"}, {"15-20", 15, 20, "15–20 min"},
	{"20-25", 20, 25, "20–25 min"}, {"25-30", 25, 30, "25–30 min"}, {"30+", 30, 999, "30+ min"},
}

const minuteCase = `CASE WHEN minute < 10 THEN '0-10' WHEN minute < 15 THEN '10-15' WHEN minute < 20 THEN '15-20'
	WHEN minute < 25 THEN '20-25' WHEN minute < 30 THEN '25-30' ELSE '30+' END`

const goldCase = `CASE WHEN gold_lead_k <= -3 THEN 'behind_big' WHEN gold_lead_k < -1 THEN 'behind'
	WHEN gold_lead_k <= 1 THEN 'even' WHEN gold_lead_k < 3 THEN 'ahead' ELSE 'ahead_big' END`

var goldLabels = map[string]string{
	"behind_big": "Behind 3k+", "behind": "Behind 1–3k", "even": "Within 1k", "ahead": "Ahead 1–3k", "ahead_big": "Ahead 3k+",
}
var goldOrder = []string{"behind_big", "behind", "even", "ahead", "ahead_big"}

func (q *Q) buckets(ctx context.Context, expr, teamWhere string, args []any) (map[string]*Bucket, int, error) {
	rows, err := q.DB.QueryContext(ctx, `SELECT `+expr+` AS k,
		count(*) FILTER (WHERE result <> 'even'), count(*) FILTER (WHERE result = 'won'),
		coalesce(sum(p_win) FILTER (WHERE result <> 'even'), 0),
		count(*) FILTER (WHERE result = 'lost' AND p_win >= `+fmt.Sprint(ShouldWinP)+`)
		FROM team_fights tf WHERE tf.kind = 'teamfight' AND `+teamWhere+` GROUP BY k`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := map[string]*Bucket{}
	total := 0
	for rows.Next() {
		b := &Bucket{}
		if err := rows.Scan(&b.Key, &b.Fights, &b.Won, &b.Expected, &b.ShouldWinLost); err != nil {
			return nil, 0, err
		}
		if b.Fights > 0 {
			b.WinRate = float64(b.Won) / float64(b.Fights)
		}
		b.FPAE = float64(b.Won) - b.Expected
		total += b.Fights
		out[b.Key] = b
	}
	for _, b := range out {
		if total > 0 {
			b.Share = float64(b.Fights) / float64(total)
		}
	}
	return out, total, rows.Err()
}

// TeamProfile returns a team's fight habits and FPAE compared with its league.
func (q *Q) TeamProfile(ctx context.Context, teamID string, sc Scope) (*Profile, error) {
	t, err := q.Team(ctx, teamID, sc)
	if err != nil {
		return nil, err
	}
	if t.Name == "" {
		return nil, ErrNotFound
	}
	p := &Profile{Team: *t, Scope: sc}
	args := []any{teamID}
	tw := "tf.team_id = ? AND " + sc.where("tf.", &args) + " AND " + lastNFilter(sc.LastN, "'"+sqlEsc(teamID)+"'", &args)

	league := sc.League
	if league == "" {
		league = strings.Split(t.Leagues, ", ")[0]
	}
	bl, err := q.LeagueBaseline(ctx, Scope{League: league, Split: sc.Split, Year: sc.Year})
	if err != nil {
		return nil, err
	}
	p.Baseline = bl

	zones, _, err := q.buckets(ctx, "zone", tw, args)
	if err != nil {
		return nil, err
	}
	for _, z := range fights.Zones {
		b := zones[z]
		if b == nil {
			b = &Bucket{Key: z}
		}
		b.Label = fights.ZoneLabel[z]
		if lb := bl.zone[z]; lb != nil {
			b.LeagueShare, b.LeagueWinRate = lb.Share, lb.WinRate
		}
		p.ByZone = append(p.ByZone, *b)
	}
	mins, _, err := q.buckets(ctx, minuteCase, tw, args)
	if err != nil {
		return nil, err
	}
	for _, m := range minuteBuckets {
		b := mins[m.key]
		if b == nil {
			b = &Bucket{Key: m.key}
		}
		b.Label = m.label
		if lb := bl.minute[m.key]; lb != nil {
			b.LeagueShare, b.LeagueWinRate = lb.Share, lb.WinRate
		}
		p.ByMinute = append(p.ByMinute, *b)
	}
	golds, _, err := q.buckets(ctx, goldCase, tw, args)
	if err != nil {
		return nil, err
	}
	for _, k := range goldOrder {
		b := golds[k]
		if b == nil {
			b = &Bucket{Key: k}
		}
		b.Label = goldLabels[k]
		if lb := bl.gold[k]; lb != nil {
			b.LeagueShare, b.LeagueWinRate = lb.Share, lb.WinRate
		}
		p.ByGold = append(p.ByGold, *b)
	}

	// Loss tags.
	rows, err := q.DB.QueryContext(ctx, `SELECT tag, count(*) FROM (
		SELECT unnest(string_split(tags, ',')) AS tag FROM team_fights tf
		WHERE tf.kind = 'teamfight' AND tf.result = 'lost' AND tags <> '' AND `+tw+`) GROUP BY tag ORDER BY 2 DESC`, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var tc TagCount
		if err := rows.Scan(&tc.Tag, &tc.Count); err == nil {
			tc.Label = fights.TagLabel[tc.Tag]
			if t.Lost > 0 {
				tc.Share = float64(tc.Count) / float64(t.Lost)
			}
			p.LossTags = append(p.LossTags, tc)
		}
	}
	rows.Close()

	// Heat map points.
	rows, err = q.DB.QueryContext(ctx, `SELECT fight_id, cx, cy, result, p_win FROM team_fights tf
		WHERE tf.kind = 'teamfight' AND `+tw, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var h HeatPoint
		if err := rows.Scan(&h.FightID, &h.X, &h.Y, &h.Result, &h.PWin); err == nil {
			p.Heat = append(p.Heat, h)
		}
	}
	rows.Close()

	// Per-series trend.
	rows, err = q.DB.QueryContext(ctx, `SELECT tf.series_id, strftime(min(tf.date), '%Y-%m-%d'), any_value(o.name),
		count(DISTINCT tf.game_id), count(*) FILTER (WHERE result <> 'even'),
		coalesce(sum(CASE result WHEN 'won' THEN 1 - p_win WHEN 'lost' THEN -p_win END), 0),
		count(*) FILTER (WHERE result = 'won')
		FROM team_fights tf JOIN teams o ON o.team_id = tf.opp_id
		WHERE tf.kind = 'teamfight' AND `+tw+` GROUP BY tf.series_id ORDER BY 2`, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var s SeriesPoint
		var won int
		if err := rows.Scan(&s.SeriesID, &s.Date, &s.Opponent, &s.Games, &s.Fights, &s.FPAE, &won); err == nil {
			if s.Games > 0 {
				s.FightsPerGame = float64(s.Fights) / float64(s.Games)
			}
			if s.Fights > 0 {
				s.WinRate = float64(won) / float64(s.Fights)
			}
			p.Trend = append(p.Trend, s)
		}
	}
	rows.Close()
	if t.Games > 0 {
		p.FightsPerGame = float64(t.Fights) / float64(t.Games)
	}

	// Most-picked champions in scope.
	pargs := []any{teamID}
	pw := sc.where("s.", &pargs)
	pw = strings.ReplaceAll(pw, "s.split", "s.event")
	ln := "TRUE"
	if sc.LastN > 0 {
		ln = fmt.Sprintf(`g.series_id IN (SELECT series_id FROM (SELECT DISTINCT tf2.series_id, tf2.date FROM team_fights tf2
			WHERE tf2.team_id = '%s') ORDER BY date DESC LIMIT %d)`, sqlEsc(teamID), sc.LastN)
	}
	rows, err = q.DB.QueryContext(ctx, `SELECT d.champion, count(*), avg(CASE WHEN g.winner_team_id = d.team_id THEN 1 ELSE 0 END)
		FROM draft d JOIN games g USING (game_id) JOIN series s ON s.series_id = g.series_id
		WHERE d.action = 'pick' AND d.team_id = ? AND `+pw+` AND `+ln+`
		GROUP BY 1 ORDER BY 2 DESC, 3 DESC LIMIT 10`, pargs...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var pk Pick
		if err := rows.Scan(&pk.Champion, &pk.Games, &pk.WinRate); err == nil {
			p.Picks = append(p.Picks, pk)
		}
	}
	rows.Close()

	sw, err := q.FindFights(ctx, FightFilter{TeamID: teamID, ShouldWin: true, Limit: 5, Scope: sc})
	if err != nil {
		return nil, err
	}
	p.ShouldWin = sw.Fights
	return p, nil
}

// Baseline holds league-wide averages for every team metric.
type Baseline struct {
	Scope                Scope    `json:"scope"`
	Teams                int      `json:"teams"`
	Games                int      `json:"games"`
	Fights               int      `json:"fights"`
	FightsPerGame        float64  `json:"fights_per_game"`
	BlueWinRate          float64  `json:"blue_win_rate"`
	FavoredWinRate       float64  `json:"favored_win_rate"`
	ShouldWinLostPerGame float64  `json:"should_win_lost_per_game"`
	FPAEPerGameSD        float64  `json:"fpae_per_game_sd"`
	ByZone               []Bucket `json:"by_zone"`
	ByMinute             []Bucket `json:"by_minute"`
	ByGold               []Bucket `json:"by_gold_state"`
	zone, minute, gold   map[string]*Bucket
}

// LeagueBaseline returns league averages. Buckets use both sides of every fight,
// so league win rates are 50% by construction except where zone or gold matters.
func (q *Q) LeagueBaseline(ctx context.Context, sc Scope) (*Baseline, error) {
	sc.LastN = 0
	b := &Baseline{Scope: sc}
	args := []any{}
	w := sc.where("tf.", &args)
	var favWon, fav, swl, blueWon int
	err := q.DB.QueryRowContext(ctx, `SELECT count(DISTINCT team_id), count(DISTINCT game_id),
		count(DISTINCT fight_id) FILTER (WHERE result <> 'even'),
		count(*) FILTER (WHERE result = 'won' AND p_win >= `+fmt.Sprint(ShouldWinP)+`),
		count(*) FILTER (WHERE result <> 'even' AND p_win >= `+fmt.Sprint(ShouldWinP)+`),
		count(*) FILTER (WHERE result = 'lost' AND p_win >= `+fmt.Sprint(ShouldWinP)+`),
		count(*) FILTER (WHERE side = 'blue' AND result = 'won')
		FROM team_fights tf WHERE tf.kind = 'teamfight' AND `+w, args...).Scan(&b.Teams, &b.Games, &b.Fights, &favWon, &fav, &swl, &blueWon)
	if err != nil {
		return nil, err
	}
	if b.Games > 0 {
		b.FightsPerGame = float64(b.Fights) / float64(b.Games)
		b.ShouldWinLostPerGame = float64(swl) / float64(b.Games) / 2
	}
	if fav > 0 {
		b.FavoredWinRate = float64(favWon) / float64(fav)
	}
	if b.Fights > 0 {
		b.BlueWinRate = float64(blueWon) / float64(b.Fights)
	}
	_ = q.DB.QueryRowContext(ctx, `SELECT coalesce(stddev_samp(fpae / games), 0) FROM (
		SELECT team_id, count(DISTINCT game_id) AS games,
		sum(CASE result WHEN 'won' THEN 1 - p_win WHEN 'lost' THEN -p_win END) AS fpae
		FROM team_fights tf WHERE tf.kind = 'teamfight' AND `+w+` GROUP BY team_id HAVING count(DISTINCT game_id) >= 5)`, args...).Scan(&b.FPAEPerGameSD)

	if b.zone, _, err = q.buckets(ctx, "zone", w, args); err != nil {
		return nil, err
	}
	for _, z := range fights.Zones {
		if bk := b.zone[z]; bk != nil {
			bk.Label = fights.ZoneLabel[z]
			b.ByZone = append(b.ByZone, *bk)
		}
	}
	if b.minute, _, err = q.buckets(ctx, minuteCase, w, args); err != nil {
		return nil, err
	}
	for _, m := range minuteBuckets {
		if bk := b.minute[m.key]; bk != nil {
			bk.Label = m.label
			b.ByMinute = append(b.ByMinute, *bk)
		}
	}
	if b.gold, _, err = q.buckets(ctx, goldCase, w, args); err != nil {
		return nil, err
	}
	for _, k := range goldOrder {
		if bk := b.gold[k]; bk != nil {
			bk.Label = goldLabels[k]
			b.ByGold = append(b.ByGold, *bk)
		}
	}
	return b, nil
}

// Report is the pre-match brief on an opponent.
type Report struct {
	Opponent    *Profile     `json:"opponent"`
	Us          *TeamSummary `json:"us,omitempty"`
	HeadToHead  *HeadToHead  `json:"head_to_head,omitempty"`
	FPAERank    int          `json:"fpae_rank"`
	LeagueTeams int          `json:"league_teams"`
	Insights    []string     `json:"insights"`
}

type HeadToHead struct {
	Series  int        `json:"series"`
	Fights  int        `json:"fights"`
	OurWins int        `json:"our_wins"`
	OurFPAE float64    `json:"our_fpae"`
	Recent  []FightRow `json:"recent"`
}

// OpponentReport builds a brief on opponentID, optionally against usID.
func (q *Q) OpponentReport(ctx context.Context, opponentID, usID string, sc Scope) (*Report, error) {
	if sc.LastN == 0 {
		sc.LastN = 10
	}
	prof, err := q.TeamProfile(ctx, opponentID, sc)
	if err != nil {
		return nil, err
	}
	r := &Report{Opponent: prof}
	league := strings.Split(prof.Team.Leagues, ", ")[0]
	teams, err := q.ListTeams(ctx, Scope{League: league, Split: sc.Split, Year: sc.Year}, "")
	if err == nil {
		sort.Slice(teams, func(i, j int) bool { return teams[i].FPAEPerGame > teams[j].FPAEPerGame })
		for i, t := range teams {
			if t.TeamID == opponentID {
				r.FPAERank = i + 1
			}
		}
		r.LeagueTeams = len(teams)
	}
	if usID != "" {
		us, err := q.Team(ctx, usID, Scope{League: sc.League, Split: sc.Split, Year: sc.Year, LastN: sc.LastN})
		if err == nil {
			r.Us = us
		}
		h2h, err := q.FindFights(ctx, FightFilter{TeamID: usID, OpponentID: opponentID, Sort: "date_desc", Limit: 500, Kind: "teamfight"})
		if err == nil {
			hh := &HeadToHead{}
			seen := map[string]bool{}
			for _, f := range h2h.Fights {
				seen[f.SeriesID] = true
				if f.Result == "even" {
					continue
				}
				hh.Fights++
				if f.Result == "won" {
					hh.OurWins++
					hh.OurFPAE += 1 - f.PWin
				} else {
					hh.OurFPAE -= f.PWin
				}
			}
			hh.Series = len(seen)
			if len(h2h.Fights) > 8 {
				hh.Recent = h2h.Fights[:8]
			} else {
				hh.Recent = h2h.Fights
			}
			r.HeadToHead = hh
		}
	}
	r.Insights = insights(prof)
	return r, nil
}

// insights turns a profile into short, number-backed sentences.
func insights(p *Profile) []string {
	var out []string
	t := p.Team
	bl := p.Baseline
	if t.Games > 0 {
		dir := "wins more fights than its setups predict"
		if t.FPAE < 0 {
			dir = "loses fights its setups favor"
		}
		out = append(out, fmt.Sprintf("%s %s: FPAE %+.1f over %d teamfights (%+.2f per game).", t.Name, dir, t.FPAE, t.Fights, t.FPAEPerGame))
	}
	if bl != nil && bl.FightsPerGame > 0 && p.FightsPerGame > 0 {
		ratio := p.FightsPerGame / bl.FightsPerGame
		switch {
		case ratio > 1.1:
			out = append(out, fmt.Sprintf("Fights often: %.1f teamfights per game vs league %.1f.", p.FightsPerGame, bl.FightsPerGame))
		case ratio < 0.9:
			out = append(out, fmt.Sprintf("Avoids fights: %.1f teamfights per game vs league %.1f.", p.FightsPerGame, bl.FightsPerGame))
		}
	}
	// Zone over-indexing.
	var bestZ *Bucket
	for i := range p.ByZone {
		z := &p.ByZone[i]
		if z.Fights < 5 || z.LeagueShare == 0 {
			continue
		}
		if bestZ == nil || z.Share/z.LeagueShare > bestZ.Share/bestZ.LeagueShare {
			bestZ = z
		}
	}
	if bestZ != nil && bestZ.Share/bestZ.LeagueShare > 1.2 {
		out = append(out, fmt.Sprintf("Over-indexes on %s: %.0f%% of their fights vs league %.0f%%, winning %.0f%%.",
			bestZ.Label, 100*bestZ.Share, 100*bestZ.LeagueShare, 100*bestZ.WinRate))
	}
	var worstZ *Bucket
	for i := range p.ByZone {
		z := &p.ByZone[i]
		if z.Fights >= 5 && (worstZ == nil || z.FPAE < worstZ.FPAE) {
			worstZ = z
		}
	}
	if worstZ != nil && worstZ.FPAE < -1 {
		out = append(out, fmt.Sprintf("Weakest zone: %s (FPAE %+.1f, %d should-win fights lost).", worstZ.Label, worstZ.FPAE, worstZ.ShouldWinLost))
	}
	var peak *Bucket
	for i := range p.ByMinute {
		m := &p.ByMinute[i]
		if m.LeagueShare > 0 && m.Fights >= 5 && (peak == nil || m.Share/m.LeagueShare > peak.Share/peak.LeagueShare) {
			peak = m
		}
	}
	if peak != nil && peak.Share/peak.LeagueShare > 1.15 {
		out = append(out, fmt.Sprintf("Likes to fight at %s: %.0f%% of their fights vs league %.0f%%.", peak.Label, 100*peak.Share, 100*peak.LeagueShare))
	}
	for _, g := range p.ByGold {
		if (g.Key == "behind" || g.Key == "behind_big") && g.Fights >= 5 && g.LeagueWinRate > 0 && g.WinRate-g.LeagueWinRate > 0.08 {
			out = append(out, fmt.Sprintf("Dangerous from behind: wins %.0f%% of fights when %s (league %.0f%%).", 100*g.WinRate, strings.ToLower(g.Label), 100*g.LeagueWinRate))
		}
		if (g.Key == "ahead" || g.Key == "ahead_big") && g.Fights >= 5 && g.LeagueWinRate > 0 && g.LeagueWinRate-g.WinRate > 0.08 {
			out = append(out, fmt.Sprintf("Throws leads: wins only %.0f%% of fights when %s (league %.0f%%).", 100*g.WinRate, strings.ToLower(g.Label), 100*g.LeagueWinRate))
		}
	}
	if len(p.LossTags) > 0 && t.Lost > 0 {
		lt := p.LossTags[0]
		out = append(out, fmt.Sprintf("Most common reason in lost fights: %s (%.0f%% of losses).", strings.ToLower(lt.Label), 100*lt.Share))
	}
	return out
}

// ---------- misc ----------

// Splits lists events with teamfights, newest first.
type Split struct {
	League string `json:"league"`
	Split  string `json:"split"`
	Series int    `json:"series"`
	First  string `json:"first"`
	Last   string `json:"last"`
}

func (q *Q) Splits(ctx context.Context) ([]Split, error) {
	rows, err := q.DB.QueryContext(ctx, `SELECT league, event, count(*), strftime(min(scheduled_start), '%Y-%m-%d'),
		strftime(max(scheduled_start), '%Y-%m-%d') FROM series GROUP BY 1, 2 ORDER BY max(scheduled_start) DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Split
	for rows.Next() {
		var s Split
		if err := rows.Scan(&s.League, &s.Split, &s.Series, &s.First, &s.Last); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ModelInfo describes the scoring model.
type ModelInfo struct {
	Version    string            `json:"version"`
	Fights     int               `json:"fights"`
	Teamfights int               `json:"teamfights"`
	Games      int               `json:"games"`
	Series     int               `json:"series"`
	Metrics    map[string]any    `json:"metrics,omitempty"`
	Features   []string          `json:"features,omitempty"`
	Coef       []float64         `json:"coef,omitempty"`
	Labels     map[string]string `json:"labels,omitempty"`
	Coverage   *TagCoverage      `json:"tag_coverage,omitempty"`
}

// TagCoverage measures how many should-win lost teamfights, across every team,
// have at least one loss tag, and how often each tag fires on them.
type TagCoverage struct {
	ShouldWinLost int        `json:"should_win_lost"`
	Tagged        int        `json:"tagged"`
	Share         float64    `json:"share"`
	ByTag         []TagCount `json:"by_tag"`
}

func (q *Q) TagCoverage(ctx context.Context) (*TagCoverage, error) {
	const base = `FROM team_fights WHERE kind = 'teamfight' AND result = 'lost' AND p_win >= ?`
	c := &TagCoverage{ByTag: []TagCount{}}
	if err := q.DB.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE tags <> '') `+base, ShouldWinP).
		Scan(&c.ShouldWinLost, &c.Tagged); err != nil {
		return nil, err
	}
	rows, err := q.DB.QueryContext(ctx, `SELECT tag, count(*) FROM (SELECT unnest(string_split(tags, ',')) AS tag `+base+
		` AND tags <> '') GROUP BY tag ORDER BY 2 DESC`, ShouldWinP)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var tc TagCount
		if err := rows.Scan(&tc.Tag, &tc.Count); err != nil {
			return nil, err
		}
		tc.Label = fights.TagLabel[tc.Tag]
		if c.ShouldWinLost > 0 {
			tc.Share = Round(float64(tc.Count)/float64(c.ShouldWinLost), 3)
		}
		c.ByTag = append(c.ByTag, tc)
	}
	if c.ShouldWinLost > 0 {
		c.Share = Round(float64(c.Tagged)/float64(c.ShouldWinLost), 3)
	}
	return c, rows.Err()
}

func (q *Q) ModelInfo(ctx context.Context, m *model.Model) (*ModelInfo, error) {
	mi := &ModelInfo{}
	err := q.DB.QueryRowContext(ctx, `SELECT (SELECT any_value(model_version) FROM fight_scores), (SELECT count(*) FROM fights),
		(SELECT count(*) FROM fights WHERE kind = 'teamfight'), (SELECT count(*) FROM games), (SELECT count(*) FROM series)`).
		Scan(&mi.Version, &mi.Fights, &mi.Teamfights, &mi.Games, &mi.Series)
	if err != nil {
		return nil, err
	}
	if m != nil {
		mi.Metrics, mi.Features, mi.Coef, mi.Labels = m.Metrics, m.Features, m.Coef, m.Labels
	}
	if mi.Coverage, err = q.TagCoverage(ctx); err != nil {
		return nil, err
	}
	return mi, nil
}

// Round rounds for presentation.
func Round(v float64, d int) float64 {
	p := math.Pow(10, float64(d))
	return math.Round(v*p) / p
}

// ResolveTeam finds a team by id or name (exact name first, then the team with
// the most recent fights among partial matches).
func (q *Q) ResolveTeam(ctx context.Context, nameOrID string) (*TeamSummary, error) {
	s := strings.TrimSpace(nameOrID)
	if s == "" {
		return nil, fmt.Errorf("team is required")
	}
	var id, name string
	err := q.DB.QueryRowContext(ctx, `SELECT t.team_id, t.name FROM teams t
		LEFT JOIN (SELECT team_id, max(date) AS last FROM team_fights GROUP BY team_id) r USING (team_id)
		WHERE t.team_id = ? OR lower(t.name) = lower(?) OR t.name ILIKE ? OR t.other_names ILIKE ?
		ORDER BY (t.team_id = ?) DESC, (lower(t.name) = lower(?)) DESC, r.last DESC NULLS LAST LIMIT 1`,
		s, s, "%"+s+"%", "%"+s+"%", s, s).Scan(&id, &name)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("no team matches %q; call list_teams to see names", s)
	}
	if err != nil {
		return nil, err
	}
	return &TeamSummary{TeamID: id, Name: name}, nil
}
