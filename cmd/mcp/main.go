// Command mcp runs the Fights We Should Win MCP server over stdio, so any
// MCP client (JetBrains Air, Junie, Claude) can call the coaching tools.
//
//	{"command": "/path/to/bin/mcp", "args": ["-db", "/path/to/.cache/fws.duckdb"]}
package main

import (
	"context"
	"flag"
	"log"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"fws/internal/mcpserver"
	"fws/internal/model"
	"fws/internal/query"
	"fws/internal/store"
	"fws/internal/tools"
)

func main() {
	dbPath := flag.String("db", envOr("FWS_DB", ".cache/fws.duckdb"), "DuckDB path")
	modelPath := flag.String("model", envOr("FWS_MODEL", "model/model.json"), "model.json path")
	flag.Parse()
	log.SetOutput(os.Stderr) // stdout carries the protocol

	db, err := store.OpenReadOnly(*dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	m, _ := model.Load(*modelPath)
	s := mcpserver.New(tools.All(&query.Store{DB: db, Model: m}))
	if err := s.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
