# Fights We Should Win

A League of Legends coaching tool that finds every teamfight in the GRID data, estimates each team's chance of winning it **before it starts**, and shows coaches the fights their team was favored to win and lost — with the likely reason — plus the same breakdown for the next opponent.

Built for **Sky's The Limit 2026 – Cloud9 x JetBrains Hackathon**, Category 2 (League of Legends).

![Calibration of the pre-fight model](docs/img/calibration.png)

## What it does

| Screen | For |
|---|---|
| **Dashboard** | FPAE headline (fight performance above expected), should-win losses, fights-per-game trend, where the team fights vs the league |
| **Should-win fights** | Every teamfight the team was ≥ 65% to win and lost, sorted by p(win), filterable by zone, reason, game time, opponent |
| **Fight replay** | Schematic-map replay of the fight, pre-fight win chance per side, the features that made the team favored, kill feed, players, loss tags |
| **Opponent report** | One-click pre-match brief: where and when they fight, FPAE vs league and rank, win rate by gold state, picks, head-to-head fights |
| **Ask the coach** | LLM agent (Claude or any OpenAI-compatible model) that answers with the same tools as the MCP server; every fight it mentions is a clickable citation |
| **Call the Fight** | Fan/booth mode: a real pro setup with names hidden — call the winner, watch the replay, beat the model |
| **Method** | Calibration, model weights, fight definition, tags and known limits |

The same queries are exposed as an **MCP server** (`list_teams`, `find_fights`, `get_fight`, `team_fight_profile`, `opponent_report`, `compare_teams`) over stdio and streamable HTTP, so any agent in JetBrains Air, Junie or Claude can use them.

## Results on the full LoL pack

- 745 series, 1,741 games ingested in ~17 s; per-game winners match `meta/games.csv` for **1697/1697** valid games.
- 25,304 kill clusters → **9,252 teamfights**.
- Pre-fight model (L2 logistic regression, 16 features), 5-fold out-of-fold by series: **log loss 0.505 vs 0.545** for gold-only, **AUC 0.83 vs 0.80**, max calibration gap **2.0 points** per bin.
- Cloud9 Kia, 2026: **24 should-win fights lost** of 153 fights they were favored in.

## Quick start (judges): Docker

You need Docker and a clone of the data repo **next to** this repo (the data is never in this repo).

```bash
git clone https://github.com/cloud9esports/stl-hackathon-2026-grid-starter.git   # data, ~1.4 GB
git clone <this repo> fights-we-should-win
cd fights-we-should-win
STL_DATA_DIR=../stl-hackathon-2026-grid-starter docker compose up --build
```

Open <http://localhost:8080>. The first start replays the feeds, detects fights, trains and scores the model (about a minute) and caches the result in a Docker volume. **Ask the coach** needs an LLM (see below); every other screen works without it.

## Coach agent: choose the LLM

The coach agent is provider-agnostic (`internal/agent/provider.go`): one agent loop, two adapters. Configure with environment variables:

| Variable | Meaning |
|---|---|
| `FWS_LLM_PROVIDER` | `anthropic` or `openai` (OpenAI-compatible). Optional: auto-detected from the keys below. |
| `FWS_LLM_MODEL` | Model id. Anthropic default `claude-opus-5-5`; **required** for `openai`. |
| `FWS_LLM_BASE_URL` | OpenAI-compatible base URL, default `https://api.openai.com/v1`. |
| `FWS_LLM_API_KEY` | Key for the OpenAI-compatible endpoint (falls back to `OPENAI_API_KEY`; leave empty for local servers). |
| `ANTHROPIC_API_KEY` | Key for the Anthropic adapter. |

```bash
# Claude
ANTHROPIC_API_KEY=sk-ant-... make serve

# OpenAI or any hosted OpenAI-compatible API (OpenRouter, Together, Groq, Azure-style gateways)
FWS_LLM_PROVIDER=openai FWS_LLM_BASE_URL=https://api.openai.com/v1 FWS_LLM_MODEL=<model> FWS_LLM_API_KEY=... make serve

# Local model via Ollama / LM Studio / vLLM (must support tool calling)
FWS_LLM_PROVIDER=openai FWS_LLM_BASE_URL=http://localhost:11434/v1 FWS_LLM_MODEL=<model> make serve
```

**Data notice.** To answer, the agent sends the question and the tool results it reads (fight rows, team and player names derived from the GRID data) to the configured LLM provider. The data is licensed for this hackathon only, so use a provider account whose data-retention settings you have checked, or a local model. The coach screen shows the same notice.

In Docker, pass the same variables to `docker compose up`; for a server on your machine use `http://host.docker.internal:<port>/v1`. The OpenAI-compatible adapter uses plain `POST /chat/completions` with function tools, so the model must support tool calling.

## Local development

Requirements: Go 1.27+ (CGO, for DuckDB), Python 3.11+, Node 20+.

```bash
export STL_DATA_DIR=../stl-hackathon-2026-grid-starter
make pipeline     # ingest -> fights -> train -> score   (writes .cache/fws.duckdb, training/model.json)
make web          # build the React app
make serve        # http://localhost:8080  (UI, /api, /mcp)
make dev          # API on :8080 + Vite dev server on :5173
make test         # Go tests (data-backed tests skip without the cache)
make gate1        # print 30 random teamfights to hand-check (stays in your terminal)
```

### MCP

- **stdio**: `./bin/mcp` (see `.mcp.json`; works in Claude Code, Junie and JetBrains Air).
- **Streamable HTTP**: `http://localhost:8080/mcp` while `make serve` is running.

## Architecture

```
GRID .jsonl.zst ─► cmd/ingest ─► DuckDB (.cache/fws.duckdb) ─► cmd/fights ─► fights, features, tags
                   (state replay,     series, games, roster,      │                 │
                    rollbacks)        draft, snapshots, kills,    │      training/train.py (PyCharm)
                                      objectives, npc_events      │          └─► model.json
                                                                  └─► fight_scores ◄─┘
internal/query ─┬─► REST API (cmd/api) ─► React app (web/)
                ├─► MCP server (cmd/mcp, /mcp)
                └─► coach agent (internal/agent: Claude or OpenAI-compatible adapter + the MCP tools)
```

| Path | What |
|---|---|
| `internal/grid` | zstd streaming, per-game state replay, rollbacks (`series-!started-game`, draft undo), meta CSVs |
| `internal/store` | DuckDB schema, bulk appenders, the `team_fights` view |
| `internal/fights` | fight detector, zones, pre-fight features, loss tags |
| `internal/model` | `model.json` scorer with per-feature contributions |
| `internal/query` | every query used by the API, MCP and agent |
| `internal/mcpserver` | tool registry + MCP server (official Go SDK) |
| `internal/agent` | coach agent loop + LLM adapters (Anthropic SDK, OpenAI-compatible HTTP) |
| `training/` | model fitting, calibration, export |
| `web/` | React + TypeScript + Vite, hand-drawn SVG schematic map |

Details: [docs/methodology.md](docs/methodology.md). AI/JetBrains workflow log: [docs/ai-workflow.md](docs/ai-workflow.md).

## Data license

The GRID data is licensed only for this hackathon. This repo never contains it:

- the data clone lives next to the repo and is read through `STL_DATA_DIR`;
- `.gitignore` covers `*.zst`, `*.jsonl`, `*.duckdb`, `*.parquet`, `.cache/`, derived CSVs, `training/model.json` and the clone folder;
- `scripts/check-no-data.sh` runs as a pre-commit hook (`ln -sf ../../scripts/check-no-data.sh .git/hooks/pre-commit`);
- only aggregate numbers and charts are committed.

The trained `training/model.json` and the fight database are derived from the data and must not be used after the hackathon.

## License

MIT (code only). See [LICENSE](LICENSE).
