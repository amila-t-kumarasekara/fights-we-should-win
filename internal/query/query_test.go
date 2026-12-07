package query

import (
	"context"
	"os"
	"testing"

	"github.com/amilak/fights-we-should-win/internal/store"
)

// TestQueriesAgainstCache runs every query on the local cache. Skipped when
// the pipeline has not been run.
func TestQueriesAgainstCache(t *testing.T) {
	path := "../../" + store.DefaultPath
	if _, err := os.Stat(path); err != nil {
		t.Skip("no cache; run make pipeline")
	}
	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	q := New(db.DB)
	ctx := context.Background()

	teams, err := q.ListTeams(ctx, Scope{League: "LCS"}, "Cloud9")
	if err != nil || len(teams) == 0 {
		t.Fatalf("ListTeams: %v %d", err, len(teams))
	}
	c9 := teams[0]
	t.Logf("team %+v", c9)

	all, err := q.ListTeams(ctx, Scope{League: "LCS", Year: "2026"}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d LCS 2026 teams", len(all))

	page, err := q.FindFights(ctx, FightFilter{TeamID: c9.TeamID, ShouldWin: true, Scope: Scope{Year: "2026"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("C9 2026 should-win lost: %d", page.Total)
	if len(page.Fights) == 0 {
		t.Fatal("no should-win fights")
	}
	f := page.Fights[0]
	t.Logf("top: %+v", f)

	d, err := q.GetFight(ctx, f.FightID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("fight %s kills=%d players=%d objs=%d contrib=%d prev=%s next=%s", d.FightID, len(d.Kills), len(d.Players), len(d.Objectives), len(d.Contributions), d.Prev, d.Next)

	prof, err := q.TeamProfile(ctx, c9.TeamID, Scope{Year: "2026"})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("profile zones=%d minutes=%d heat=%d trend=%d picks=%d tags=%v", len(prof.ByZone), len(prof.ByMinute), len(prof.Heat), len(prof.Trend), len(prof.Picks), prof.LossTags)

	tl, _ := q.ListTeams(ctx, Scope{League: "LCS"}, "Liquid")
	if len(tl) > 0 {
		r, err := q.OpponentReport(ctx, tl[0].TeamID, c9.TeamID, Scope{LastN: 10})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("report rank %d/%d insights:", r.FPAERank, r.LeagueTeams)
		for _, s := range r.Insights {
			t.Log("  ", s)
		}
		if r.HeadToHead != nil {
			t.Logf("h2h %+v", *r.HeadToHead)
		}
	}
	bl, err := q.LeagueBaseline(ctx, Scope{League: "LCS"})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("baseline fpg=%.2f favoredWR=%.3f blueWR=%.3f sd=%.3f", bl.FightsPerGame, bl.FavoredWinRate, bl.BlueWinRate, bl.FPAEPerGameSD)
	sp, err := q.Splits(ctx)
	if err != nil || len(sp) == 0 {
		t.Fatal(err)
	}
}
