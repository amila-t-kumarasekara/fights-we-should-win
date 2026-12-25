package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"fws/internal/model"
	"fws/internal/query"
	"fws/internal/store"
)

// TestRoutes hits every REST endpoint and the web fallback against the
// local cache (skipped when the cache has not been built).
func TestRoutes(t *testing.T) {
	if _, err := os.Stat("../../.cache/fws.duckdb"); err != nil {
		t.Skip("no local cache; run make data")
	}
	db, err := store.OpenReadOnly("../../.cache/fws.duckdb")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m, _ := model.Load("../../model/model.json")
	srv := httptest.NewServer(newRouter(&query.Store{DB: db, Model: m}, "../../web/dist"))
	defer srv.Close()

	get := func(path string, want int) string {
		t.Helper()
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != want {
			t.Fatalf("GET %s: status %d, want %d: %.300s", path, res.StatusCode, want, b)
		}
		return string(b)
	}
	var status struct {
		Meta query.Meta `json:"meta"`
	}
	if err := json.Unmarshal([]byte(get("/api/meta", 200)), &status); err != nil || status.Meta.Counts["tagged_losses"] == 0 || status.Meta.Counts["tagged_losses"] > status.Meta.Counts["favored_losses"] {
		t.Fatalf("invalid review coverage: %v, %v", status.Meta.Counts, err)
	}
	var opponent query.OpponentReport
	if err := json.Unmarshal([]byte(get("/api/teams/54198/report?vs=47351&lastN=10", 200)), &opponent); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, bucket := range opponent.ByGold {
		n += bucket.Fights
	}
	if len(opponent.ByGold) != 5 || n == 0 || n != opponent.Profile.Team.Fights || opponent.Rank < 1 || opponent.Rank > opponent.RankedTeams {
		t.Fatalf("report %d fights in five buckets, rank %d of %d", n, opponent.Rank, opponent.RankedTeams)
	}
	get("/api/champions", 200)
	get("/api/teams/54198/scout?vs=47351&game=1&champion=Lucian&status=open", 200)
	get("/api/teams/54198/scout?vs=54198", 400)
	get("/api/teams/54198/scout?vs=47351&challenge=bogus", 404)
	get("/api/teams?league=LCS&year=2026", 200)
	body := get("/api/teams/47351/fights?shouldWin=true&year=2026&limit=3", 200)
	var rows []query.FightRow
	if err := json.Unmarshal([]byte(body), &rows); err != nil || len(rows) == 0 {
		t.Fatalf("fights: %v %d", err, len(rows))
	}
	get("/api/fights/"+rows[0].FightID, 200)
	get("/api/fights/does-not-exist", 404)
	for _, tc := range []struct {
		body string
		want int
	}{
		{`{"team":"47351","nearby":0,"ultimates":0,"gold_delta":250}`, 200},
		{`{"team":"47351","nearby":6}`, 400},
		{`{"team":"unknown"}`, 400},
	} {
		res, err := http.Post(srv.URL+"/api/fights/"+rows[0].FightID+"/scenario", "application/json", strings.NewReader(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != tc.want {
			t.Fatalf("scenario: status %d, want %d", res.StatusCode, tc.want)
		}
	}
	get("/api/teams/47351/profile?year=2026", 200)
	get("/api/teams/47363/report?vs=47351&lastN=10", 200)
	get("/api/compare?a=47351&b=47363&year=2026", 200)
	get("/api/league/baselines?league=LCS", 200)
	get("/api/fan/fight", 200)
	if _, err := os.Stat("../../web/dist/index.html"); err == nil {
		if !strings.Contains(get("/", 200), "<div id=\"root\">") {
			t.Error("index.html not served")
		}
		get("/some/client/route", 200)
	}
}
