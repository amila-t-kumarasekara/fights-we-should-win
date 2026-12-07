package mcpserver

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/amilak/fights-we-should-win/internal/query"
	"github.com/amilak/fights-we-should-win/internal/store"
)

func TestMCPTools(t *testing.T) {
	path := "../../" + store.DefaultPath
	if _, err := os.Stat(path); err != nil {
		t.Skip("no cache; run make pipeline")
	}
	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	srv := NewServer(query.New(db.DB))
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	tl, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tl.Tools) != 6 {
		t.Fatalf("want 6 tools, got %d", len(tl.Tools))
	}
	calls := []struct {
		name string
		args map[string]any
		want string
	}{
		{"list_teams", map[string]any{"name": "Cloud9"}, "Cloud9 Kia"},
		{"find_fights", map[string]any{"team": "Cloud9 Kia", "should_win": true, "year": "2026", "zone": "baron_pit,top_river", "limit": 3}, "fight_id"},
		{"get_fight", map[string]any{"fight_id": "3000374-g4-10"}, "contributions"},
		{"team_fight_profile", map[string]any{"team": "Cloud9 Kia", "year": "2026"}, "by_zone"},
		{"opponent_report", map[string]any{"opponent": "Team Liquid", "us": "Cloud9 Kia"}, "insights"},
		{"compare_teams", map[string]any{"team_a": "Cloud9 Kia", "team_b": "Team Liquid", "year": "2026"}, "team_b"},
		{"find_fights", map[string]any{"team": "nonexistent team xyz"}, "no team matches"},
	}
	for _, c := range calls {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: c.name, Arguments: c.args})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		text := res.Content[0].(*mcp.TextContent).Text
		if !strings.Contains(text, c.want) {
			t.Errorf("%s: want %q in %.300s", c.name, c.want, text)
		}
		t.Logf("%s ok (%d bytes)", c.name, len(text))
	}
}
