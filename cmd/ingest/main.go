// Command ingest replays every League of Legends GRID feed once and writes
// normalized tables into the local DuckDB cache.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/amilak/fights-we-should-win/internal/grid"
	"github.com/amilak/fights-we-should-win/internal/store"
)

func main() {
	dataDir := flag.String("data", grid.DataDir(), "GRID data clone (STL_DATA_DIR)")
	dbPath := flag.String("db", store.Path(), "DuckDB output path (FWS_DB)")
	workers := flag.Int("workers", runtime.NumCPU(), "parallel feed readers")
	limit := flag.Int("limit", 0, "only ingest the first N series (0 = all)")
	flag.Parse()
	if err := run(*dataDir, *dbPath, *workers, *limit); err != nil {
		log.Fatal(err)
	}
}

type gameMeta struct {
	seriesID, gameNo, patch, startedAt, blue, red, winner string
	valid                                                 bool
}

func run(dataDir, dbPath string, workers, limit int) error {
	start := time.Now()
	ctx := context.Background()

	series, err := grid.ReadCSV(grid.LoLPath(dataDir, "lol", "series.csv"), "")
	if err != nil {
		return fmt.Errorf("read series.csv (is STL_DATA_DIR right?): %w", err)
	}
	gamesCSV, err := grid.ReadCSV(grid.LoLPath(dataDir, "meta", "games.csv"), "lol")
	if err != nil {
		return err
	}
	teamsCSV, err := grid.ReadCSV(grid.LoLPath(dataDir, "meta", "teams.csv"), "lol")
	if err != nil {
		return err
	}
	playersCSV, err := grid.ReadCSV(grid.LoLPath(dataDir, "meta", "players.csv"), "lol")
	if err != nil {
		return err
	}
	if limit > 0 && limit < len(series) {
		series = series[:limit]
	}

	metaGames := map[string]gameMeta{}
	seriesTeams := map[string][2]string{}
	seriesValid := map[string]bool{}
	for _, g := range gamesCSV {
		m := gameMeta{seriesID: g["series_id"], gameNo: g["game_number"], patch: g["patch"],
			startedAt: g["started_at"], winner: g["winner_team_id"],
			valid: strings.EqualFold(g["session_valid"], "true") && strings.EqualFold(g["finished"], "true")}
		for _, n := range []string{"1", "2"} {
			switch g["team"+n+"_side"] {
			case "blue":
				m.blue = g["team"+n+"_id"]
			case "red":
				m.red = g["team"+n+"_id"]
			}
		}
		metaGames[g["game_id"]] = m
		seriesTeams[m.seriesID] = [2]string{g["team1_id"], g["team2_id"]}
		if m.valid {
			seriesValid[m.seriesID] = true
		}
	}

	_ = os.Remove(dbPath)
	_ = os.Remove(dbPath + ".wal")
	db, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, store.RawSchema); err != nil {
		return fmt.Errorf("schema: %w", err)
	}
	ap, err := db.NewAppenders(ctx, "series", "teams", "players", "games", "roster", "draft",
		"snapshots", "kills", "objectives", "npc_events")
	if err != nil {
		return err
	}

	for _, t := range teamsCSV {
		if err := ap.Row("teams", t["team_id"], t["name"], t["other_names"]); err != nil {
			return err
		}
	}
	for _, p := range playersCSV {
		if err := ap.Row("players", p["player_id"], p["name"], p["latest_team_id"]); err != nil {
			return err
		}
	}
	for _, s := range series {
		ts := seriesTeams[s["series_id"]]
		sched, _ := time.Parse(time.RFC3339, s["scheduled_start"])
		if err := ap.Row("series", s["series_id"], grid.League(s["event"]), s["event"], s["stage"],
			sched, ts[0], ts[1], seriesValid[s["series_id"]]); err != nil {
			return err
		}
	}

	// Replay feeds in parallel; append from this goroutine only.
	jobs := make(chan map[string]string)
	type result struct {
		res *grid.SeriesResult
		err error
		id  string
	}
	results := make(chan result, workers)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for s := range jobs {
				r, err := grid.ReplayFile(grid.LoLPath(dataDir, s["file"]))
				results <- result{r, err, s["series_id"]}
			}
		})
	}
	go func() {
		for _, s := range series {
			jobs <- s
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()

	var nSeries, nGames, nMatch, nMismatch, nKills, nSnaps int
	undo := map[string]int{}
	var mismatches []string
	for r := range results {
		if r.err != nil {
			log.Printf("series %s: %v (skipped)", r.id, r.err)
			continue
		}
		nSeries++
		res := r.res
		for k, v := range res.Undo {
			undo[k] += v
		}
		keep := map[string]bool{}
		for _, g := range res.Games {
			m, ok := metaGames[g.GameID]
			if !ok || g.RolledBack {
				continue
			}
			keep[g.GameID] = true
			nGames++
			if m.valid {
				if g.Winner == m.winner {
					nMatch++
				} else {
					nMismatch++
					mismatches = append(mismatches, fmt.Sprintf("%s/%s replay=%q meta=%q", m.seriesID, g.GameID, g.Winner, m.winner))
				}
			}
			no, _ := strconv.Atoi(m.gameNo)
			started, _ := time.Parse(time.RFC3339Nano, m.startedAt)
			if err := ap.Row("games", g.GameID, m.seriesID, int32(no), m.patch, started, m.blue, m.red,
				m.winner, g.Winner, g.DurationS, m.valid); err != nil {
				return err
			}
		}
		for _, x := range res.Roster {
			if keep[x.GameID] {
				if err := ap.Row("roster", x.GameID, x.PlayerID, x.PlayerName, x.TeamID, x.Side, "", x.ChampionID, x.ChampionName); err != nil {
					return err
				}
			}
		}
		for _, x := range res.Draft {
			if keep[x.GameID] {
				if err := ap.Row("draft", x.GameID, int32(x.Seq), x.TeamID, x.Action, x.ChampionID, x.ChampionName); err != nil {
					return err
				}
			}
		}
		for _, x := range res.Snapshots {
			if keep[x.GameID] {
				nSnaps++
				if err := ap.Row("snapshots", x.GameID, x.T, x.PlayerID, x.TeamID, x.X, x.Y, x.HasPos,
					x.NetWorth, x.HPPct, x.Alive, int32(x.Level), x.LastUltT, x.UltReady); err != nil {
					return err
				}
			}
		}
		for _, x := range res.Kills {
			if keep[x.GameID] {
				nKills++
				if err := ap.Row("kills", x.GameID, x.T, x.KillerID, x.VictimID, x.KillerTeam, x.VictimTeam,
					strings.Join(x.Assists, ","), x.KX, x.KY, x.VX, x.VY); err != nil {
					return err
				}
			}
		}
		for _, x := range res.Objectives {
			if keep[x.GameID] {
				if err := ap.Row("objectives", x.GameID, x.T, x.Type, x.Subtype, x.TeamID, x.PlayerID, x.X, x.Y); err != nil {
					return err
				}
			}
		}
		for _, x := range res.NPCEvents {
			if keep[x.GameID] {
				if err := ap.Row("npc_events", x.GameID, x.T, x.NPCID, x.Alive, x.X, x.Y); err != nil {
					return err
				}
			}
		}
		if nSeries%50 == 0 {
			log.Printf("%d/%d series, %d games, %s", nSeries, len(series), nGames, time.Since(start).Round(time.Second))
		}
	}
	if err := ap.Close(); err != nil {
		return err
	}

	log.Printf("ingested %d series, %d games, %d kills, %d snapshots in %s",
		nSeries, nGames, nKills, nSnaps, time.Since(start).Round(time.Second))
	keys := make([]string, 0, len(undo))
	for k := range undo {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		log.Printf("undo events: %s = %d", k, undo[k])
	}
	total := nMatch + nMismatch
	log.Printf("winner check vs meta/games.csv: %d/%d valid games match", nMatch, total)
	for i, m := range mismatches {
		if i >= 10 {
			break
		}
		log.Printf("  mismatch %s", m)
	}
	if nMismatch > 0 {
		return fmt.Errorf("%d games disagree with meta/games.csv", nMismatch)
	}
	return nil
}
