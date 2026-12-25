package query

import (
	"strings"
	"testing"
)

func TestTiedBanResponses(t *testing.T) {
	// An opener tied with two others should never be the sole recommendation.
	games := []*draftGame{
		{picks: []string{"Wolf", "Crane", "B", "C", "D"}},
		{picks: []string{"Wolf", "Crane", "B", "C", "D"}},
		{against: []string{"Wolf"}, picks: []string{"A", "B", "C", "D", "E"}},
		{against: []string{"Wolf"}, picks: []string{"B", "C", "D", "E", "F"}},
		{against: []string{"Wolf"}, picks: []string{"C", "D", "E", "F", "G"}},
	}
	var report Scout
	report.summarize(games, ScoutFilter{})
	report.suggest(games, ScoutFilter{})
	got := report.Advice[0].Action
	if !strings.Contains(got, "3 pairs tied") || strings.Contains(got, "Prepare for both") {
		t.Fatalf("Expected tied alternatives. Got %q", got)
	}
}
