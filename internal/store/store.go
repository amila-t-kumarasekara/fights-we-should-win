// Package store owns the DuckDB analytics cache: schema, bulk appenders and
// read-only connections for the API and MCP server.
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

// DefaultPath is the cache location relative to the repo root.
const DefaultPath = ".cache/fws.duckdb"

// Schema for the raw normalized tables written by cmd/ingest.
const RawSchema = `
CREATE TABLE series (
  series_id VARCHAR PRIMARY KEY, league VARCHAR, event VARCHAR, stage VARCHAR,
  scheduled_start TIMESTAMP, team1_id VARCHAR, team2_id VARCHAR, valid BOOLEAN);
CREATE TABLE teams (team_id VARCHAR PRIMARY KEY, name VARCHAR, other_names VARCHAR);
CREATE TABLE players (player_id VARCHAR PRIMARY KEY, name VARCHAR, latest_team_id VARCHAR);
CREATE TABLE games (
  game_id VARCHAR PRIMARY KEY, series_id VARCHAR, game_no INTEGER, patch VARCHAR,
  started_at TIMESTAMP, blue_team_id VARCHAR, red_team_id VARCHAR, winner_team_id VARCHAR,
  replay_winner_id VARCHAR, duration_s DOUBLE, valid BOOLEAN);
CREATE TABLE roster (
  game_id VARCHAR, player_id VARCHAR, player_name VARCHAR, team_id VARCHAR, side VARCHAR,
  role VARCHAR, champion_id VARCHAR, champion VARCHAR);
CREATE TABLE draft (
  game_id VARCHAR, seq INTEGER, team_id VARCHAR, action VARCHAR, champion_id VARCHAR, champion VARCHAR);
CREATE TABLE snapshots (
  game_id VARCHAR, t_s DOUBLE, player_id VARCHAR, team_id VARCHAR, x DOUBLE, y DOUBLE,
  has_pos BOOLEAN, net_worth DOUBLE, hp_pct DOUBLE, alive BOOLEAN, level INTEGER,
  last_ult_t DOUBLE, ult_ready BOOLEAN);
CREATE TABLE kills (
  game_id VARCHAR, t_s DOUBLE, killer_id VARCHAR, victim_id VARCHAR, killer_team VARCHAR,
  victim_team VARCHAR, assist_ids VARCHAR, killer_x DOUBLE, killer_y DOUBLE, victim_x DOUBLE, victim_y DOUBLE);
CREATE TABLE objectives (
  game_id VARCHAR, t_s DOUBLE, type VARCHAR, subtype VARCHAR, team_id VARCHAR, player_id VARCHAR,
  x DOUBLE, y DOUBLE);
CREATE TABLE npc_events (game_id VARCHAR, t_s DOUBLE, npc_id VARCHAR, alive BOOLEAN, x DOUBLE, y DOUBLE);
`

// FightSchema holds the tables written by cmd/fights.
const FightSchema = `
DROP TABLE IF EXISTS fight_scores;
DROP TABLE IF EXISTS fight_features;
DROP TABLE IF EXISTS fight_participants;
DROP TABLE IF EXISTS fight_kills;
DROP TABLE IF EXISTS fights;
CREATE TABLE fights (
  fight_id VARCHAR PRIMARY KEY, game_id VARCHAR, series_id VARCHAR, fight_no INTEGER,
  t_start DOUBLE, t_end DOUBLE, cx DOUBLE, cy DOUBLE, zone VARCHAR, kind VARCHAR,
  blue_team_id VARCHAR, red_team_id VARCHAR, blue_kills INTEGER, red_kills INTEGER,
  blue_objectives VARCHAR, red_objectives VARCHAR, blue_score DOUBLE, red_score DOUBLE,
  outcome VARCHAR, winner_team_id VARCHAR, blue_participants INTEGER, red_participants INTEGER,
  tags_blue VARCHAR, tags_red VARCHAR, objective_up VARCHAR);
CREATE TABLE fight_kills (
  fight_id VARCHAR, seq INTEGER, t_s DOUBLE, killer_id VARCHAR, victim_id VARCHAR,
  killer_team VARCHAR, victim_team VARCHAR, assist_ids VARCHAR,
  killer_x DOUBLE, killer_y DOUBLE, victim_x DOUBLE, victim_y DOUBLE);
CREATE TABLE fight_participants (
  fight_id VARCHAR, player_id VARCHAR, team_id VARCHAR, side VARCHAR, joined_t DOUBLE,
  pre_x DOUBLE, pre_y DOUBLE, net_worth DOUBLE, level INTEGER, ult_ready BOOLEAN, hp_pct DOUBLE,
  died BOOLEAN, died_t DOUBLE, kills INTEGER, near BOOLEAN);
CREATE TABLE fight_features (
  fight_id VARCHAR PRIMARY KEY, kind VARCHAR, series_id VARCHAR, league VARCHAR,
  game_minute DOUBLE, nw_diff_k DOUBLE, nw_ratio DOUBLE, level_diff DOUBLE,
  alive_blue DOUBLE, alive_red DOUBLE, alive_diff DOUBLE,
  near_blue DOUBLE, near_red DOUBLE, near_diff DOUBLE,
  ult_blue DOUBLE, ult_red DOUBLE, ult_diff DOUBLE,
  hp_blue DOUBLE, hp_red DOUBLE, hp_diff DOUBLE,
  drakes_blue DOUBLE, drakes_red DOUBLE, drake_diff DOUBLE,
  soul_point_blue DOUBLE, soul_point_red DOUBLE, towers_diff DOUBLE,
  obj_up DOUBLE, obj_drake_up DOUBLE, obj_baron_up DOUBLE,
  zone_blue_half DOUBLE, zone_pit DOUBLE, zone VARCHAR,
  label_blue_win INTEGER);
CREATE TABLE fight_scores (
  fight_id VARCHAR PRIMARY KEY, model_version VARCHAR, p_win_blue DOUBLE, contributions VARCHAR);
`

// ScoreSchema recreates only the scores table (used by cmd/fights -score-only).
const ScoreSchema = `
DROP TABLE IF EXISTS fight_scores;
CREATE TABLE fight_scores (
  fight_id VARCHAR PRIMARY KEY, model_version VARCHAR, p_win_blue DOUBLE, contributions VARCHAR);
`

// Views gives every fight from each team's point of view. Created after scoring.
const Views = `
CREATE OR REPLACE VIEW team_fights AS
WITH base AS (
  SELECT f.*, sc.p_win_blue, sc.model_version, ff.nw_diff_k, s.league, s.event AS split, s.stage,
         s.scheduled_start AS date, g.game_no, g.winner_team_id AS game_winner
  FROM fights f
  JOIN fight_scores sc USING (fight_id)
  JOIN fight_features ff USING (fight_id)
  JOIN games g USING (game_id)
  JOIN series s ON s.series_id = f.series_id
)
SELECT fight_id, game_id, series_id, league, split, stage, date, game_no, kind, zone, objective_up,
       t_start, t_end, t_start / 60.0 AS minute, cx, cy,
       'blue' AS side, blue_team_id AS team_id, red_team_id AS opp_id,
       blue_kills AS kills_for, red_kills AS kills_against,
       blue_objectives AS objectives_for, red_objectives AS objectives_against,
       blue_participants AS players_for, red_participants AS players_against,
       nw_diff_k AS gold_lead_k, p_win_blue AS p_win,
       CASE outcome WHEN 'blue' THEN 'won' WHEN 'red' THEN 'lost' ELSE 'even' END AS result,
       tags_blue AS tags, model_version, game_winner = blue_team_id AS won_game
FROM base
UNION ALL
SELECT fight_id, game_id, series_id, league, split, stage, date, game_no, kind, zone, objective_up,
       t_start, t_end, t_start / 60.0, cx, cy,
       'red', red_team_id, blue_team_id,
       red_kills, blue_kills, red_objectives, blue_objectives, red_participants, blue_participants,
       -nw_diff_k, 1 - p_win_blue,
       CASE outcome WHEN 'red' THEN 'won' WHEN 'blue' THEN 'lost' ELSE 'even' END,
       tags_red, model_version, game_winner = red_team_id
FROM base;
`

// ModelFeatureColumns are the numeric fight_features columns a model may use.
var ModelFeatureColumns = []string{
	"game_minute", "nw_diff_k", "nw_ratio", "level_diff",
	"alive_blue", "alive_red", "alive_diff", "near_blue", "near_red", "near_diff",
	"ult_blue", "ult_red", "ult_diff", "hp_blue", "hp_red", "hp_diff",
	"drakes_blue", "drakes_red", "drake_diff", "soul_point_blue", "soul_point_red", "towers_diff",
	"obj_up", "obj_drake_up", "obj_baron_up", "zone_blue_half", "zone_pit",
}

// DB wraps a DuckDB connector with a sql.DB.
type DB struct {
	*sql.DB
	Connector *duckdb.Connector
	Path      string
}

// Path returns the DuckDB path from FWS_DB or the default.
func Path() string {
	if p := os.Getenv("FWS_DB"); p != "" {
		return p
	}
	return DefaultPath
}

// Open opens (creating if needed) the database for writing.
func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	c, err := duckdb.NewConnector(path, nil)
	if err != nil {
		return nil, err
	}
	return &DB{DB: sql.OpenDB(c), Connector: c, Path: path}, nil
}

// OpenReadOnly opens the database read-only so several processes can share it.
func OpenReadOnly(path string) (*DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("database %s not found: run `make pipeline` first: %w", path, err)
	}
	c, err := duckdb.NewConnector(path+"?access_mode=READ_ONLY", nil)
	if err != nil {
		return nil, err
	}
	return &DB{DB: sql.OpenDB(c), Connector: c, Path: path}, nil
}

// Appenders holds one bulk appender per table on a dedicated connection.
type Appenders struct {
	conn driver.Conn
	m    map[string]*duckdb.Appender
}

// NewAppenders opens appenders for the given tables.
func (db *DB) NewAppenders(ctx context.Context, tables ...string) (*Appenders, error) {
	conn, err := db.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	a := &Appenders{conn: conn, m: map[string]*duckdb.Appender{}}
	for _, t := range tables {
		ap, err := duckdb.NewAppenderFromConn(conn, "", t)
		if err != nil {
			return nil, fmt.Errorf("appender %s: %w", t, err)
		}
		a.m[t] = ap
	}
	return a, nil
}

// Row appends one row to table.
func (a *Appenders) Row(table string, vals ...driver.Value) error {
	ap, ok := a.m[table]
	if !ok {
		return fmt.Errorf("no appender for %s", table)
	}
	return ap.AppendRow(vals...)
}

// Close flushes and closes every appender and the connection.
func (a *Appenders) Close() error {
	var first error
	for t, ap := range a.m {
		if err := ap.Close(); err != nil && first == nil {
			first = fmt.Errorf("close %s: %w", t, err)
		}
	}
	if err := a.conn.Close(); err != nil && first == nil {
		first = err
	}
	return first
}
