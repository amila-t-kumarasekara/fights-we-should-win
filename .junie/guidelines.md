# Guidelines for Junie and other agents in this repo

## Never commit the data
- The GRID data clone lives at `$STL_DATA_DIR` (default `../stl-hackathon-2026-grid-starter`), outside this repo.
- Never add `.zst`, `.jsonl`, `.duckdb`, `.parquet`, `.cache/`, CSV extracts, `meta/` copies or `training/model.json`.
- Check staged files with `git diff --cached --name-only`; don't `git add -A` blindly. The pre-commit hook is `scripts/check-no-data.sh`.

## Layout
- Go: `cmd/{ingest,fights,api,mcp}`, `internal/{grid,store,fights,model,query,mcpserver,agent}`.
- All numbers shown anywhere come from `internal/query`; add new metrics there so the API, MCP tools and coach agent stay consistent.
- Python is training-only (`training/train.py`); the Go scorer reads `model.json`.
- Web: `web/` (React + TS + Vite). Types in `web/src/api.ts` mirror `internal/query`.

## Commands
- `make pipeline` rebuilds the cache; `make test`; `make serve`; `make web`.
- MCP over stdio: `./bin/mcp`; over HTTP: `/mcp` on the API server.

## Conventions
- Fight ids look like `3000374-g4-10` (series, game, fight number). Agents must cite them.
- Thresholds live in `internal/fights.DefaultParams`; document any change in `docs/methodology.md`.
- Log notable agent work in `docs/ai-workflow.md`.
