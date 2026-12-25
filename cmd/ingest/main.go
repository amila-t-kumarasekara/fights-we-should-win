// Command ingest replays every League of Legends GRID feed in the data
// clone, detects fights and writes normalized tables to DuckDB.
//
//	STL_DATA_DIR=../stl-hackathon-2026-grid-starter go run ./cmd/ingest
package main

import (
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"fws/internal/fights"
	"fws/internal/grid"
	"fws/internal/mapgeo"
	"fws/internal/store"
)

type gameMeta struct {
	Practice                        bool
	SeriesID, GameID, Patch, Winner string
	GameNo                          int
	StartedAt                       time.Time
}

type seriesRow struct {
	ID, League, Event, Stage, Teams, File string
	Start                                 time.Time
}

type result struct {
	series seriesRow
	games  []*grid.Game
	fights map[string][]*fights.Fight
	err    error
}

func main() {
	dataDir := flag.String("data", envOr("STL_DATA_DIR", "../stl-hackathon-2026-grid-starter"), "path to the GRID data clone")
	dbPath := flag.String("db", envOr("FWS_DB", ".cache/fws.duckdb"), "DuckDB output path")
	workers := flag.Int("workers", runtime.NumCPU(), "parallel feed readers")
	limit := flag.Int("limit", 0, "only ingest the first N series (0 = all)")
	match := flag.String("match", "", "only ingest series whose teams contain this text")
	demo := flag.Bool("demo", false, "generate fictional training games without GRID")
	flag.Parse()
	if *demo {
		if *dbPath == ".cache/fws.duckdb" {
			log.Fatal("specify a separate -db path for demo mode")
		}
		must(writeDemo(*dbPath))
		return
	}

	t0 := time.Now()
	series, err := readSeries(filepath.Join(*dataDir, "lol", "series.csv"))
	must(err)
	games, err := readGames(filepath.Join(*dataDir, "meta", "games.csv"))
	must(err)
	if *match != "" {
		var keep []seriesRow
		for _, s := range series {
			if strings.Contains(strings.ToLower(s.Teams), strings.ToLower(*match)) {
				keep = append(keep, s)
			}
		}
		series = keep
	}
	if *limit > 0 && *limit < len(series) {
		series = series[:*limit]
	}
	log.Printf("ingest: %d series, %d valid games in meta, data=%s", len(series), len(games), *dataDir)

	ctx := context.Background()
	w, err := store.Create(ctx, *dbPath)
	must(err)
	must(writeTeams(w, filepath.Join(*dataDir, "meta", "teams.csv")))

	jobs := make(chan seriesRow)
	results := make(chan result, *workers)
	var wg sync.WaitGroup
	for i := 0; i < *workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for s := range jobs {
				results <- process(*dataDir, s, games)
			}
		}()
	}
	go func() {
		for _, s := range series {
			jobs <- s
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()

	var nGames, nFights, nTeamfights, mismatches, failed int
	for r := range results {
		if r.err != nil {
			failed++
			log.Printf("WARN %s: %v", r.series.ID, r.err)
			continue
		}
		s := r.series
		must(w.Append("series", s.ID, s.League, s.Event, s.Stage, s.Start, s.Teams))
		for _, g := range r.games {
			m := games[g.ID]
			if g.WinnerID != "" && g.WinnerID != m.Winner {
				mismatches++
				log.Printf("WARN winner mismatch game %s: feed=%s meta=%s", g.ID, g.WinnerID, m.Winner)
			}
			must(writeGame(w, g, m, r.fights[g.ID]))
			nGames++
			for _, f := range r.fights[g.ID] {
				nFights++
				if f.Kind == "teamfight" {
					nTeamfights++
				}
			}
		}
	}
	must(w.Close(ctx))
	log.Printf("ingest: done in %s: %d games, %d fights (%d teamfights), %d winner mismatches, %d failed series -> %s",
		time.Since(t0).Round(time.Millisecond), nGames, nFights, nTeamfights, mismatches, failed, *dbPath)
	if mismatches > 0 {
		log.Printf("WARN: feed winners do not match meta/games.csv for %d games", mismatches)
	}
}

func process(dataDir string, s seriesRow, meta map[string]gameMeta) (r result) {
	r.series = s
	defer func() {
		if p := recover(); p != nil {
			r.err = fmt.Errorf("panic: %v", p)
		}
	}()
	all, err := grid.ReadSeries(filepath.Join(dataDir, s.File))
	if err != nil {
		r.err = err
		return
	}
	r.fights = map[string][]*fights.Fight{}
	for _, g := range all {
		if _, ok := meta[g.ID]; !ok || g.RolledBack {
			continue // rolled back, invalid session, or not a real game
		}
		if g.NumPlayers[0] != 5 || g.NumPlayers[1] != 5 {
			continue
		}
		r.games = append(r.games, g)
		r.fights[g.ID] = fights.Detect(g, fights.Default)
	}
	return
}

func writeGame(w *store.Writer, g *grid.Game, m gameMeta, fs []*fights.Fight) error {
	dur := g.DurationS
	if dur == 0 && len(g.Snapshots) > 0 {
		dur = g.Snapshots[len(g.Snapshots)-1].T
	}
	started := m.StartedAt
	if started.IsZero() {
		started = g.StartedAt
	}
	if err := w.Append("games", g.ID, g.SeriesID, int32(m.GameNo), m.Patch, started,
		g.BlueTeamID, g.RedTeamID, m.Winner, g.WinnerID, dur); err != nil {
		return err
	}
	roles := inferRoles(g, m.Practice)
	for s, p := range g.Players {
		if err := w.Append("roster", g.ID, int32(s), p.ID, p.Name, p.TeamID, p.Side, p.Character, int32(roles[s])); err != nil {
			return err
		}
	}
	for _, d := range g.Draft {
		if err := w.Append("draft", g.ID, int32(d.SequenceNumber), d.Drafter.ID, d.Type, d.Draftable.Name); err != nil {
			return err
		}
	}
	for _, o := range g.Objectives {
		if err := w.Append("objectives", g.ID, o.T, o.Type, o.Subtype, o.TeamID, o.PlayerID, o.Pos.X, o.Pos.Y); err != nil {
			return err
		}
	}
	killFight := make([]string, len(g.Kills))
	type window struct{ a, b float64 }
	var windows []window
	for _, f := range fs {
		for _, ki := range f.KillIdx {
			killFight[ki] = f.ID
		}
		if f.Kind != "pick" {
			windows = append(windows, window{f.TStart - fights.Default.SnapshotPadPreS, f.TEnd + fights.Default.SnapshotPadPost})
		}
		x := f.Features
		if err := w.Append("fights", f.ID, g.ID, int32(f.Seq), f.Kind, f.TStart, f.TEnd, f.CX, f.CY, f.Zone,
			int32(f.KillsBlue), int32(f.KillsRed), strings.Join(f.ObjBlue, ","), strings.Join(f.ObjRed, ","),
			f.ScoreBlue, f.ScoreRed, f.Outcome, int32(f.NBlue), int32(f.NRed),
			strings.Join(f.TagsBlue, ","), strings.Join(f.TagsRed, ","), f.FirstDeath); err != nil {
			return err
		}
		if err := w.Append("fight_features", f.ID,
			x.NWDiffK, x.LevelDiff, x.AliveDiff, x.NearDiff, x.UltDiff, x.HPDiff, x.Minute, x.Depth,
			x.ZonePit, x.ZoneRiver, x.ZoneJungle, x.ZoneBase, x.ObjNear, x.DrakeDiff, x.SoulPointDiff,
			x.BaronBuffDiff, x.ElderBuffDiff, x.TowerDiff, x.NWBlue, x.NWRed,
			int32(x.NearBlue), int32(x.NearRed), int32(x.UltsBlue), int32(x.UltsRed),
			int32(x.AliveBlue), int32(x.AliveRed)); err != nil {
			return err
		}
		for _, p := range f.Parts {
			if err := w.Append("fight_participants", f.ID, int32(p.Slot), p.PlayerID, p.TeamID, p.Side,
				int32(p.Kills), int32(p.Deaths), int32(p.Assists), p.ArrivalT, p.NearAtStart, p.NetWorth); err != nil {
				return err
			}
		}
	}
	for i, k := range g.Kills {
		if err := w.Append("kills", g.ID, killFight[i], k.T, k.KillerID, k.VictimID, strings.Join(k.AssistIDs, ","),
			k.KillerPos.X, k.KillerPos.Y, k.VictimPos.X, k.VictimPos.Y); err != nil {
			return err
		}
	}
	if err := writeRotation(w, g, roles); err != nil {
		return err
	}
	// Snapshots only inside fight windows keep the cache small.
	for _, sn := range g.Snapshots {
		in := false
		for _, wd := range windows {
			if sn.T >= wd.a && sn.T <= wd.b {
				in = true
				break
			}
		}
		if !in {
			continue
		}
		for s, p := range sn.P {
			if !p.Known {
				continue
			}
			if err := w.Append("snapshots", g.ID, sn.T, int32(s), p.X, p.Y, p.NetWorth, p.HPPct,
				int32(p.Level), p.Alive, p.UltReady); err != nil {
				return err
			}
		}
	}
	return nil
}

func readCSV(path string) ([]map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	head, err := r.Read()
	if err != nil {
		return nil, err
	}
	var out []map[string]string
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		m := make(map[string]string, len(head))
		for i, h := range head {
			if i < len(rec) {
				m[h] = rec[i]
			}
		}
		out = append(out, m)
	}
	return out, nil
}

func readSeries(path string) ([]seriesRow, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	out := make([]seriesRow, 0, len(rows))
	for _, r := range rows {
		ts, _ := time.Parse(time.RFC3339, r["scheduled_start"])
		league := r["event"]
		if i := strings.Index(league, " - "); i > 0 {
			league = league[:i]
		}
		out = append(out, seriesRow{ID: r["series_id"], League: league, Event: r["event"], Stage: r["stage"],
			Teams: r["teams"], File: r["file"], Start: ts})
	}
	return out, nil
}

// readGames returns valid LoL games from meta/games.csv keyed by game ID.
func readGames(path string) (map[string]gameMeta, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	out := map[string]gameMeta{}
	for _, r := range rows {
		if r["title"] != "lol" || !strings.EqualFold(r["session_valid"], "true") || !strings.EqualFold(r["finished"], "true") {
			continue
		}
		n, _ := strconv.Atoi(r["game_number"])
		ts, _ := time.Parse(time.RFC3339Nano, r["started_at"])
		out[r["game_id"]] = gameMeta{SeriesID: r["series_id"], GameID: r["game_id"], Patch: r["patch"],
			Winner: r["winner_team_id"], GameNo: n, StartedAt: ts}
	}
	return out, nil
}

func writeTeams(w *store.Writer, path string) error {
	rows, err := readCSV(path)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r["title"] != "lol" {
			continue
		}
		if err := w.Append("teams", r["team_id"], r["name"], r["other_names"]); err != nil {
			return err
		}
	}
	return nil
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

// Retain three early jungle samples and one setup before the first dragon.
// Missing, future and stale positions are excluded from the denominators.
func writeRotation(w *store.Writer, g *grid.Game, roles [10]int) error {
	var first *grid.ObjectiveEvent
	for i, o := range g.Objectives {
		if o.Type == "drake" && (first == nil || o.T < first.T) {
			first = &g.Objectives[i]
		}
	}
	for side, id := range []string{g.BlueTeamID, g.RedTeamID} {
		jungler := -1
		for i := 5 * side; i < 5*side+5; i++ {
			if roles[i] == 1 {
				jungler = i
			}
		}
		for _, mark := range []int{120, 180, 240, 0} {
			at := float64(mark)
			if mark == 0 {
				if first == nil {
					continue
				}
				at = first.T - 30
			}
			sn := g.SnapshotAt(at)
			if sn == nil || sn.T > at || at-sn.T > 8 {
				continue
			}
			var j grid.PlayerSnap
			if jungler >= 0 {
				j = sn.P[jungler]
			}
			if mark > 0 && (!j.Known || !j.Alive) {
				continue
			}
			count := 0
			known := true
			if mark == 0 {
				for _, p := range sn.P[5*side : 5*side+5] {
					if !p.Known {
						known = false
					}
					if p.Alive && mapgeo.Dist(float64(p.X), float64(p.Y), mapgeo.DragonPit[0], mapgeo.DragonPit[1]) <= 3000 {
						count++
					}
				}
			}
			if known {
				if err := w.Append("rotation", g.ID, id, int32(mark), j.X, j.Y, int32(count), mark == 0 && first.TeamID == id); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
