package grid

import (
	"os"
	"path/filepath"
	"testing"
)

func dataDir() string {
	if d := os.Getenv("STL_DATA_DIR"); d != "" {
		return d
	}
	return "../../../stl-hackathon-2026-grid-starter"
}

// TestReadSeries runs against a real feed when the data clone is present.
func TestReadSeries(t *testing.T) {
	path := filepath.Join(dataDir(), "lol", "events_3000372_grid.jsonl.zst")
	if _, err := os.Stat(path); err != nil {
		t.Skip("data clone not available")
	}
	games, err := ReadSeries(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range games {
		t.Logf("game %s blue=%s red=%s winner=%s dur=%.0f snaps=%d kills=%d objs=%d draft=%d players=%v rolled=%v",
			g.ID[:8], g.BlueName, g.RedName, g.WinnerID, g.DurationS, len(g.Snapshots), len(g.Kills), len(g.Objectives), len(g.Draft), g.NumPlayers, g.RolledBack)
		if len(g.Kills) > 3 {
			k := g.Kills[3]
			t.Logf("  kill t=%.0f killer=%s victim=%s assists=%v pos=%v", k.T, k.KillerID, k.VictimID, k.AssistIDs, k.VictimPos)
			s := g.SnapshotAt(k.T - 5)
			t.Logf("  snap t=%.0f p0=%+v npc=%+v", s.T, s.P[0], s.NPC)
		}
	}
}
