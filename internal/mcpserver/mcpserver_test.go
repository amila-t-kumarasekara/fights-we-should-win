package mcpserver

import (
	"context"
	"os"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"fws/internal/model"
	"fws/internal/query"
	"fws/internal/store"
	"fws/internal/tools"
)

func TestMCPRoundTrip(t *testing.T) {
	path := "../../.cache/fws.duckdb"
	if _, err := os.Stat(path); err != nil {
		t.Skip("no local cache; run make data")
	}
	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m, _ := model.Load("../../model/model.json")
	srv := New(tools.All(&query.Store{DB: db, Model: m}))

	ctx := context.Background()
	ct, st := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	lt, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(lt.Tools) != 8 {
		t.Fatalf("want 8 tools, got %d", len(lt.Tools))
	}
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "find_fights",
		Arguments: map[string]any{"team": "Cloud9", "should_win": true, "limit": 3}})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	t.Logf("find_fights via MCP: %.300s", text)

	bad, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_fight", Arguments: map[string]any{"fight_id": "missing"}})
	if err != nil {
		t.Fatal(err)
	}
	if !bad.IsError {
		t.Error("expected tool error for a missing fight")
	}
}
