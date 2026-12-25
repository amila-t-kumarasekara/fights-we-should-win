package query

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"fws/internal/fights"
	"fws/internal/mapgeo"
)

type Bucket struct {
	Key           string  `json:"key"`
	Fights        int     `json:"fights"`
	Wins          int     `json:"wins"`
	WinRate       float64 `json:"win_rate"`
	Expected      float64 `json:"expected_wins"`
	FPAE          float64 `json:"fpae"`
	Favored       int     `json:"favored"`
	ShouldWinLost int     `json:"should_win_lost"`
	Share         float64 `json:"share"`        // share of this team's fights
	LeagueShare   float64 `json:"league_share"` // share of all fights in the same scope
	LeagueWinRate float64 `json:"league_win_rate"`
}

const minuteExpr = `CASE WHEN tf.t_start < 600 THEN '00-10' WHEN tf.t_start < 900 THEN '10-15'
	WHEN tf.t_start < 1200 THEN '15-20' WHEN tf.t_start < 1500 THEN '20-25'
	WHEN tf.t_start < 1800 THEN '25-30' WHEN tf.t_start < 2100 THEN '30-35' ELSE '35+' END`

var MinuteBuckets = []string{"00-10", "10-15", "15-20", "20-25", "25-30", "30-35", "35+"}

func (s *Store) aggregate(ctx context.Context, f FightFilter, group string) (map[string]*Bucket, int, error) {
	w := f.where()
	w.add("tf.won IS NOT NULL")
	q := fmt.Sprintf(`SELECT %s AS k, count(*), sum(tf.won), sum(tf.p_win),
		count(*) FILTER (WHERE tf.p_win >= %[2]v), count(*) FILTER (WHERE tf.p_win >= %[2]v AND tf.won = 0)
		%[3]s WHERE %[4]s GROUP BY k`, group, ShouldWinP, fightFrom, w.sql())
	rows, err := s.DB.QueryContext(ctx, q, w.args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := map[string]*Bucket{}
	total := 0
	for rows.Next() {
		b := &Bucket{}
		if err := rows.Scan(&b.Key, &b.Fights, &b.Wins, &b.Expected, &b.Favored, &b.ShouldWinLost); err != nil {
			return nil, 0, err
		}
		b.WinRate = round(float64(b.Wins)/float64(b.Fights), 3)
		b.FPAE = round(float64(b.Wins)-b.Expected, 2)
		b.Expected = round(b.Expected, 2)
		total += b.Fights
		out[b.Key] = b
	}
	for _, b := range out {
		b.Share = round(float64(b.Fights)/math.Max(1, float64(total)), 3)
	}
	return out, total, rows.Err()
}

// withLeague fills league share and win rate for each bucket from the same
// scope without the team filter.
func (s *Store) withLeague(ctx context.Context, f FightFilter, group string, keys []string) ([]Bucket, error) {
	team, _, err := s.aggregate(ctx, f, group)
	if err != nil {
		return nil, err
	}
	lf := f
	lf.TeamID, lf.OppID, lf.LastN = "", "", 0
	league, ltotal, err := s.aggregate(ctx, lf, group)
	if err != nil {
		return nil, err
	}
	out := make([]Bucket, 0, len(keys))
	for _, k := range keys {
		b := Bucket{Key: k}
		if t, ok := team[k]; ok {
			b = *t
		}
		if l, ok := league[k]; ok {
			b.LeagueShare = round(float64(l.Fights)/math.Max(1, float64(ltotal)), 3)
			b.LeagueWinRate = round(float64(l.Wins)/float64(l.Fights), 3)
		}
		out = append(out, b)
	}
	return out, nil
}

type TagCount struct {
	Tag        string  `json:"tag"`
	Label      string  `json:"label"`
	Count      int     `json:"count"`
	Share      float64 `json:"share"`
	LeagueRate float64 `json:"league_share"`
}

type SeriesPoint struct {
	SeriesID      string  `json:"series_id"`
	Date          string  `json:"date"`
	Event         string  `json:"event"`
	Opponent      string  `json:"opponent"`
	Games         int     `json:"games"`
	Fights        int     `json:"fights"`
	FightsPerGame float64 `json:"fights_per_game"`
	Wins          int     `json:"wins"`
	FPAE          float64 `json:"fpae"`
	ShouldWinLost int     `json:"should_win_lost"`
}

type Profile struct {
	Team      TeamSummary   `json:"team"`
	Scope     FightFilter   `json:"scope"`
	ByZone    []Bucket      `json:"by_zone"`
	ByMinute  []Bucket      `json:"by_minute"`
	LossTags  []TagCount    `json:"should_win_loss_tags"`
	Trend     []SeriesPoint `json:"trend"`
	ShouldWin []FightRow    `json:"top_should_win"`
	Insights  []string      `json:"insights"`
	League    *Baselines    `json:"league,omitempty"`
}

// TeamProfile summarizes a team's fight habits against the league in the
// same scope (league, event, year, or the team's last N series).
func (s *Store) TeamProfile(ctx context.Context, teamID string, scope FightFilter) (*Profile, error) {
	scope.TeamID = teamID
	scope.Kind = ""
	ts, err := s.Teams(ctx, TeamFilter{TeamID: teamID, League: scope.League, Event: scope.Event, Year: scope.Year, LastN: scope.LastN})
	if err != nil {
		return nil, err
	}
	if len(ts) == 0 {
		return nil, fmt.Errorf("no fights for team %s in this scope: %w", teamID, ErrNotFound)
	}
	p := &Profile{Team: ts[0], Scope: scope}
	if p.ByZone, err = s.withLeague(ctx, scope, "tf.zone", mapgeo.Zones); err != nil {
		return nil, err
	}
	if p.ByMinute, err = s.withLeague(ctx, scope, minuteExpr, MinuteBuckets); err != nil {
		return nil, err
	}
	if p.LossTags, err = s.lossTags(ctx, scope); err != nil {
		return nil, err
	}
	if p.Trend, err = s.trend(ctx, scope); err != nil {
		return nil, err
	}
	sw := scope
	sw.ShouldWin, sw.Limit = true, 5
	if p.ShouldWin, err = s.FindFights(ctx, sw); err != nil {
		return nil, err
	}
	lscope := scope
	lscope.TeamID, lscope.LastN = "", 0
	if lscope.League == "" && len(p.Team.Leagues) == 1 {
		lscope.League = p.Team.Leagues[0]
	}
	if p.League, err = s.LeagueBaselines(ctx, lscope); err != nil {
		return nil, err
	}
	p.Insights = insights(p)
	return p, nil
}

func (s *Store) lossTags(ctx context.Context, scope FightFilter) ([]TagCount, error) {
	count := func(f FightFilter) (map[string]int, int, error) {
		f.ShouldWin = true
		w := f.where()
		q := fmt.Sprintf(`SELECT coalesce(tf.tags, '') %s WHERE %s`, fightFrom, w.sql())
		rows, err := s.DB.QueryContext(ctx, q, w.args...)
		if err != nil {
			return nil, 0, err
		}
		defer rows.Close()
		m := map[string]int{}
		n := 0
		for rows.Next() {
			var t string
			if err := rows.Scan(&t); err != nil {
				return nil, 0, err
			}
			n++
			for _, tag := range splitTags(t) {
				m[tag]++
			}
		}
		return m, n, rows.Err()
	}
	team, n, err := count(scope)
	if err != nil {
		return nil, err
	}
	lf := scope
	lf.TeamID, lf.LastN = "", 0
	league, ln, err := count(lf)
	if err != nil {
		return nil, err
	}
	var out []TagCount
	for _, tag := range fights.TagOrder {
		out = append(out, TagCount{Tag: tag, Label: TagLabel(tag), Count: team[tag],
			Share:      round(float64(team[tag])/math.Max(1, float64(n)), 3),
			LeagueRate: round(float64(league[tag])/math.Max(1, float64(ln)), 3)})
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Count > out[b].Count })
	return out, nil
}

func (s *Store) trend(ctx context.Context, scope FightFilter) ([]SeriesPoint, error) {
	w := scope.where()
	q := fmt.Sprintf(`SELECT tf.series_id, strftime(min(tf.scheduled_start), '%%Y-%%m-%%d'), any_value(tf.event),
		any_value(coalesce(t2.name, tf.opp_id)), count(DISTINCT tf.game_id),
		count(*) FILTER (WHERE tf.won IS NOT NULL), coalesce(sum(tf.won), 0),
		coalesce(sum(tf.won - tf.p_win) FILTER (WHERE tf.won IS NOT NULL), 0),
		count(*) FILTER (WHERE tf.won = 0 AND tf.p_win >= %v)
		%s WHERE %s GROUP BY tf.series_id ORDER BY 2`, ShouldWinP, fightFrom, w.sql())
	rows, err := s.DB.QueryContext(ctx, q, w.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SeriesPoint{}
	for rows.Next() {
		var p SeriesPoint
		if err := rows.Scan(&p.SeriesID, &p.Date, &p.Event, &p.Opponent, &p.Games, &p.Fights, &p.Wins, &p.FPAE, &p.ShouldWinLost); err != nil {
			return nil, err
		}
		p.FPAE = round(p.FPAE, 2)
		if p.Games > 0 {
			p.FightsPerGame = round(float64(p.Fights)/float64(p.Games), 2)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ---------- league baselines ----------

type Baselines struct {
	Scope           FightFilter   `json:"scope"`
	Teams           int           `json:"teams"`
	Games           int           `json:"games"`
	Fights          int           `json:"fights"`
	FightsPerGame   float64       `json:"fights_per_game"`
	FavoredWinRate  float64       `json:"favored_win_rate"`
	FavoredLossRate float64       `json:"favored_loss_rate"`
	FPAEPer10StdDev float64       `json:"fpae_per_10_stddev"`
	ByZone          []Bucket      `json:"by_zone"`
	ByMinute        []Bucket      `json:"by_minute"`
	TopTeams        []TeamSummary `json:"top_fpae"`
	BottomTeams     []TeamSummary `json:"bottom_fpae"`
}

func (s *Store) LeagueBaselines(ctx context.Context, scope FightFilter) (*Baselines, error) {
	scope.TeamID, scope.OppID, scope.LastN, scope.Kind = "", "", 0, ""
	b := &Baselines{Scope: scope}
	ts, err := s.Teams(ctx, TeamFilter{League: scope.League, Event: scope.Event, Year: scope.Year})
	if err != nil {
		return nil, err
	}
	var fav, favLost, games int
	var per10 []float64
	for _, t := range ts {
		b.Fights += t.Fights
		games += t.Games
		fav += t.Favored
		favLost += t.ShouldWinLost
		if t.Fights >= 20 {
			per10 = append(per10, t.FPAEPer10)
		}
	}
	b.Teams = len(ts)
	b.Games = games / 2
	b.Fights /= 2 // every fight appears once per team
	if b.Games > 0 {
		b.FightsPerGame = round(float64(b.Fights)/float64(b.Games), 2)
	}
	if fav > 0 {
		b.FavoredLossRate = round(float64(favLost)/float64(fav), 3)
		b.FavoredWinRate = round(1-b.FavoredLossRate, 3)
	}
	b.FPAEPer10StdDev = round(stddev(per10), 2)
	agg, total, err := s.aggregate(ctx, scope, "tf.zone")
	if err != nil {
		return nil, err
	}
	for _, z := range mapgeo.Zones {
		if a, ok := agg[z]; ok {
			a.LeagueShare = round(float64(a.Fights)/math.Max(1, float64(total)), 3)
			a.LeagueWinRate = a.WinRate
			b.ByZone = append(b.ByZone, *a)
		}
	}
	agg, total, err = s.aggregate(ctx, scope, minuteExpr)
	if err != nil {
		return nil, err
	}
	for _, m := range MinuteBuckets {
		if a, ok := agg[m]; ok {
			a.LeagueShare = round(float64(a.Fights)/math.Max(1, float64(total)), 3)
			a.LeagueWinRate = a.WinRate
			b.ByMinute = append(b.ByMinute, *a)
		}
	}
	ranked := make([]TeamSummary, 0, len(ts))
	for _, t := range ts {
		if t.Fights >= 20 {
			ranked = append(ranked, t)
		}
	}
	sort.Slice(ranked, func(a, c int) bool { return ranked[a].FPAEPer10 > ranked[c].FPAEPer10 })
	n := min(3, len(ranked))
	b.TopTeams = ranked[:n]
	b.BottomTeams = ranked[len(ranked)-n:]
	return b, nil
}

func stddev(v []float64) float64 {
	if len(v) < 2 {
		return 0
	}
	var m float64
	for _, x := range v {
		m += x
	}
	m /= float64(len(v))
	var s float64
	for _, x := range v {
		s += (x - m) * (x - m)
	}
	return math.Sqrt(s / float64(len(v)-1))
}

// ---------- insights ----------

func zoneLabel(z string) string {
	return strings.ReplaceAll(z, "_", " ")
}

func insights(p *Profile) []string {
	var out []string
	t := p.Team
	if t.Fights == 0 {
		return out
	}
	dir := "more"
	if t.FPAE < 0 {
		dir = "fewer"
	}
	out = append(out, fmt.Sprintf("%s won %.1f %s teamfights than their setups predicted (%d fights, FPAE %+.1f per 10 fights).",
		t.Name, math.Abs(t.FPAE), dir, t.Fights, t.FPAEPer10))
	if t.Favored > 0 && p.League != nil {
		out = append(out, fmt.Sprintf("When favored (≥%.0f%%) they lost %d of %d fights (%.0f%%; league %.0f%%).",
			ShouldWinP*100, t.ShouldWinLost, t.Favored, t.FavoredLoss*100, p.League.FavoredLossRate*100))
	}
	// Where they fight more than the league.
	var best *Bucket
	for i := range p.ByZone {
		b := &p.ByZone[i]
		if b.Fights >= 5 && (best == nil || b.Share-b.LeagueShare > best.Share-best.LeagueShare) {
			best = b
		}
	}
	if best != nil && best.Share-best.LeagueShare > 0.02 {
		out = append(out, fmt.Sprintf("They fight in the %s more than the league (%.0f%% of fights vs %.0f%%), winning %.0f%% there.",
			zoneLabel(best.Key), best.Share*100, best.LeagueShare*100, best.WinRate*100))
	}
	// Best and worst game phase by FPAE.
	var hi, lo *Bucket
	for i := range p.ByMinute {
		b := &p.ByMinute[i]
		if b.Fights < 8 {
			continue
		}
		if hi == nil || b.FPAE > hi.FPAE {
			hi = b
		}
		if lo == nil || b.FPAE < lo.FPAE {
			lo = b
		}
	}
	if hi != nil && hi.FPAE > 1 {
		out = append(out, fmt.Sprintf("Strongest phase: minutes %s (FPAE %+.1f over %d fights).", hi.Key, hi.FPAE, hi.Fights))
	}
	if lo != nil && lo.FPAE < -1 {
		out = append(out, fmt.Sprintf("Weakest phase: minutes %s (FPAE %+.1f over %d fights).", lo.Key, lo.FPAE, lo.Fights))
	}
	if len(p.LossTags) > 0 && p.LossTags[0].Count > 0 {
		tg := p.LossTags[0]
		out = append(out, fmt.Sprintf("Most common pattern in favored fights they lost: %s (%d of %d; league share %.0f%%).",
			strings.ToLower(tg.Label), tg.Count, t.ShouldWinLost, tg.LeagueRate*100))
	}
	return out
}
