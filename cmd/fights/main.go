// Command fights detects fights in the ingested games, writes pre-fight
// features and loss tags, and scores every fight with model.json.
//
//	fights               detect + features + score
//	fights -score-only   re-score existing fights after retraining
package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/amilak/fights-we-should-win/internal/fights"
	"github.com/amilak/fights-we-should-win/internal/model"
	"github.com/amilak/fights-we-should-win/internal/store"
)

func main() {
	dbPath := flag.String("db", store.Path(), "DuckDB path (FWS_DB)")
	modelPath := flag.String("model", "training/model.json", "trained model; falls back to a gold-only model if missing")
	scoreOnly := flag.Bool("score-only", false, "only re-score existing fights")
	flag.Parse()

	db, err := store.Open(*dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if !*scoreOnly {
		if err := detect(ctx, db); err != nil {
			log.Fatal(err)
		}
	}
	if err := score(ctx, db, *modelPath); err != nil {
		log.Fatal(err)
	}
}

type gameRow struct {
	g      *fights.Game
	league string
}

func detect(ctx context.Context, db *store.DB) error {
	start := time.Now()
	if _, err := db.ExecContext(ctx, store.FightSchema); err != nil {
		return fmt.Errorf("fight schema: %w", err)
	}

	games := map[string]*gameRow{}
	rows, err := db.QueryContext(ctx, `SELECT g.game_id, g.series_id, g.game_no, g.blue_team_id, g.red_team_id, s.league
		FROM games g JOIN series s USING (series_id)`)
	if err != nil {
		return err
	}
	for rows.Next() {
		g := &fights.Game{Snaps: map[string][]fights.Snap{}, PlayerTeam: map[string]string{}}
		var league string
		if err := rows.Scan(&g.ID, &g.SeriesID, &g.GameNo, &g.Blue, &g.Red, &league); err != nil {
			return err
		}
		games[g.ID] = &gameRow{g, league}
	}
	rows.Close()

	if err := each(ctx, db, `SELECT game_id, player_id, team_id FROM roster`, func(r *sql.Rows) error {
		var gid, pid, tid string
		if err := r.Scan(&gid, &pid, &tid); err != nil {
			return err
		}
		if g := games[gid]; g != nil {
			g.g.PlayerTeam[pid] = tid
		}
		return nil
	}); err != nil {
		return err
	}
	if err := each(ctx, db, `SELECT game_id, t_s, killer_id, victim_id, killer_team, victim_team, assist_ids,
		killer_x, killer_y, victim_x, victim_y FROM kills ORDER BY game_id, t_s`, func(r *sql.Rows) error {
		var gid, assists string
		var k fights.Kill
		if err := r.Scan(&gid, &k.T, &k.Killer, &k.Victim, &k.KillerTeam, &k.VictimTeam, &assists,
			&k.KX, &k.KY, &k.VX, &k.VY); err != nil {
			return err
		}
		if assists != "" {
			k.Assists = strings.Split(assists, ",")
		}
		if g := games[gid]; g != nil {
			g.g.Kills = append(g.g.Kills, k)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := each(ctx, db, `SELECT game_id, t_s, type, subtype, team_id, x, y FROM objectives ORDER BY game_id, t_s`, func(r *sql.Rows) error {
		var gid string
		var o fights.Objective
		if err := r.Scan(&gid, &o.T, &o.Type, &o.Subtype, &o.TeamID, &o.X, &o.Y); err != nil {
			return err
		}
		if g := games[gid]; g != nil {
			g.g.Objectives = append(g.g.Objectives, o)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := each(ctx, db, `SELECT game_id, t_s, npc_id, alive, x, y FROM npc_events ORDER BY game_id, t_s`, func(r *sql.Rows) error {
		var gid string
		var e fights.NPCEvent
		if err := r.Scan(&gid, &e.T, &e.NPC, &e.Alive, &e.X, &e.Y); err != nil {
			return err
		}
		if g := games[gid]; g != nil {
			g.g.NPC = append(g.g.NPC, e)
		}
		return nil
	}); err != nil {
		return err
	}

	ap, err := db.NewAppenders(ctx, "fights", "fight_kills", "fight_participants", "fight_features")
	if err != nil {
		return err
	}
	var nFights, nTeam int
	done := map[string]bool{}
	process := func(gr *gameRow) error {
		done[gr.g.ID] = true
		for _, f := range fights.Detect(gr.g, fights.DefaultParams) {
			nFights++
			if f.Kind == "teamfight" {
				nTeam++
			}
			if err := writeFight(ap, gr, &f); err != nil {
				return err
			}
		}
		gr.g.Snaps = nil // free memory
		return nil
	}

	// Stream snapshots one game at a time.
	var cur *gameRow
	err = each(ctx, db, `SELECT game_id, player_id, t_s, x, y, has_pos, net_worth, hp_pct, alive, level, last_ult_t
		FROM snapshots ORDER BY game_id, player_id, t_s`, func(r *sql.Rows) error {
		var gid, pid string
		var s fights.Snap
		if err := r.Scan(&gid, &pid, &s.T, &s.X, &s.Y, &s.HasPos, &s.NW, &s.HP, &s.Alive, &s.Level, &s.LastUlt); err != nil {
			return err
		}
		if cur == nil || cur.g.ID != gid {
			if cur != nil {
				if err := process(cur); err != nil {
					return err
				}
			}
			cur = games[gid]
			if cur == nil {
				return nil
			}
		}
		cur.g.Snaps[pid] = append(cur.g.Snaps[pid], s)
		return nil
	})
	if err != nil {
		return err
	}
	if cur != nil && !done[cur.g.ID] {
		if err := process(cur); err != nil {
			return err
		}
	}
	for id, gr := range games {
		if !done[id] {
			if err := process(gr); err != nil {
				return err
			}
		}
	}
	if err := ap.Close(); err != nil {
		return err
	}
	log.Printf("detected %d fights (%d teamfights) in %d games in %s", nFights, nTeam, len(games), time.Since(start).Round(time.Millisecond))
	return nil
}

func each(ctx context.Context, db *store.DB, q string, fn func(*sql.Rows) error) error {
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return fmt.Errorf("%s: %w", q, err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func writeFight(ap *store.Appenders, gr *gameRow, f *fights.Fight) error {
	g := gr.g
	winner := ""
	switch f.Outcome {
	case "blue":
		winner = g.Blue
	case "red":
		winner = g.Red
	}
	var pb, pr int32
	for _, p := range f.Participants {
		if p.Side == "blue" {
			pb++
		} else if p.Side == "red" {
			pr++
		}
	}
	if err := ap.Row("fights", f.ID, g.ID, g.SeriesID, int32(f.No), f.TStart, f.TEnd, f.CX, f.CY, f.Zone, f.Kind,
		g.Blue, g.Red, int32(f.BlueKills), int32(f.RedKills), strings.Join(f.BlueObj, ","), strings.Join(f.RedObj, ","),
		f.BlueScore, f.RedScore, f.Outcome, winner, pb, pr,
		strings.Join(f.TagsBlue, ","), strings.Join(f.TagsRed, ","), f.Features.ObjectiveUp); err != nil {
		return err
	}
	for i, k := range f.Kills {
		if err := ap.Row("fight_kills", f.ID, int32(i+1), k.T, k.Killer, k.Victim, k.KillerTeam, k.VictimTeam,
			strings.Join(k.Assists, ","), k.KX, k.KY, k.VX, k.VY); err != nil {
			return err
		}
	}
	for _, p := range f.Participants {
		if err := ap.Row("fight_participants", f.ID, p.PlayerID, p.TeamID, p.Side, p.JoinedT, p.PreX, p.PreY,
			p.NW, int32(p.Level), p.Ult, p.HP, p.Died, p.DiedT, int32(p.Kills), p.Near); err != nil {
			return err
		}
	}
	v := fights.Vector(f)
	var label any
	switch f.Outcome {
	case "blue":
		label = int32(1)
	case "red":
		label = int32(0)
	}
	vals := []any{f.ID, f.Kind, g.SeriesID, gr.league}
	for _, c := range store.ModelFeatureColumns {
		vals = append(vals, v[c])
	}
	vals = append(vals, f.Zone, label)
	dv := make([]driver.Value, len(vals))
	for i, v := range vals {
		dv[i] = v
	}
	return ap.Row("fight_features", dv...)
}

func score(ctx context.Context, db *store.DB, path string) error {
	m, err := model.Load(path)
	if err != nil {
		log.Printf("model %s not loaded (%v); using gold-only fallback", path, err)
		m = model.Fallback()
	}
	if _, err := db.ExecContext(ctx, store.ScoreSchema); err != nil {
		return err
	}
	cols := strings.Join(store.ModelFeatureColumns, ", ")
	rows, err := db.QueryContext(ctx, "SELECT fight_id, "+cols+" FROM fight_features")
	if err != nil {
		return err
	}
	type scored struct {
		id, contrib string
		p           float64
	}
	var out []scored
	n := len(store.ModelFeatureColumns)
	for rows.Next() {
		var id string
		vals := make([]float64, n)
		dest := []any{&id}
		for i := range vals {
			dest = append(dest, &vals[i])
		}
		if err := rows.Scan(dest...); err != nil {
			rows.Close()
			return err
		}
		x := make(map[string]float64, n)
		for i, c := range store.ModelFeatureColumns {
			x[c] = vals[i]
		}
		p, cs := m.Score(x)
		b, _ := json.Marshal(cs)
		out = append(out, scored{id, string(b), p})
	}
	rows.Close()
	ap, err := db.NewAppenders(ctx, "fight_scores")
	if err != nil {
		return err
	}
	for _, s := range out {
		if err := ap.Row("fight_scores", s.id, m.Version, s.p, s.contrib); err != nil {
			return err
		}
	}
	if err := ap.Close(); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, store.Views); err != nil {
		return fmt.Errorf("views: %w", err)
	}
	log.Printf("scored %d fights with model %s", len(out), m.Version)
	return nil
}
