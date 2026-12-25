package tools

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"fws/internal/model"
	"fws/internal/query"
	"fws/internal/store"
)

// TestToolsAgainstCache exercises every tool against the local DuckDB cache
// when it exists (it is built from licensed data, so CI skips this).
func TestToolsAgainstCache(t *testing.T) {
	path := "../../.cache/fws.duckdb"
	if _, err := os.Stat(path); err != nil {
		t.Skip("no local cache; run make data")
	}
	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m, err := model.Load("../../model/model.json")
	if err != nil {
		t.Fatal(err)
	}
	s := &query.Store{DB: db, Model: m}
	byName := map[string]Tool{}
	for _, tl := range All(s) {
		byName[tl.Name] = tl
	}
	ctx := context.Background()
	call := func(name, args string) []byte {
		t.Helper()
		out, err := byName[name].Call(ctx, json.RawMessage(args))
		if err != nil {
			t.Fatalf("%s(%s): %v", name, args, err)
		}
		b, _ := json.Marshal(out)
		if testing.Verbose() {
			n := min(len(b), 900)
			t.Logf("%s(%s) -> %d bytes: %s", name, args, len(b), b[:n])
		}
		return b
	}

	call("list_teams", `{"query":"Cloud9"}`)
	var ff struct {
		Count  int              `json:"count"`
		Fights []query.FightRow `json:"fights"`
	}
	_ = json.Unmarshal(call("find_fights", `{"team":"Cloud9 Kia","should_win":true,"year":2026,"limit":5}`), &ff)
	if ff.Count == 0 {
		t.Fatal("expected Cloud9 should-win fights in 2026")
	}
	for _, f := range ff.Fights {
		if !f.ShouldWin || f.PWin < query.ShouldWinP {
			t.Errorf("fight %s is not should-win: p=%.2f won=%v", f.FightID, f.PWin, f.Won)
		}
	}
	call("get_fight", `{"fight_id":"`+ff.Fights[0].FightID+`"}`)
	d, err := s.GetFight(ctx, ff.Fights[0].FightID)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Frames) == 0 || len(d.Kills) == 0 || len(d.Players) != 10 {
		t.Errorf("fight detail incomplete: frames=%d kills=%d players=%d", len(d.Frames), len(d.Kills), len(d.Players))
	}
	t.Logf("explanation: %s", d.Explanation)
	call("team_fight_profile", `{"team":"Cloud9 Kia","year":2026}`)
	call("opponent_report", `{"opponent":"Team Liquid","our_team":"Cloud9 Kia","last_n":10}`)
	call("scout_draft", `{"our_team":"Cloud9 Kia","opponent":"LYON","game":1,"head_to_head":true}`)
	call("compare_teams", `{"team_a":"Cloud9 Kia","team_b":"FlyQuest","year":2026}`)
	call("league_baselines", `{"league":"LCS","year":2026}`)

	if _, err := byName["get_fight"].Call(ctx, json.RawMessage(`{"fight_id":"nope"}`)); err == nil {
		t.Error("expected not-found error")
	}
}
