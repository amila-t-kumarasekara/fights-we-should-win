package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/amilak/fights-we-should-win/internal/query"
)

const instructions = `Fights We Should Win: League of Legends teamfight analytics from GRID data (LCS, LCK, LEC, LTA; 2025-2026).
Every teamfight has a pre-fight win probability (p_win) from a calibrated logistic model. A "should-win" fight is one a team
was favored in (p_win >= 0.65) and lost. FPAE = actual fight wins minus expected wins; positive means a team beats its setups.
Start with list_teams to resolve names, then find_fights / get_fight. Cite fight_id values for every claim.`

// NewServer builds an MCP server exposing the tool registry.
func NewServer(q *query.Q) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "fights-we-should-win", Version: "1.0.0"},
		&mcp.ServerOptions{Instructions: instructions})
	for _, t := range Tools(q) {
		t := t
		s.AddTool(&mcp.Tool{Name: t.Name, Description: t.Description, InputSchema: t.Schema},
			func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				out, err := t.Run(ctx, req.Params.Arguments)
				if err != nil {
					return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil
				}
				b, err := json.Marshal(out)
				if err != nil {
					return nil, err
				}
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil
			})
	}
	return s
}

// HTTPHandler serves the MCP server over streamable HTTP.
func HTTPHandler(q *query.Q) http.Handler {
	s := NewServer(q)
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, nil)
}
