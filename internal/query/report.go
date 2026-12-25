package query

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"fws/internal/fights"
)

type HeatPoint struct {
	FightID string  `json:"fight_id"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Won     *bool   `json:"won"`
	PWin    float64 `json:"p_win"`
	Minute  float64 `json:"minute"`
}

type ChampCount struct {
	Champion string `json:"champion"`
	Count    int    `json:"count"`
}

type HeadToHead struct {
	Fights    int        `json:"fights"`
	OppWins   int        `json:"opponent_wins"`
	OppFPAE   float64    `json:"opponent_fpae"`
	Recent    []FightRow `json:"recent"`
	OurTeam   string     `json:"our_team"`
	OurTeamID string     `json:"our_team_id"`
}

type OpponentReport struct {
	ByGold      []Bucket     `json:"by_gold_state"`
	Rank        int          `json:"fpae_rank"`
	RankedTeams int          `json:"league_teams"`
	RankLeague  string       `json:"rank_league"`
	Profile     *Profile     `json:"profile"`
	LastN       int          `json:"last_n"`
	Heat        []HeatPoint  `json:"heat"`
	Picks       []ChampCount `json:"picks"`
	Bans        []ChampCount `json:"bans"`
	Steals      []FightRow   `json:"steals"` // fights they won as clear underdogs
	Throws      []FightRow   `json:"throws"` // fights they lost as clear favorites
	H2H         *HeadToHead  `json:"head_to_head,omitempty"`
	Summary     []string     `json:"summary"`
}

// OpponentReport is the pre-match brief on an opponent over its last N
// series, optionally with head-to-head history against our team.
func (s *Store) OpponentReport(ctx context.Context, oppID, ourID string, lastN int) (*OpponentReport, error) {
	if lastN <= 0 {
		lastN = 10
	}
	scope := FightFilter{LastN: lastN}
	prof, err := s.TeamProfile(ctx, oppID, scope)
	if err != nil {
		return nil, err
	}
	r := &OpponentReport{Profile: prof, LastN: lastN}
	const goldCase = `CASE WHEN tf.gold_lead_k <= -3 THEN 'behind_big' WHEN tf.gold_lead_k < -1 THEN 'behind'
    WHEN tf.gold_lead_k <= 1 THEN 'even' WHEN tf.gold_lead_k < 3 THEN 'ahead' ELSE 'ahead_big' END`
	scope.TeamID = oppID
	r.ByGold, err = s.withLeague(ctx, scope, goldCase, []string{"behind_big", "behind", "even", "ahead", "ahead_big"})
	if err != nil {
		return nil, err
	}
	// Rank on one common history for every team in the opponent's main league.
	err = s.DB.QueryRowContext(ctx, `WITH main AS (
        SELECT league FROM team_fights WHERE team_id=? AND kind='teamfight' AND won IS NOT NULL AND p_win IS NOT NULL
        GROUP BY league ORDER BY count(*) DESC,league LIMIT 1
    ), scores AS (
        SELECT team_id,league,sum(won-p_win)/count(DISTINCT game_id) AS per_game
        FROM team_fights JOIN main USING (league) WHERE kind='teamfight' AND won IS NOT NULL AND p_win IS NOT NULL
        GROUP BY team_id,league
    ), ranked AS (
        SELECT team_id,league,rank() OVER (ORDER BY per_game DESC) AS position,count(*) OVER () AS total FROM scores
    ) SELECT coalesce(max(league),''), coalesce(max(position),0),coalesce(max(total),0) FROM ranked WHERE team_id=?`, oppID, oppID).Scan(&r.RankLeague, &r.Rank, &r.RankedTeams)
	if err != nil {
		return nil, err
	}

	f := FightFilter{TeamID: oppID, LastN: lastN, Limit: 500, Sort: "time"}
	all, err := s.FindFights(ctx, f)
	if err != nil {
		return nil, err
	}
	for _, fr := range all {
		r.Heat = append(r.Heat, HeatPoint{FightID: fr.FightID, X: fr.X, Y: fr.Y, Won: fr.Won, PWin: round(fr.PWin, 3), Minute: round(fr.TStart/60, 1)})
	}
	if r.Steals, err = s.FindFights(ctx, FightFilter{TeamID: oppID, LastN: lastN, Outcome: "won", MaxP: 0.35, Limit: 5, Sort: "date_desc"}); err != nil {
		return nil, err
	}
	if r.Throws, err = s.FindFights(ctx, FightFilter{TeamID: oppID, LastN: lastN, ShouldWin: true, Limit: 5}); err != nil {
		return nil, err
	}
	if r.Picks, err = s.draft(ctx, oppID, lastN, "pick"); err != nil {
		return nil, err
	}
	if r.Bans, err = s.draft(ctx, oppID, lastN, "ban"); err != nil {
		return nil, err
	}
	if ourID != "" && ourID != oppID {
		h := &HeadToHead{OurTeamID: ourID}
		_ = s.DB.QueryRowContext(ctx, `SELECT name FROM teams WHERE team_id = ?`, ourID).Scan(&h.OurTeam)
		rows, err := s.FindFights(ctx, FightFilter{TeamID: oppID, OppID: ourID, Limit: 500, Sort: "date_desc"})
		if err != nil {
			return nil, err
		}
		var exp float64
		for _, fr := range rows {
			if fr.Won == nil {
				continue
			}
			h.Fights++
			exp += fr.PWin
			if *fr.Won {
				h.OppWins++
			}
		}
		h.OppFPAE = round(float64(h.OppWins)-exp, 2)
		if len(rows) > 5 {
			rows = rows[:5]
		}
		h.Recent = rows
		r.H2H = h
	}
	r.Summary = append(r.Summary, prof.Insights...)
	if len(r.Picks) > 0 {
		var top []string
		for i, c := range r.Picks {
			if i == 5 {
				break
			}
			top = append(top, fmt.Sprintf("%s (%d)", c.Champion, c.Count))
		}
		r.Summary = append(r.Summary, "Most-picked champions in this window: "+strings.Join(top, ", ")+".")
	}
	if r.H2H != nil && r.H2H.Fights > 0 {
		r.Summary = append(r.Summary, fmt.Sprintf("Head-to-head vs %s: they won %d of %d teamfights (FPAE %+.1f).",
			r.H2H.OurTeam, r.H2H.OppWins, r.H2H.Fights, r.H2H.OppFPAE))
	}
	return r, nil
}

func (s *Store) draft(ctx context.Context, teamID string, lastN int, action string) ([]ChampCount, error) {
	rows, err := s.DB.QueryContext(ctx, `
		WITH recent AS (
			SELECT DISTINCT g.series_id, s.scheduled_start FROM games g JOIN series s USING (series_id)
			WHERE g.blue_team_id = ? OR g.red_team_id = ? ORDER BY s.scheduled_start DESC LIMIT ?)
		SELECT d.champion, count(*) FROM draft d JOIN games g USING (game_id)
		WHERE g.series_id IN (SELECT series_id FROM recent) AND d.team_id = ? AND d.action = ?
		GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 10`, teamID, teamID, lastN, teamID, action)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChampCount{}
	for rows.Next() {
		var c ChampCount
		if err := rows.Scan(&c.Champion, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type Comparison struct {
	A *Profile `json:"a"`
	B *Profile `json:"b"`
}

func (s *Store) CompareTeams(ctx context.Context, a, b string, scope FightFilter) (*Comparison, error) {
	pa, err := s.TeamProfile(ctx, a, scope)
	if err != nil {
		return nil, err
	}
	pb, err := s.TeamProfile(ctx, b, scope)
	if err != nil {
		return nil, err
	}
	// Trim bulky parts for side-by-side use.
	pa.Trend, pb.Trend = nil, nil
	return &Comparison{A: pa, B: pb}, nil
}

// ---------- meta ----------

type Meta struct {
	ModelVersion string            `json:"model_version"`
	Holdout      json.RawMessage   `json:"holdout"`
	TrainedOn    map[string]int    `json:"trained_on"`
	Features     []string          `json:"features"`
	Labels       map[string]string `json:"labels"`
	Counts       map[string]int    `json:"counts"`
	Leagues      []string          `json:"leagues"`
	Events       []EventInfo       `json:"events"`
	ShouldWinP   float64           `json:"should_win_p"`
	TagLabels    map[string]string `json:"tag_labels"`
	ReviewTags   map[string]int    `json:"review_tags"`
}

type EventInfo struct {
	Event  string `json:"event"`
	League string `json:"league"`
	Year   int    `json:"year"`
	Series int    `json:"series"`
}

func (s *Store) Meta(ctx context.Context) (*Meta, error) {
	m := &Meta{Counts: map[string]int{}, ShouldWinP: ShouldWinP, TagLabels: map[string]string{}}
	if s.Model != nil {
		m.ModelVersion, m.Holdout, m.TrainedOn = s.Model.Version, s.Model.Holdout, s.Model.TrainedOn
		m.Features, m.Labels = s.Model.Features, s.Model.Labels
	}
	for _, t := range []string{"series", "games", "fights"} {
		var n int
		if err := s.DB.QueryRowContext(ctx, "SELECT count(*) FROM "+t).Scan(&n); err != nil {
			return nil, err
		}
		m.Counts[t] = n
	}
	var n int
	_ = s.DB.QueryRowContext(ctx, "SELECT count(*) FROM fights WHERE kind = 'teamfight'").Scan(&n)
	m.Counts["teamfights"] = n
	m.ReviewTags = map[string]int{}
	losses, covered := 0, 0
	rowsByTag, err := s.DB.QueryContext(ctx, `SELECT coalesce(tags,'') FROM team_fights
      WHERE kind='teamfight' AND won=0 AND p_win>=?`, ShouldWinP)
	if err != nil {
		return nil, err
	}
	for rowsByTag.Next() {
		var value string
		if err := rowsByTag.Scan(&value); err != nil {
			rowsByTag.Close()
			return nil, err
		}
		losses++
		tags := splitTags(value)
		if len(tags) > 0 {
			covered++
		}
		for _, tag := range tags {
			m.ReviewTags[tag]++
		}
	}
	rowsByTag.Close()
	if err := rowsByTag.Err(); err != nil {
		return nil, err
	}
	m.Counts["favored_losses"] = losses
	m.Counts["tagged_losses"] = covered
	rows, err := s.DB.QueryContext(ctx, `SELECT event, league, year(min(scheduled_start)), count(*) FROM series
		GROUP BY event, league ORDER BY min(scheduled_start) DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var e EventInfo
		if err := rows.Scan(&e.Event, &e.League, &e.Year, &e.Series); err != nil {
			return nil, err
		}
		m.Events = append(m.Events, e)
		if !seen[e.League] {
			seen[e.League] = true
			m.Leagues = append(m.Leagues, e.League)
		}
	}
	for _, t := range fights.TagOrder {
		m.TagLabels[t] = TagLabel(t)
	}
	return m, rows.Err()
}
