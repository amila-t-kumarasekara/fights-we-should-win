package query

import "context"

// Role indices are top, jungle, mid, bot, support, inferred during ingest.
// Report support counts so off-role picks and sparse histories stay visible.
type RoleCounts [5]int
type Usage struct {
	Field RoleCounts    `json:"field"`
	Team  [2]RoleCounts `json:"team"`
	Game  [2]RoleCounts `json:"game"`
	Bans  [2]int        `json:"bans"`
	Wins  int           `json:"wins"`
}
type DraftPool struct {
	Recent    map[string]map[string]int `json:"recent"`
	Champions map[string]*Usage         `json:"champions"`
	Samples   [2]int                    `json:"samples"`
	Games     int                       `json:"games"`
	BlueWins  int                       `json:"blueWins"`
}

func (s *Store) DraftPool(ctx context.Context, us, them string, game int) (*DraftPool, error) {
	if us == "" || them == "" || us == them || game < 1 || game > 5 {
		return nil, ErrFilter
	}
	out := &DraftPool{Champions: map[string]*Usage{}}
	rows, err := s.DB.QueryContext(ctx, `WITH pool AS (
 SELECT r.champion, r.inferred_role AS role, r.team_id AS team, g.game_no, g.winner_team_id=r.team_id AS won
 FROM roster r JOIN games g USING(game_id)
 WHERE r.champion<>'' AND r.inferred_role BETWEEN 0 AND 4)
 SELECT champion,role,count(*), countif(team=?),countif(team=?),countif(team=? AND game_no=?),countif(team=? AND game_no=?),countif(won)
 FROM pool GROUP BY champion,role`, us, them, us, game, them, game)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var role, n, a, b, x, y, w int
		if err := rows.Scan(&name, &role, &n, &a, &b, &x, &y, &w); err != nil {
			return nil, err
		}
		c := out.Champions[name]
		if c == nil {
			c = &Usage{}
			out.Champions[name] = c
		}
		c.Field[role], c.Team[0][role], c.Team[1][role], c.Game[0][role], c.Game[1][role] = n, a, b, x, y
		c.Wins += w
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	bans, err := s.DB.QueryContext(ctx, `SELECT champion,countif(team_id=?),countif(team_id=?) FROM draft WHERE action='ban' GROUP BY champion`, us, them)
	if err != nil {
		return nil, err
	}
	defer bans.Close()
	for bans.Next() {
		var name string
		var a, b int
		if err := bans.Scan(&name, &a, &b); err != nil {
			return nil, err
		}
		if c := out.Champions[name]; c != nil {
			c.Bans = [2]int{a, b}
		}
	}
	if err := bans.Err(); err != nil {
		return nil, err
	}
	out.Recent = map[string]map[string]int{"pick": {}, "ban": {}}
	recent, err := s.DB.QueryContext(ctx, `WITH last_games AS (
 SELECT game_id FROM games JOIN series USING(series_id)
 ORDER BY scheduled_start DESC,series_id DESC,game_no DESC,game_id DESC LIMIT 100)
 SELECT action,champion,count(*) FROM draft JOIN last_games USING(game_id)
 WHERE action IN ('pick','ban') AND champion<>'' GROUP BY action,champion`)
	if err != nil {
		return nil, err
	}
	defer recent.Close()
	for recent.Next() {
		var action, name string
		var n int
		if err := recent.Scan(&action, &name, &n); err != nil {
			return nil, err
		}
		out.Recent[action][name] = n
	}
	if err := recent.Err(); err != nil {
		return nil, err
	}
	err = s.DB.QueryRowContext(ctx, `SELECT count(*),countif(winner_team_id=blue_team_id),
 countif(game_no=? AND ? IN(blue_team_id,red_team_id)),countif(game_no=? AND ? IN(blue_team_id,red_team_id)) FROM games`, game, us, game, them).Scan(&out.Games, &out.BlueWins, &out.Samples[0], &out.Samples[1])
	return out, err
}
