# Junie guidelines: Fights We Should Win

LoL teamfight analytics: Go (ingest, fight engine, API, MCP, agent), Python (offline training), React/TypeScript (web).

## Data rules (most important)
- The GRID data lives in `../stl-hackathon-2026-grid-starter` (env `STL_DATA_DIR`). **Never** copy, decompress into, or commit any of it in this repo: no `.zst`, `.jsonl`, `meta/` copies, `.duckdb`, extracts or caches. The cache is `.cache/fws.duckdb` (gitignored).
- Check staged files before every commit (`git diff --cached --name-only`, `make check-data`). Never `git add -A` blindly.
- Only code, `model/model.json` (coefficients), screenshots and aggregate charts may be committed.
- Stream feeds; don't decompress whole files. To learn the schema, read a few envelopes of one file.

## Layout
- `internal/grid`: feed replay into per-second snapshots. `internal/fights`: detection, features, tags (feature order must match `training/train.py`).
- `internal/query`: the single read layer for the REST API (`cmd/api`), MCP (`internal/mcpserver`, `cmd/mcp`) and the agent (`internal/agent`). Add metrics here, never in handlers.
- `internal/tools`: tool definitions shared by MCP and the agent.
- `web/src`: React app (hash routes in `App.tsx`; pages in `pages/`; hand-drawn SVG in `components/`).

## Build and test
- `make data` (ingest + score), `make run` (http://localhost:8080), `make web`, `make train`.
- `go test ./...`: tests that need the local cache or data skip themselves when it's absent.
- `npm --prefix web run build` must type-check cleanly.
- Use `go -C`, `npm --prefix`, `uv run --project` and absolute paths rather than `cd` (the developer's shell wraps `cd`).

## Conventions
- Every number shown to a coach must come from `internal/query`; the agent may only state numbers returned by tools.
- Location features must use pre-fight positions, never the kill centroid (that leaks the outcome; see `docs/methodology.md`).
- Log every agent session (task, agent, what was right, what was fixed) in `docs/ai-workflow.md`.
