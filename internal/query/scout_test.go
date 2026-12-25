package query

import (
	"context"
	"os"
	"testing"

	"fws/internal/store"
)

func TestScoutCounts(t *testing.T) {
	yes, no := true, false
	a := &draftGame{series: "a", first: true, side: "red", patch: "a", picks: []string{"X", "Y", "Z", "Q", "W"}, players: []string{"Tom", "Eva"}, bans: []string{"T"}, fights: []Example{{Won: &yes, Zone: "river"}, {Won: &no, Zone: "river"}, {Zone: "river"}}}
	b := &draftGame{series: "b", side: "blue", patch: "b", picks: []string{"Y", "Q", "Z", "W", "T"}, against: []string{"X"}}
	for _, tc := range []struct {
		filter ScoutFilter
		games  int
	}{
		{ScoutFilter{}, 2}, {ScoutFilter{Side: "red", Order: "first"}, 1}, {ScoutFilter{Side: "red", Order: "second"}, 0}, {ScoutFilter{Patch: "b"}, 1},
		{ScoutFilter{Champion: "X", Status: "open"}, 1}, {ScoutFilter{Champion: "X", Status: "banned"}, 1}, {ScoutFilter{Champion: "Y", Status: "picked"}, 2}} {
		var r Scout
		r.summarize([]*draftGame{a, b}, tc.filter)
		if r.Games != tc.games {
			t.Fatal(tc, r.Games)
		}
		if r.Games == 2 && (r.Pairs[0].Games != 2 || r.Players[0].Name != "Eva + Tom" || r.Zones[0].Record != (Record{1, 1, 1, 1})) {
			t.Fatalf("%+v", r)
		}
	}
}
func TestScoutLocal(t *testing.T) {
	path := "../../.cache/fws.duckdb"
	if _, err := os.Stat(path); err != nil {
		t.Skip("local data optional")
	}
	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := Store{DB: db}
	f := ScoutFilter{Team: "47351", Opponent: "54198", Game: 1, HeadToHead: true, Last: 4}
	get := func() *Scout {
		t.Helper()
		r, err := s.Scouting(context.Background(), f)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	first := get()
	if len(first.Meetings) < 2 || len(first.Advice) != 3 {
		t.Fatal("missing data")
	}
	f.Challenge = first.Meetings[0].ID
	before := get()
	if before.Actual != nil || before.Target == nil {
		t.Fatal("result disclosed")
	}
	for _, p := range before.Openers {
		for _, e := range p.Examples {
			if e.Date >= before.Target.Date {
				t.Fatal("future evidence")
			}
		}
	}
	f.Reveal = true
	if r := get(); r.Actual == nil || len(r.Actual.Picks) != 5 || r.Games != before.Games {
		t.Fatal("invalid reveal")
	}
	f.Challenge = first.Meetings[len(first.Meetings)-1].ID
	if get().Games != 0 {
		t.Fatal("oldest meeting has prior data")
	}
}
