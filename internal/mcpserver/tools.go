// Package mcpserver defines the fight-analysis tools once and exposes them
// over MCP (stdio and streamable HTTP). The coach agent uses the same registry,
// so agents in JetBrains Air, Claude or Junie see exactly what the app's chat sees.
package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/amilak/fights-we-should-win/internal/fights"
	"github.com/amilak/fights-we-should-win/internal/query"
)

// Tool is one callable tool with a JSON Schema input.
type Tool struct {
	Name        string
	Description string
	Schema      map[string]any
	Run         func(ctx context.Context, args json.RawMessage) (any, error)
}

func obj(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func num(desc string) map[string]any { return map[string]any{"type": "number", "description": desc} }
func integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func enum(desc string, vals ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": vals}
}

var scopeProps = map[string]any{
	"league": str("League code: LCS, LCK, LEC, LTA North, LTA South, LTA Cross-Conference. Optional."),
	"split":  str("Exact event name, e.g. 'LCS - Split 3 2026' (see list_teams/splits). Optional."),
	"year":   str("Season year, e.g. '2026'. Optional."),
	"last_n": integer("Only the team's most recent N series. Optional."),
}

func withScope(p map[string]any) map[string]any {
	for k, v := range scopeProps {
		p[k] = v
	}
	return p
}

type scopeArgs struct {
	League string `json:"league"`
	Split  string `json:"split"`
	Year   string `json:"year"`
	LastN  int    `json:"last_n"`
}

func (s scopeArgs) scope() query.Scope {
	return query.Scope{League: s.League, Split: s.Split, Year: s.Year, LastN: s.LastN}
}

// Tools returns the registry bound to a query layer.
func Tools(q *query.Q) []Tool {
	zones := strings.Join(fights.Zones, ", ")
	tags := []string{fights.TagOutnumbered, fights.TagLate, fights.TagCarry, fights.TagUlts, fights.TagOffObj}
	return []Tool{
		{
			Name: "list_teams",
			Description: "Find League of Legends teams by name or league. Returns team_id, name, fight record " +
				"(teamfights won/lost), expected wins from the pre-fight model, FPAE (fight performance above expected = " +
				"actual fight wins minus expected), and should_win_lost (fights with p(win) >= 0.65 that were lost).",
			Schema: obj(withScope(map[string]any{"name": str("Part of the team name, e.g. 'Cloud9' or 'Liquid'. Optional.")})),
			Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					scopeArgs
					Name string `json:"name"`
				}
				if err := unmarshal(raw, &a); err != nil {
					return nil, err
				}
				teams, err := q.ListTeams(ctx, a.scope(), a.Name)
				if err != nil {
					return nil, err
				}
				if len(teams) == 0 {
					return map[string]any{"teams": []any{}, "note": "No teams match that name and scope."}, nil
				}
				return map[string]any{"teams": teams}, nil
			},
		},
		{
			Name: "find_fights",
			Description: "Search teamfights from one team's point of view. Filter by opponent, outcome, pre-fight win " +
				"probability range, map zone, game-minute range, loss tag, and scope. should_win=true returns fights the team " +
				"was favored in (p_win >= 0.65) and lost. Every fight has a fight_id to cite and to pass to get_fight. " +
				"Zones: " + zones + ".",
			Schema: obj(withScope(map[string]any{
				"team":       str("Team name or team_id (required)."),
				"opponent":   str("Opponent name or team_id. Optional."),
				"outcome":    enum("Fight result for the team. Optional.", "won", "lost", "even"),
				"should_win": boolean("Only favored fights (p_win >= 0.65) that were lost."),
				"min_p":      num("Minimum pre-fight win probability for the team, 0-1."),
				"max_p":      num("Maximum pre-fight win probability for the team, 0-1."),
				"zone":       str("One zone or a comma-separated list. Use dragon_pit,bot_river for 'around dragon', baron_pit,top_river for 'around Baron'."),
				"min_minute": num("Earliest game minute."),
				"max_minute": num("Latest game minute (exclusive)."),
				"tag":        enum("Loss tag (only matches lost fights).", tags...),
				"series_id":  str("Restrict to one series."),
				"sort":       enum("Order. Default p_desc.", "p_desc", "p_asc", "date_desc", "date_asc"),
				"limit":      integer("Max fights to return (default 15, max 50)."),
			}), "team"),
			Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					scopeArgs
					Team      string  `json:"team"`
					Opponent  string  `json:"opponent"`
					Outcome   string  `json:"outcome"`
					ShouldWin bool    `json:"should_win"`
					MinP      float64 `json:"min_p"`
					MaxP      float64 `json:"max_p"`
					Zone      string  `json:"zone"`
					MinMinute float64 `json:"min_minute"`
					MaxMinute float64 `json:"max_minute"`
					Tag       string  `json:"tag"`
					SeriesID  string  `json:"series_id"`
					Sort      string  `json:"sort"`
					Limit     int     `json:"limit"`
				}
				if err := unmarshal(raw, &a); err != nil {
					return nil, err
				}
				team, err := q.ResolveTeam(ctx, a.Team)
				if err != nil {
					return nil, err
				}
				opp := ""
				if a.Opponent != "" {
					o, err := q.ResolveTeam(ctx, a.Opponent)
					if err != nil {
						return nil, err
					}
					opp = o.TeamID
				}
				if a.Limit <= 0 {
					a.Limit = 15
				}
				if a.Limit > 50 {
					a.Limit = 50
				}
				page, err := q.FindFights(ctx, query.FightFilter{
					TeamID: team.TeamID, OpponentID: opp, Outcome: a.Outcome, ShouldWin: a.ShouldWin,
					MinP: a.MinP, MaxP: a.MaxP, Zone: a.Zone, MinMinute: a.MinMinute, MaxMinute: a.MaxMinute,
					Tag: a.Tag, SeriesID: a.SeriesID, Sort: a.Sort, Limit: a.Limit, Scope: a.scope(),
				})
				if err != nil {
					return nil, err
				}
				out := map[string]any{"team": team.Name, "team_id": team.TeamID, "total": page.Total, "fights": compactFights(page.Fights)}
				if page.Total == 0 {
					out["note"] = "No fights match these filters."
				} else if page.Total > len(page.Fights) {
					out["note"] = fmt.Sprintf("Showing %d of %d matching fights.", len(page.Fights), page.Total)
				}
				return out, nil
			},
		},
		{
			Name: "get_fight",
			Description: "Full replay and explanation of one fight: kill timeline with players and champions, who was " +
				"near at the start, pre-fight features, the model's per-feature contributions (log-odds, blue's view), " +
				"p(win) per side, objectives taken, and loss tags per side.",
			Schema: obj(map[string]any{"fight_id": str("Fight id, e.g. '3000374-g4-10'.")}, "fight_id"),
			Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					FightID string `json:"fight_id"`
				}
				if err := unmarshal(raw, &a); err != nil {
					return nil, err
				}
				d, err := q.GetFight(ctx, a.FightID)
				if err == query.ErrNotFound {
					return map[string]any{"note": "No fight with id " + a.FightID}, nil
				}
				if err != nil {
					return nil, err
				}
				if len(d.Contributions) > 8 {
					d.Contributions = d.Contributions[:8]
				}
				d.Features = nil
				return d, nil
			},
		},
		{
			Name: "team_fight_profile",
			Description: "A team's fight habits compared with its league: FPAE, fights per game, win rate and FPAE by " +
				"zone, by game minute and by gold state, most common loss tags, most-picked champions, and the top " +
				"should-win fights it lost.",
			Schema: obj(withScope(map[string]any{"team": str("Team name or team_id.")}), "team"),
			Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					scopeArgs
					Team string `json:"team"`
				}
				if err := unmarshal(raw, &a); err != nil {
					return nil, err
				}
				team, err := q.ResolveTeam(ctx, a.Team)
				if err != nil {
					return nil, err
				}
				p, err := q.TeamProfile(ctx, team.TeamID, a.scope())
				if err != nil {
					return nil, err
				}
				return compactProfile(p), nil
			},
		},
		{
			Name: "opponent_report",
			Description: "Pre-match brief on an opponent over its last N series (default 10): where and when it " +
				"fights, FPAE vs league and rank, loss tags, picks, plain-language insights, and head-to-head fights " +
				"against 'us' when given.",
			Schema: obj(withScope(map[string]any{
				"opponent": str("Opponent team name or team_id."),
				"us":       str("Our team name or team_id, for head-to-head. Optional."),
			}), "opponent"),
			Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					scopeArgs
					Opponent string `json:"opponent"`
					Us       string `json:"us"`
				}
				if err := unmarshal(raw, &a); err != nil {
					return nil, err
				}
				opp, err := q.ResolveTeam(ctx, a.Opponent)
				if err != nil {
					return nil, err
				}
				us := ""
				if a.Us != "" {
					u, err := q.ResolveTeam(ctx, a.Us)
					if err != nil {
						return nil, err
					}
					us = u.TeamID
				}
				r, err := q.OpponentReport(ctx, opp.TeamID, us, a.scope())
				if err != nil {
					return nil, err
				}
				out := map[string]any{
					"opponent": compactProfile(r.Opponent), "fpae_rank": r.FPAERank, "league_teams": r.LeagueTeams,
					"insights": r.Insights,
				}
				if r.Us != nil {
					out["us"] = r.Us
				}
				if r.HeadToHead != nil {
					h := *r.HeadToHead
					out["head_to_head"] = map[string]any{"series": h.Series, "fights": h.Fights, "our_wins": h.OurWins,
						"our_fpae": query.Round(h.OurFPAE, 2), "recent": compactFights(h.Recent)}
				}
				return out, nil
			},
		},
		{
			Name:        "compare_teams",
			Description: "Two teams side by side on the same fight metrics (FPAE, win rate, should-win losses, zones, minutes) in the same scope.",
			Schema: obj(withScope(map[string]any{
				"team_a": str("First team name or team_id."),
				"team_b": str("Second team name or team_id."),
			}), "team_a", "team_b"),
			Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				var a struct {
					scopeArgs
					A string `json:"team_a"`
					B string `json:"team_b"`
				}
				if err := unmarshal(raw, &a); err != nil {
					return nil, err
				}
				out := map[string]any{}
				for k, name := range map[string]string{"team_a": a.A, "team_b": a.B} {
					t, err := q.ResolveTeam(ctx, name)
					if err != nil {
						return nil, err
					}
					p, err := q.TeamProfile(ctx, t.TeamID, a.scope())
					if err != nil {
						return nil, err
					}
					out[k] = compactProfile(p)
				}
				return out, nil
			},
		},
	}
}

func unmarshal(raw json.RawMessage, v any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}

// compactFights trims fight rows for agents.
func compactFights(fs []query.FightRow) []map[string]any {
	out := make([]map[string]any, 0, len(fs))
	for _, f := range fs {
		m := map[string]any{
			"fight_id": f.FightID, "date": f.Date, "split": f.Split, "game": f.GameNo,
			"vs": f.OpponentName, "side": f.Side, "minute": query.Round(f.Minute, 1), "zone": f.ZoneLabel,
			"p_win": query.Round(f.PWin, 3), "result": f.Result, "kills": fmt.Sprintf("%d-%d", f.KillsFor, f.KillsAgainst),
			"gold_lead_k": query.Round(f.GoldLeadK, 1), "won_game": f.WonGame,
		}
		if f.ObjFor != "" {
			m["objectives_for"] = f.ObjFor
		}
		if f.ObjAgainst != "" {
			m["objectives_against"] = f.ObjAgainst
		}
		if f.ObjectiveUp != "" {
			m["objective_up"] = f.ObjectiveUp
		}
		if len(f.TagLabels) > 0 {
			m["loss_tags"] = f.TagLabels
		}
		out = append(out, m)
	}
	return out
}

func compactProfile(p *query.Profile) map[string]any {
	buckets := func(bs []query.Bucket) []map[string]any {
		var out []map[string]any
		for _, b := range bs {
			if b.Fights == 0 {
				continue
			}
			out = append(out, map[string]any{
				"bucket": b.Label, "fights": b.Fights, "win_rate": query.Round(b.WinRate, 3),
				"fpae": query.Round(b.FPAE, 2), "should_win_lost": b.ShouldWinLost,
				"share": query.Round(b.Share, 3), "league_share": query.Round(b.LeagueShare, 3),
				"league_win_rate": query.Round(b.LeagueWinRate, 3),
			})
		}
		return out
	}
	m := map[string]any{
		"team": p.Team, "scope": p.Scope, "fights_per_game": query.Round(p.FightsPerGame, 2),
		"by_zone": buckets(p.ByZone), "by_minute": buckets(p.ByMinute), "by_gold_state": buckets(p.ByGold),
		"loss_tags": p.LossTags, "picks": p.Picks, "top_should_win_lost": compactFights(p.ShouldWin),
	}
	if p.Baseline != nil {
		m["league_baseline"] = map[string]any{
			"fights_per_game":          query.Round(p.Baseline.FightsPerGame, 2),
			"favored_win_rate":         query.Round(p.Baseline.FavoredWinRate, 3),
			"should_win_lost_per_game": query.Round(p.Baseline.ShouldWinLostPerGame, 3),
			"fpae_per_game_sd":         query.Round(p.Baseline.FPAEPerGameSD, 3),
		}
	}
	return m
}
