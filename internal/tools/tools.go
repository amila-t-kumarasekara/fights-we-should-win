// Package tools defines the coaching tools once. The MCP server exposes
// them to any agent (JetBrains Air, Junie, Claude), and the in-app coach
// agent calls the same functions directly.
package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"

	"fws/internal/query"
)

type Tool struct {
	Name        string
	Description string
	Schema      *jsonschema.Schema
	Call        func(ctx context.Context, args json.RawMessage) (any, error)
}

func define[In any](name, desc string, h func(context.Context, In) (any, error)) Tool {
	s, err := jsonschema.For[In](nil)
	if err != nil {
		panic(fmt.Sprintf("schema for %s: %v", name, err))
	}
	return Tool{Name: name, Description: desc, Schema: s, Call: func(ctx context.Context, raw json.RawMessage) (any, error) {
		var in In
		if len(raw) > 0 && string(raw) != "null" {
			if err := json.Unmarshal(raw, &in); err != nil {
				return nil, fmt.Errorf("invalid arguments: %w", err)
			}
		}
		return h(ctx, in)
	}}
}

type ListTeamsIn struct {
	Query  string `json:"query,omitempty" jsonschema:"part of a team name, e.g. 'Cloud9' or 'Liquid'"`
	League string `json:"league,omitempty" jsonschema:"league: LCS, LCK, LEC, LTA North, LTA South, LTA Cross-Conference"`
	Event  string `json:"event,omitempty" jsonschema:"part of an event (split) name, e.g. 'Split 2 2026'"`
	Year   int    `json:"year,omitempty" jsonschema:"season year, 2025 or 2026"`
}

type FindFightsIn struct {
	Team      string  `json:"team" jsonschema:"team name or ID whose point of view to use"`
	Opponent  string  `json:"opponent,omitempty" jsonschema:"only fights against this team (name or ID)"`
	Outcome   string  `json:"outcome,omitempty" jsonschema:"won, lost, even or any (default any)"`
	ShouldWin bool    `json:"should_win,omitempty" jsonschema:"only fights the team was favored in (p_win >= 0.65) and lost"`
	MinP      float64 `json:"min_p,omitempty" jsonschema:"minimum retrospective win estimate for the team (0-1)"`
	MaxP      float64 `json:"max_p,omitempty" jsonschema:"maximum retrospective win estimate for the team (0-1)"`
	Zone      string  `json:"zone,omitempty" jsonschema:"baron_pit, dragon_pit, river, top_lane, mid_lane, bot_lane, blue_top_jungle, blue_bot_jungle, red_top_jungle, red_bot_jungle, blue_base, red_base"`
	MinMinute float64 `json:"min_minute,omitempty" jsonschema:"earliest game minute of the fight start"`
	MaxMinute float64 `json:"max_minute,omitempty" jsonschema:"latest game minute of the fight start"`
	Event     string  `json:"event,omitempty" jsonschema:"part of an event (split) name, e.g. 'Split 2 2026'"`
	Year      int     `json:"year,omitempty" jsonschema:"season year"`
	Tag       string  `json:"tag,omitempty" jsonschema:"loss tag on the team: outnumbered_start, late_arrival, carry_caught_first, ultimates_down, fought_off_objective, isolated_carry, enemy_base, objective_conceded, two_early_deaths"`
	LastN     int     `json:"last_n,omitempty" jsonschema:"only the team's last N series"`
	Kind      string  `json:"kind,omitempty" jsonschema:"teamfight (default), skirmish, pick or any"`
	Sort      string  `json:"sort,omitempty" jsonschema:"p_desc (default), date_desc or time"`
	Limit     int     `json:"limit,omitempty" jsonschema:"max rows (default 20, max 100)"`
}

type GetFightIn struct {
	FightID string `json:"fight_id" jsonschema:"fight ID, e.g. 'c90197cec4-07'"`
}

type ProfileIn struct {
	Team   string `json:"team" jsonschema:"team name or ID"`
	Event  string `json:"event,omitempty" jsonschema:"part of an event (split) name"`
	League string `json:"league,omitempty" jsonschema:"league to compare against"`
	Year   int    `json:"year,omitempty" jsonschema:"season year"`
	LastN  int    `json:"last_n,omitempty" jsonschema:"only the team's last N series"`
}

type OpponentIn struct {
	Opponent string `json:"opponent" jsonschema:"the opponent to scout (name or ID)"`
	OurTeam  string `json:"our_team,omitempty" jsonschema:"our team, for head-to-head history (name or ID)"`
	LastN    int    `json:"last_n,omitempty" jsonschema:"opponent's last N series (default 10)"`
}

type ScoutIn struct {
	OurTeam    string `json:"our_team" jsonschema:"your team name or ID"`
	Opponent   string `json:"opponent" jsonschema:"team to scout"`
	Last       int    `json:"last_n,omitempty" jsonschema:"last N series, default 10"`
	Game       int    `json:"game,omitempty" jsonschema:"game number in series from 1 to 5"`
	HeadToHead bool   `json:"head_to_head,omitempty" jsonschema:"restrict to games against our team"`
	Champion   string `json:"champion,omitempty" jsonschema:"champion name, use with status"`
	Status     string `json:"status,omitempty" jsonschema:"open, banned against opponent (banned) or picked by them (picked)"`
	Patch      string `json:"patch,omitempty"`
}

type CompareIn struct {
	TeamA  string `json:"team_a" jsonschema:"first team (name or ID)"`
	TeamB  string `json:"team_b" jsonschema:"second team (name or ID)"`
	Event  string `json:"event,omitempty" jsonschema:"part of an event (split) name"`
	League string `json:"league,omitempty" jsonschema:"league scope"`
	Year   int    `json:"year,omitempty" jsonschema:"season year"`
	LastN  int    `json:"last_n,omitempty" jsonschema:"each team's last N series"`
}

type BaselinesIn struct {
	League string `json:"league,omitempty" jsonschema:"league, e.g. LCS"`
	Event  string `json:"event,omitempty" jsonschema:"part of an event (split) name"`
	Year   int    `json:"year,omitempty" jsonschema:"season year"`
}

// compactFight drops the per-second replay frames, which agents don't need.
type compactFight struct {
	*query.FightDetail
	Frames any `json:"frames,omitempty"`
}

// All returns every tool bound to a store.
func All(s *query.Store) []Tool {
	resolve := func(ctx context.Context, name string) (string, error) {
		if name == "" {
			return "", nil
		}
		id, _, err := s.ResolveTeam(ctx, name)
		return id, err
	}
	return []Tool{
		define("list_teams",
			"Find League of Legends teams by name, league, event or year. Returns team IDs with fight count, fight win rate, FPAE (fight wins above expected) and should-win fights lost.",
			func(ctx context.Context, in ListTeamsIn) (any, error) {
				return s.Teams(ctx, query.TeamFilter{Query: in.Query, League: in.League, Event: in.Event, Year: in.Year})
			}),
		define("find_fights",
			"Search detected fights from one team's point of view. Each row has the fight_id, retrospective win estimate (p_win), outcome, zone, game minute, loss tags and the top model reasons. Use should_win=true for fights the team was favored in and lost.",
			func(ctx context.Context, in FindFightsIn) (any, error) {
				team, err := resolve(ctx, in.Team)
				if err != nil {
					return nil, err
				}
				if team == "" {
					return nil, fmt.Errorf("team is required")
				}
				opp, err := resolve(ctx, in.Opponent)
				if err != nil {
					return nil, err
				}
				limit := in.Limit
				if limit <= 0 {
					limit = 20
				}
				limit = min(limit, 100)
				rows, err := s.FindFights(ctx, query.FightFilter{TeamID: team, OppID: opp, Outcome: in.Outcome,
					ShouldWin: in.ShouldWin, MinP: in.MinP, MaxP: in.MaxP, Zone: in.Zone, MinMinute: in.MinMinute,
					MaxMinute: in.MaxMinute, Event: in.Event, Year: in.Year, Tag: in.Tag, LastN: in.LastN,
					Kind: in.Kind, Sort: in.Sort, Limit: limit})
				if err != nil {
					return nil, err
				}
				return map[string]any{"count": len(rows), "fights": rows}, nil
			}),
		define("get_fight",
			"Full explanation of one fight: teams, players and champions, kill timeline, who arrived when, recorded setup features, per-feature contributions to the win probability (log-odds toward blue), loss tags for both sides and a plain-language summary.",
			func(ctx context.Context, in GetFightIn) (any, error) {
				d, err := s.GetFight(ctx, in.FightID)
				if err != nil {
					return nil, err
				}
				return compactFight{FightDetail: d}, nil
			}),
		define("team_fight_profile",
			"A team's teamfight habits compared with its league in the same scope: FPAE, fight share and win rate by map zone and by game minute, the most common loss tags in favored fights they lost, a per-series trend, top should-win fights and written insights.",
			func(ctx context.Context, in ProfileIn) (any, error) {
				team, err := resolve(ctx, in.Team)
				if err != nil {
					return nil, err
				}
				return s.TeamProfile(ctx, team, query.FightFilter{Event: in.Event, League: in.League, Year: in.Year, LastN: in.LastN})
			}),
		define("opponent_report",
			"Pre-match scouting brief on an opponent over its last N series: where and when they fight, FPAE by zone and minute against the league, most-picked and banned champions, fights they stole as underdogs, favored fights they threw, and head-to-head history with our team.",
			func(ctx context.Context, in OpponentIn) (any, error) {
				opp, err := resolve(ctx, in.Opponent)
				if err != nil {
					return nil, err
				}
				ours, err := resolve(ctx, in.OurTeam)
				if err != nil {
					return nil, err
				}
				r, err := s.OpponentReport(ctx, opp, ours, in.LastN)
				if err != nil {
					return nil, err
				}
				r.Heat = nil // map points are for the UI
				return r, nil
			}),
		define("scout_draft",
			"Scout opponent draft tendencies and review suggestions, including champion and player pairs. Results are from the opponent perspective. Example IDs link to replays. Report sample sizes and avoid causal claims.",
			func(ctx context.Context, in ScoutIn) (any, error) {
				ours, err := resolve(ctx, in.OurTeam)
				if err != nil {
					return nil, err
				}
				opp, err := resolve(ctx, in.Opponent)
				if err != nil {
					return nil, err
				}
				r, err := s.Scouting(ctx, query.ScoutFilter{Team: ours, Opponent: opp, Last: in.Last, Game: in.Game,
					HeadToHead: in.HeadToHead, Champion: in.Champion, Status: in.Status, Patch: in.Patch})
				if err != nil {
					return nil, err
				}
				for _, items := range []*[]query.Pattern{&r.Picks, &r.First, &r.Bans, &r.Pairs, &r.Players, &r.Openers, &r.Zones} {
					if len(*items) > 3 {
						*items = (*items)[:3]
					}
				}
				r.Meetings = nil
				return r, nil
			}),
		define("compare_teams",
			"Two teams side by side on the same fight metrics and scope (FPAE, zones, game phase, loss tags).",
			func(ctx context.Context, in CompareIn) (any, error) {
				a, err := resolve(ctx, in.TeamA)
				if err != nil {
					return nil, err
				}
				b, err := resolve(ctx, in.TeamB)
				if err != nil {
					return nil, err
				}
				return s.CompareTeams(ctx, a, b, query.FightFilter{Event: in.Event, League: in.League, Year: in.Year, LastN: in.LastN})
			}),
		define("league_baselines",
			"League averages for a scope: fights per game, how often favored teams lose, spread of FPAE across teams, fight share by zone and minute, and the best and worst teams by FPAE.",
			func(ctx context.Context, in BaselinesIn) (any, error) {
				return s.LeagueBaselines(ctx, query.FightFilter{League: in.League, Event: in.Event, Year: in.Year})
			}),
	}
}
