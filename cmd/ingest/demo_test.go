package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"fws/internal/query"
	"fws/internal/store"
)

// Exercise the same SQL as local mode in CI without the licensed clone.
func TestPracticeScouting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "practice.duckdb")
	if err := writeDemo(path); err != nil {
		t.Fatal(err)
	}
	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := query.Store{DB: db}
	ctx := context.Background()
	pool, err := s.Champions(ctx)
	if err != nil || len(pool) < 60 {
		t.Fatal(err, len(pool))
	}
	usage, err := s.DraftPool(ctx, "Atlas", "Boreal", 5)
	if err != nil || usage.Samples != [2]int{8, 8} || usage.Games != 40 {
		t.Fatal(usage, err)
	}
	for _, action := range []string{"pick", "ban"} {
		total := 0
		for _, n := range usage.Recent[action] {
			total += n
		}
		if total != 400 {
			t.Fatalf("wrong recent %s count: %d", action, total)
		}
	}
	f := query.ScoutFilter{Team: "Atlas", Opponent: "Boreal", Game: 1, HeadToHead: true}
	scout := func() *query.Scout {
		t.Helper()
		r, err := s.Scouting(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	all := scout()
	if all.Games != 8 || len(all.Advice) != 3 || len(all.Openers) != 2 || all.Openers[0].Games != 6 ||
		all.Wins+all.Losses+all.Even != 32 || len(all.Players) != 10 {
		t.Fatalf("unexpected scout counts: %+v", all.Record)
	}
	f.Challenge = all.Meetings[2].ID
	before := scout()
	if len(before.Rotations) != 5 {
		t.Fatal("rotation sample ignores cutoff")
	}
	for _, r := range before.Rotations {
		if r.Date >= before.Target.Date || len(r.Route) != 3 || r.Nearby == nil {
			t.Fatal("missing or leaked path")
		}
	}
	if before.Games != 5 || before.Actual != nil {
		t.Fatal("cutoff failed")
	}
	f.Reveal = true
	after := scout()
	if after.Games != 5 || after.Actual == nil || len(after.Actual.Examples) != 4 {
		t.Fatal("reveal failed")
	}
	f.Challenge = ""
	f.Reveal = false
	f.Champion = "Wolf Ashen"
	f.Status = "banned"
	if scout().Games != 2 {
		t.Fatal("incorrect ban response")
	}
	f.Status = "open"
	if advice := scout().Advice[0].Action; !strings.Contains(advice, "Fox Ashen → Elk Ashen in 2 of 2 games") {
		t.Fatal("ban comparison lost its alternative", advice)
	}
	f.Game = 2
	if scout().Games != 2 {
		t.Fatal("previous picks should be locked, previous bans released")
	}
}
