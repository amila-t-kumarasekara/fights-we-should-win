// Command mcp serves the fight tools over MCP stdio, for agents in JetBrains
// Air, Junie, Claude Code or Claude Desktop. The same tools are also available
// over streamable HTTP at /mcp on the API server.
package main

import (
	"context"
	"flag"
	"log"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/amilak/fights-we-should-win/internal/mcpserver"
	"github.com/amilak/fights-we-should-win/internal/query"
	"github.com/amilak/fights-we-should-win/internal/store"
)

func main() {
	dbPath := flag.String("db", store.Path(), "DuckDB path (FWS_DB)")
	flag.Parse()
	log.SetOutput(os.Stderr) // stdout carries the MCP protocol
	db, err := store.OpenReadOnly(*dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	s := mcpserver.NewServer(query.New(db.DB))
	if err := s.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}
