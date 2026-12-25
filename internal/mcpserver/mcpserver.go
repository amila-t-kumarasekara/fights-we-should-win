// Package mcpserver exposes the coaching tools over the Model Context
// Protocol, for stdio (cmd/mcp) and streamable HTTP (cmd/api at /mcp).
package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"fws/internal/tools"
)

const instructions = `Fights We Should Win: teamfight analytics for League of Legends coaches (GRID data, LCK/LEC/LTA/LCS 2025-2026).
Each teamfight has a retrospective win estimate (p_win) anchored to the first death. Use it for review only. A "should-win" fight is one a team was favored in (p_win >= 0.65) and lost.
FPAE = fight wins minus expected wins. Start with list_teams to resolve names, then find_fights / team_fight_profile / opponent_report / scout_draft.
Cite fights by fight_id.`

// New builds an MCP server with every tool registered.
func New(ts []tools.Tool) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "fights-we-should-win", Version: "0.1.0"},
		&mcp.ServerOptions{Instructions: instructions})
	for _, t := range ts {
		s.AddTool(&mcp.Tool{Name: t.Name, Description: t.Description, InputSchema: t.Schema},
			func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				out, err := t.Call(ctx, req.Params.Arguments)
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

func HTTPHandler(ts []tools.Tool) http.Handler {
	srv := New(ts)
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil)
}
