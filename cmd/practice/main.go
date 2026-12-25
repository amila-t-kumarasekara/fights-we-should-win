// Command practice exports the fictional judge experience. It accepts no
// database argument. Its only input is a freshly generated temporary league.
package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"fws/internal/model"
	"fws/internal/query"
	"fws/internal/store"
)

func must[T any](v T, err error) T {
	if err != nil {
		log.Fatal(err)
	}
	return v
}
func main() {
	ctx := context.Background()
	dir := must(os.MkdirTemp("", "practice-"))
	defer os.RemoveAll(dir)
	dbFile := filepath.Join(dir, "fiction.duckdb")
	for _, args := range [][]string{{"run", "./cmd/ingest", "-demo"}, {"run", "./cmd/score", "-model", "model/demo.json"}} {
		cmd := exec.Command("go", append(args, "-db", dbFile)...)
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			log.Fatal(err)
		}
	}
	db := must(store.OpenReadOnly(dbFile))
	defer db.Close()
	s := query.Store{DB: db, Model: must(model.Load("model/demo.json"))}
	teams := must(s.Teams(ctx, query.TeamFilter{}))
	if len(teams) != 2 || s.Model.Version != "demo-v1" {
		log.Fatal("expected practice league")
	}
	data := map[string]any{"meta": map[string]any{"meta": must(s.Meta(ctx)), "agent": false},
		"teams": teams, "champions": must(s.Champions(ctx))}
	out := os.Args[1]
	save := func(name string, v any) {
		if err := os.WriteFile(filepath.Join(out, name+".json"), must(json.Marshal(v)), 0644); err != nil {
			log.Fatal(err)
		}
	}
	for _, id := range []string{"Atlas", "Boreal"} {
		them := "Boreal"
		if id == "Boreal" {
			them = "Atlas"
		}
		key := "teams/" + id + "/"
		data[key+"profile"] = must(s.TeamProfile(ctx, id, query.FightFilter{}))
		data[key+"scout"] = must(s.PracticeRows(ctx, them, id))
		rows := must(s.FindFights(ctx, query.FightFilter{TeamID: id, Limit: 300}))
		data[key+"fights"] = rows
		if id == "Atlas" {
			for _, r := range rows {
				save(r.FightID, must(s.GetFight(ctx, r.FightID)))
			}
		}
		for _, n := range []int{5, 10, 20, 50} {
			data[key+"report"+strconv.Itoa(n)] = must(s.OpponentReport(ctx, id, them, n))
		}
		for i := 1; i <= 5; i++ {
			data[key+"draft"+strconv.Itoa(i)] = must(s.DraftPool(ctx, id, them, i))
		}
	}
	save("league", data)
}
