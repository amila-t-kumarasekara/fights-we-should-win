# AI workflow log

A dated log of which AI agent did what, what it got right, and what had to be fixed. It feeds the "which JetBrains tools did what" part of the submission and the AI-workflow bonus write-up. Add an entry per working session, including sessions in GoLand, PyCharm, WebStorm, DataGrip, Junie or Air.

Verify the data-handling settings of any external provider before using licensed inputs. Local tests here do not verify account-level retention settings.

---

## 2026-12-06 · Claude Code (Claude Opus 5.5, terminal agent): first end-to-end build

**Task.** Implement the architecture and implementation plan: ingest → fights → model → API/MCP/agent → web app, using the local data clone.

**What the agent did**
- Read the starter repo's `AGENTS.md`/`README.md` rules first, then inspected one Cloud9 Kia feed to confirm the schema before writing code. It found that every event's partial state carries all ten players' positions and net worth, which made per-second snapshots possible (the plan assumed positions only at kills).
- Wrote the Go replay, fight detector, DuckDB store, scorer, query layer, REST API, MCP server (official Go SDK, stdio and HTTP), and the coach agent (Claude via the Anthropic Go SDK, manual tool-use loop over the same tool registry as MCP).
- Wrote `training/train.py` (series-grouped split, gold-only baseline, 5-fold out-of-fold calibration, `model.json` export) and the React app.
- Added tests: unit tests on synthetic games (no data needed) and integration tests for the REST routes, MCP round trip and all tools against the local cache.

**Caught and fixed during the session**
- **Target leakage:** the first model's "depth" feature used the kill centroid, which drifts toward the loser's base. It was the #3 feature. Moved it to pre-fight positions; the coefficient fell from +0.68 to +0.01.
- **Misleading health feature:** health correlated negatively with winning because it refreshes on respawn. Kept it as context and left it out of the model.
- DuckDB `USING SAMPLE` sampled before the `WHERE` filter, so the fan-mode endpoint sometimes found nothing. Replaced with `ORDER BY random()`.

**Checkpoints reached:** full-pack ingest about 4 s; 0 winner mismatches against `meta/games.csv`; Gate 2 passes (beats gold-only, max calibration gap 3.7 points); `go test ./...` green.

**Still for a human:** the Gate 1 hand check (`make gate1`), checking the UI in a browser, testing the agent with an API key, a clean-clone Docker test (Gate 3), and confirming in Discord whether a hosted demo is allowed.

## 2026-12-24 · Match preparation and IntelliJ IDEA

**Task.** Turn fight review into a workflow a coach can use before Game 1 and throughout a Fearless series. Codex worked through the [seven-step plan](implementation-plan.md) in the existing Go and React project.

**What worked.** Keeping the analysis in the Go query layer let the web app, MCP and optional coach share the same draft counts. A separate generator made the exercise repeatable without the licensed clone. Tests can now create fictional meetings, hide one, enforce a time cutoff, then check the result after reveal.

**How IntelliJ IDEA helped.** We ran the IntelliJ IDEA 2026.3.1 command-line formatter on seven new frontend files and its inspection runner with [MatchPrep.xml](../.idea/inspectionProfiles/MatchPrep.xml) on a source-only copy of the frontend. The findings prompted an explicit React type import, a fix to promise handling, simpler regular expressions and better error handling for the scenario request. We repeated the inspection and checked those fixes. Dynamic hash links and some style and symbol warnings still needed manual review. The app and its tests were run separately from IDE inspection.

**What needed correction.** A browser check caught UTC dates changing between the challenge and replay, and opponent context being lost in navigation. Rendering the full five-game PDF exposed a missing arrow glyph. A new regression test then reproduced a more consequential problem in our original model. Moving only the last kill changed an earlier objective-proximity feature. We switched to the opening positions, reran the test and refit the model in an isolated cache. All 24,673 fight outcomes stayed the same. One more Cloud9 fight crossed the 65% threshold. Held-out log loss was 0.5179, with a maximum out-of-fold calibration gap of 2.85 percentage points.

**Boundaries.** The historical exercise limits scouting evidence by date. The model is retrospective. Live paid agent use, data-sharing permissions and public submission are separate from the local checks.

## 2026-12-25 · Test the recommendation, then test the handoff

A five-game regression test passed while the real browser still suggested Jhin in jungle. The original implementation assumed roster order indicated role. We compared role counts across histories and found that roster order varied. The revised ingest uses early lane occupancy and relative gold to infer roles. A shuffled-roster test checks that the same ten roster slots can produce different assignments and that missing observations remain unassigned.

The automated [Chromium check](../scripts/browser_check.py) covers role coverage, saved drafts, citations, the replay scenario, review file handling, PDF download and narrow screens. In the real-data walkthrough, selecting Lucian initially excluded banned games from the accompanying advice. The comparison was correct but the text conflicted with it. Keeping the other filters and relaxing just that champion condition fixed the contradiction. A fixture test checks the exact alternate opener.

### IntelliJ IDEA inspection

Using IntelliJ IDEA 2026.3.1, the MatchPrep profile reported `ExceptionCaughtLocallyJS` on the review import in `Playbook.tsx`. Line 88 threw an error inside a block that immediately caught it. Moving the size check before parsing made the limit explicit.

```diff
- if(file.size>1_000_000)throw Error("Review must be under 1 MB.");
+ if(file.size>1_000_000){notify("Review must be under 1 MB.");return}
```

A repeat inspection on the frontend source copy produced zero findings in that check. Other inspection categories covered hash anchors, CSS selectors, global symbols and package installation in the source-only copy. We exercised navigation and both valid and oversized imports in Chromium. The [validation protocol](validation.md) records the remaining human checks.

## 2026-12-25 · Testing recommendations and study consent

Codex used the [evidence plan](evidence-plan.md) to evaluate the planner before every eligible turn. A regression test showed the advice could choose one arbitrary fallback from three equally common responses. The corrected advice displays the tie. A local Chromium check confirmed that opening pairs tied in the last ten head-to-head Game 1s with Lucian banned. Filtering to four meetings left one observed response.

The [IntelliJ walkthrough](../AI_SHOWCASE.md) covers a separate guard on imported study files. We ran the formatter with the default scheme and the shared inspection profile on source copies. A test in an isolated variant demonstrated why the suggested simplification would change behavior on malformed JSON. The standalone study and the practice app then passed their browser checks. No participant data was collected.

## Earlier fight engine (December 7 build)

These results use the original detector and model. The current engine uses different features and thresholds. See [the current methodology](methodology.md).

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
