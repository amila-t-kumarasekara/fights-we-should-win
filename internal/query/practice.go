package query

import (
	"context"
	"slices"
	"time"
)

// PracticeGame is only exported by the fictional dataset generator.
type PracticeGame struct {
	ID, Series, Patch, Side                 string
	Date                                    time.Time
	First                                   bool
	Picks, Bans, Against, Players, AllPicks []string
	Fights                                  []Example
	Rotation                                Rotation
}

func (s *Store) PracticeRows(ctx context.Context, team, opponent string) ([]PracticeGame, error) {
	if s.Model == nil || s.Model.Kind != "illustrative" {
		return nil, ErrFilter
	}
	rows, err := s.draftGames(ctx, ScoutFilter{Team: team, Opponent: opponent, Last: 100}, time.Time{}, "")
	if err != nil {
		return nil, err
	}
	var out []PracticeGame
	for _, g := range rows {
		out = append(out, PracticeGame{g.id, g.series, g.patch, g.side, g.date, g.first, g.picks, g.bans, g.against, g.players, g.allPicks, g.fights, g.rotation})
	}
	return out, nil
}

// The two fictional teams always face each other. Apply the same cutoff,
// ranking, locks and advice as the native service in a static browser build.
func PracticeScout(rows []PracticeGame, f ScoutFilter) (*Scout, error) {
	r := &Scout{Meetings: []Meeting{}, Advice: []Advice{}}
	var cutoff time.Time
	for _, g := range rows {
		if g.Rotation.Game != 1 {
			continue
		}
		m := Meeting{g.ID, g.Date.Format("2006-01-02")}
		r.Meetings = append(r.Meetings, m)
		if g.ID == f.Challenge {
			cutoff = g.Date
			r.Target = &m
			f.Game = 1
			if f.Reveal {
				r.Actual = &Reveal{Picks: g.Picks, Bans: g.Bans, Against: g.Against, First: g.First, Examples: g.Fights}
				r.Actual.Record.add(g.Fights)
			}
		}
	}
	if f.Challenge != "" && r.Target == nil {
		return nil, ErrNotFound
	}
	if f.MeetingsOnly {
		return r, nil
	}
	if f.Last < 1 || f.Last > 100 {
		f.Last = 10
	}
	var games []*draftGame
	seen := map[string]bool{}
	for _, g := range rows {
		if !cutoff.IsZero() && !g.Date.Before(cutoff) {
			continue
		}
		seen[g.Series] = true
		if len(seen) > f.Last {
			break
		}
		if f.Game != 0 && g.Rotation.Game != f.Game {
			continue
		}
		locked := false
		for _, other := range rows {
			if other.Series == g.Series && other.Rotation.Game < g.Rotation.Game && slices.Contains(other.AllPicks, f.Champion) {
				locked = true
			}
		}
		games = append(games, &draftGame{id: g.ID, series: g.Series, patch: g.Patch, side: g.Side, date: g.Date, first: g.First,
			picks: g.Picks, bans: g.Bans, against: g.Against, players: g.Players, fights: g.Fights, rotation: g.Rotation, locked: locked})
	}
	r.summarize(games, f)
	r.suggest(games, f)
	return r, nil
}
