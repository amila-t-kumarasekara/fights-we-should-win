package grid

import (
	"os"
	"path/filepath"
	"testing"
)

// TestReplaySmoke replays one LCS series from the local data clone.
// It is skipped when the data clone is not available.
func TestReplaySmoke(t *testing.T) {
	dir := os.Getenv("STL_DATA_DIR")
	if dir == "" {
		dir = "../../../stl-hackathon-2026-grid-starter"
	}
	path := filepath.Join(dir, "lol", "events_3000378_grid.jsonl.zst")
	if _, err := os.Stat(path); err != nil {
		t.Skip("data clone not found")
	}
	res, err := ReplayFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("envelopes=%d events=%d games=%d kills=%d snaps=%d objs=%d npc=%d draft=%d roster=%d undo=%v",
		res.Envelopes, res.Events, len(res.Games), len(res.Kills), len(res.Snapshots),
		len(res.Objectives), len(res.NPCEvents), len(res.Draft), len(res.Roster), res.Undo)
	for _, g := range res.Games {
		t.Logf("game %s seq=%d blue=%s red=%s winner=%s dur=%.0f", g.GameID, g.Seq, g.BlueTeam, g.RedTeam, g.Winner, g.DurationS)
	}
	if len(res.Kills) != 101 {
		t.Errorf("kills = %d, want 101", len(res.Kills))
	}
	for i, k := range res.Kills[:3] {
		t.Logf("kill %d %+v", i, k)
	}
	for i, o := range res.Objectives[:5] {
		t.Logf("obj %d %+v", i, o)
	}
}
