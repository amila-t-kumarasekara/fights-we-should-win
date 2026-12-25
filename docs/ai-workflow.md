# AI workflow log

A dated log of which agent or JetBrains tool did what, what it got right, and what was fixed. Feeds the bonus-prize write-up and the "which JetBrains tools did what" part of the submission.

## 2026-12-07 — Claude Code (Claude Opus 5.5): end-to-end build from the plan

**Task:** implement the architecture plan in one pass: ingest, fight engine, model, API, MCP server, coach agent, web app, Docker build.

**What it did**
- Inspected the GRID schema on one Cloud9 Kia series before writing code (kill events carry all ten players' positions and net worth; abilities only ever report `ready: false`; level comes from `increaseLevel`).
- Wrote `internal/grid` (typed partial-state merge, rollbacks, draft undo) and `cmd/ingest`; full pack in ~17 s, 1697/1697 winners matched `meta/games.csv`.
- Wrote the detector, features, tags and `cmd/fights`; checked Cloud9 Kia 2026 against the plan's prototype (22 fights lost with a 1.5k+ lead vs the prototype's 23).
- Wrote `training/train.py`; first read used a single 20% split and failed the calibration gate (6.7 pts). Added 5-fold out-of-fold evaluation by series: 2.0 pts, gate passes. Both are reported.
- Wrote the shared query layer with a data-backed test, the MCP server with an in-memory MCP client test of all six tools, and the coach agent.
- Built the React app and checked every screen in Chrome.

**What was fixed during review**
- Team baseline league was picked alphabetically, so Cloud9's league baseline came out empty; now the league with the most fights in scope.
- Zoomed replay drew the nested map SVG at the wrong scale; the map now has explicit dimensions.
- Fan mode showed the model's p(win) before the guess; it is hidden until the reveal.

**Not yet verified:** the coach agent against the live Claude API (no key on the build machine); Gate 1 hand check of 30 fights; clean-clone `docker compose up`.

## 2026-12-07 — Claude Code: LLM provider adapter for the coach agent

**Task:** make the coach agent work with either Anthropic or any OpenAI-compatible model.

**What it did:** split `internal/agent` into a provider-neutral tool loop (`agent.go`) and adapters behind a `Provider`/`Session` interface (`provider.go`): `anthropic.go` (official SDK; keeps the native transcript so thinking blocks round-trip) and `openai.go` (plain `POST /chat/completions` with function tools, so OpenAI, OpenRouter, vLLM, Ollama and LM Studio all work). Config from `FWS_LLM_PROVIDER/MODEL/BASE_URL/API_KEY`, auto-detected from keys. `/api/meta` and the chat page show the active provider and model.

**Verified:** config resolution tests; a full tool loop against a fake OpenAI-compatible server (tool call → tool result message with `tool_call_id` → cited answer); endpoint errors surface to the UI. Not yet run against a live model of either provider.

## 2026-12-07 — Claude Code: new loss tags, tag coverage, printable report, agent data notice

**Task:** the "must add" items from the New Features Plan.

**What it did**
- Measured the data before choosing rules: favored teams that fight deep in enemy territory lose *less* often (10% vs 17%), so "overextended" also requires a 1,500+ gold lead and is scoped narrowly (mean pre-fight position about halfway from the river to the enemy base).
- Added three tags to `internal/fights`: *Overextended*, *Objective given up* (enemy epic objective during the fight or within 60 s after it), and *Picked before the fight* (only alongside *Outnumbered start*, as its explanation). Unit tests for each.
- Added league-wide tag coverage (`query.TagCoverage`, shown on the How it works page). Should-win lost teamfights with at least one tag: 600 → 764 of 961 (62% → 79.5%). Cloud9 2026: 19 → 22 of 24. Tags are not model inputs, so no retraining.
- Print styles for the opponent report (A4 landscape, light colors, no controls, grids kept side by side); data notice on the coach screen and README.

**Not yet verified:** the printed report in a browser's print preview.

## Template for later entries

```
## YYYY-MM-DD — <tool / agent> (<IDE>)
**Task:**
**What it got right:**
**What I fixed:**
```

Planned JetBrains entries: GoLand (debugger on state replay, profiler on ingest), PyCharm (calibration notebook), WebStorm (UI), DataGrip (DuckDB exploration of `team_fights`), Air (parallel agents: MCP tools vs UI screens), Junie (see `.junie/guidelines.md`).
