// Package store owns the DuckDB schema and bulk writers.
package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"os"
	"path/filepath"

	"github.com/duckdb/duckdb-go/v2"
)

const Schema = `
CREATE TABLE series (
  series_id VARCHAR PRIMARY KEY, league VARCHAR, event VARCHAR, stage VARCHAR,
  scheduled_start TIMESTAMP, teams VARCHAR
);
CREATE TABLE teams (team_id VARCHAR PRIMARY KEY, name VARCHAR, other_names VARCHAR);
CREATE TABLE games (
  game_id VARCHAR PRIMARY KEY, series_id VARCHAR, game_no INTEGER, patch VARCHAR,
  started_at TIMESTAMP, blue_team_id VARCHAR, red_team_id VARCHAR,
  winner_team_id VARCHAR, feed_winner_team_id VARCHAR, duration_s DOUBLE
);
CREATE TABLE roster (
  game_id VARCHAR, slot INTEGER, player_id VARCHAR, player_name VARCHAR,
  team_id VARCHAR, side VARCHAR, champion VARCHAR, inferred_role INTEGER
);
CREATE TABLE draft (
  game_id VARCHAR, seq INTEGER, team_id VARCHAR, action VARCHAR, champion VARCHAR
);
CREATE TABLE kills (
  game_id VARCHAR, fight_id VARCHAR, t_s DOUBLE, killer_id VARCHAR, victim_id VARCHAR,
  assist_ids VARCHAR, killer_x DOUBLE, killer_y DOUBLE, victim_x DOUBLE, victim_y DOUBLE
);
CREATE TABLE objectives (
  game_id VARCHAR, t_s DOUBLE, type VARCHAR, subtype VARCHAR, team_id VARCHAR,
  player_id VARCHAR, x DOUBLE, y DOUBLE
);
CREATE TABLE fights (
  fight_id VARCHAR PRIMARY KEY, game_id VARCHAR, seq INTEGER, kind VARCHAR,
  t_start DOUBLE, t_end DOUBLE, cx DOUBLE, cy DOUBLE, zone VARCHAR,
  kills_blue INTEGER, kills_red INTEGER, obj_blue VARCHAR, obj_red VARCHAR,
  score_blue DOUBLE, score_red DOUBLE, outcome VARCHAR, n_blue INTEGER, n_red INTEGER,
  tags_blue VARCHAR, tags_red VARCHAR, first_death VARCHAR
);
CREATE TABLE fight_features (
  fight_id VARCHAR PRIMARY KEY,
  nw_diff_k DOUBLE, level_diff DOUBLE, alive_diff DOUBLE, near_diff DOUBLE, ult_diff DOUBLE,
  hp_diff DOUBLE, minute DOUBLE, depth DOUBLE, zone_pit DOUBLE, zone_river DOUBLE,
  zone_jungle DOUBLE, zone_base DOUBLE, obj_near DOUBLE, drake_diff DOUBLE,
  soul_point_diff DOUBLE, baron_buff_diff DOUBLE, elder_buff_diff DOUBLE, tower_diff DOUBLE,
  nw_blue DOUBLE, nw_red DOUBLE, near_blue INTEGER, near_red INTEGER,
  ults_blue INTEGER, ults_red INTEGER, alive_blue INTEGER, alive_red INTEGER
);
CREATE TABLE fight_participants (
  fight_id VARCHAR, slot INTEGER, player_id VARCHAR, team_id VARCHAR, side VARCHAR,
  kills INTEGER, deaths INTEGER, assists INTEGER, arrival_t DOUBLE,
  near_at_start BOOLEAN, net_worth DOUBLE
);
CREATE TABLE rotation (
 game_id VARCHAR, team_id VARCHAR, mark INTEGER, x REAL, y REAL, nearby INTEGER, secured BOOLEAN
);
CREATE TABLE snapshots (
  game_id VARCHAR, t_s DOUBLE, slot INTEGER, x REAL, y REAL, net_worth REAL,
  hp_pct REAL, level INTEGER, alive BOOLEAN, ult_ready BOOLEAN
);
CREATE TABLE fight_scores (
  fight_id VARCHAR, model_version VARCHAR, p_win_blue DOUBLE, contribs VARCHAR
);
`

// Views give every fight once per team, from that team's point of view.
const Views = `
CREATE OR REPLACE VIEW latest_scores AS
  SELECT * FROM fight_scores
  WHERE model_version = (SELECT max(model_version) FROM fight_scores);

CREATE OR REPLACE VIEW team_fights AS
WITH base AS (
  SELECT f.*, g.series_id, g.game_no, g.blue_team_id, g.red_team_id, g.winner_team_id,
         s.league, s.event, s.stage, s.scheduled_start, sc.p_win_blue, sc.contribs, ff.nw_diff_k
  FROM fights f
  JOIN games g USING (game_id)
  JOIN series s USING (series_id)
  LEFT JOIN latest_scores sc USING (fight_id)
  LEFT JOIN fight_features ff USING (fight_id)
)
SELECT fight_id, game_id, series_id, game_no, league, event, stage, scheduled_start, kind,
       t_start, t_end, cx, cy, zone, outcome,
       blue_team_id AS team_id, red_team_id AS opp_id, 'blue' AS side,
       p_win_blue AS p_win,
       CASE outcome WHEN 'blue' THEN 1 WHEN 'red' THEN 0 END AS won,
       kills_blue AS kills_for, kills_red AS kills_against,
       tags_blue AS tags, tags_red AS opp_tags,
       (winner_team_id = blue_team_id) AS game_won, contribs, 1.0 AS sign, nw_diff_k AS gold_lead_k
FROM base
UNION ALL
SELECT fight_id, game_id, series_id, game_no, league, event, stage, scheduled_start, kind,
       t_start, t_end, cx, cy, zone, outcome,
       red_team_id, blue_team_id, 'red',
       1 - p_win_blue,
       CASE outcome WHEN 'red' THEN 1 WHEN 'blue' THEN 0 END,
       kills_red, kills_blue,
       tags_red, tags_blue,
       (winner_team_id = red_team_id), contribs, -1.0, -nw_diff_k
FROM base;
`

// Open opens (or creates) the DuckDB file.
func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	return sql.Open("duckdb", path)
}

// OpenReadOnly opens the DB without taking the write lock.
func OpenReadOnly(path string) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("database %s not found: run `make ingest` first", path)
	}
	return sql.Open("duckdb", path+"?access_mode=READ_ONLY")
}

// Writer bulk-loads rows through DuckDB appenders.
type Writer struct {
	conn driver.Conn
	db   *sql.DB
	app  map[string]*duckdb.Appender
}

var tables = []string{"series", "teams", "games", "roster", "draft", "kills", "objectives",
	"fights", "fight_features", "fight_participants", "snapshots", "rotation"}

// Create builds a fresh database at path (removing any old one) and returns
// a writer.
func Create(ctx context.Context, path string) (*Writer, error) {
	_ = os.Remove(path)
	_ = os.Remove(path + ".wal")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	c, err := duckdb.NewConnector(path, nil)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(c)
	ready := false
	defer func() {
		if !ready {
			db.Close()
		}
	}()
	if _, err := db.ExecContext(ctx, Schema); err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}
	conn, err := c.Connect(ctx)
	if err != nil {
		return nil, err
	}
	w := &Writer{conn: conn, db: db, app: map[string]*duckdb.Appender{}}
	for _, t := range tables {
		a, err := duckdb.NewAppenderFromConn(conn, "", t)
		if err != nil {
			return nil, fmt.Errorf("appender %s: %w", t, err)
		}
		w.app[t] = a
	}
	ready = true
	return w, nil
}

func (w *Writer) Append(table string, vals ...driver.Value) error {
	a, ok := w.app[table]
	if !ok {
		return fmt.Errorf("no appender for %s", table)
	}
	return a.AppendRow(vals...)
}

// Close flushes all appenders and creates the views.
func (w *Writer) Close(ctx context.Context) error {
	for _, t := range tables {
		if err := w.app[t].Close(); err != nil {
			return fmt.Errorf("flush %s: %w", t, err)
		}
	}
	if err := w.conn.Close(); err != nil {
		return err
	}
	defer w.db.Close()
	if _, err := w.db.ExecContext(ctx, Views); err != nil {
		return fmt.Errorf("views: %w", err)
	}
	return nil
}
