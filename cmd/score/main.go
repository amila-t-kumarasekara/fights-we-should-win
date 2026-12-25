// Command score applies model.json to every fight in the DuckDB cache and
// writes fight_scores (replacing earlier scores for the same model version).
package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"log"
	"os"
	"time"

	"fws/internal/model"
	"fws/internal/store"
)

func main() {
	dbPath := flag.String("db", envOr("FWS_DB", ".cache/fws.duckdb"), "DuckDB path")
	modelPath := flag.String("model", envOr("FWS_MODEL", "model/model.json"), "model.json path")
	flag.Parse()
	t0 := time.Now()

	m, err := model.Load(*modelPath)
	must(err)
	db, err := store.Open(*dbPath)
	must(err)
	defer db.Close()

	base := []string{"nw_diff_k", "level_diff", "alive_diff", "near_diff", "ult_diff", "hp_diff",
		"minute", "depth", "zone_pit", "zone_river", "zone_jungle", "zone_base", "obj_near",
		"drake_diff", "soul_point_diff", "baron_buff_diff", "elder_buff_diff", "tower_diff"}
	q := "SELECT fight_id"
	for _, f := range base {
		q += ", " + f
	}
	q += " FROM fight_features"
	rows, err := db.Query(q)
	must(err)
	type scored struct {
		id, contribs string
		p            float64
	}
	var out []scored
	for rows.Next() {
		var id string
		vals := make([]float64, len(base))
		ptrs := []any{&id}
		for i := range vals {
			ptrs = append(ptrs, &vals[i])
		}
		must(rows.Scan(ptrs...))
		raw := make(map[string]float64, len(base))
		for i, f := range base {
			raw[f] = vals[i]
		}
		p, contribs, err := m.Score(raw)
		must(err)
		if len(contribs) > 8 {
			contribs = contribs[:8]
		}
		b, _ := json.Marshal(contribs)
		out = append(out, scored{id, string(b), p})
	}
	must(rows.Err())
	rows.Close()

	tx, err := db.Begin()
	must(err)
	_, err = tx.Exec("DELETE FROM fight_scores WHERE model_version = ?", m.Version)
	must(err)
	stmt, err := tx.Prepare("INSERT INTO fight_scores VALUES (?, ?, ?, ?)")
	must(err)
	for _, s := range out {
		_, err := stmt.Exec(s.id, m.Version, s.p, s.contribs)
		must(err)
	}
	must(stmt.Close())
	must(tx.Commit())
	// Only the latest model version is kept.
	_, err = db.Exec("DELETE FROM fight_scores WHERE model_version <> ?", m.Version)
	must(err)
	summary(db)
	log.Printf("score: %d fights scored with %s in %s", len(out), m.Version, time.Since(t0).Round(time.Millisecond))
}

func summary(db *sql.DB) {
	var n, sw int
	_ = db.QueryRow(`SELECT count(*), count(*) FILTER (WHERE p_win >= 0.65 AND won = 0)
		FROM team_fights WHERE kind = 'teamfight'`).Scan(&n, &sw)
	log.Printf("score: %d team-teamfight rows, %d should-win fights lost league-wide", n, sw)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
