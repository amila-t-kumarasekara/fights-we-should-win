# Fights We Should Win

**Prepare a League of Legends series from draft to teamfight.** Choose a rival, call their opening pair using only earlier meetings, rehearse a best of five, then pin evidence from replays to a printable playbook.

Built for [Sky’s the Limit · Cloud9 × JetBrains](https://cloud9.devpost.com/), Category 2, League of Legends.

**[Launch the practice league](https://amila-t-kumarasekara.github.io/fights-we-should-win/#/challenge/Boreal)** · [JetBrains workflow](AI_SHOWCASE.md) · [Draft evaluation](docs/draft-validation.md)

## Try the practice build

No match files or API keys are needed. This build generates 40 fictional games between Atlas and Boreal. Scores use illustrative weights. The HTTP MCP endpoint and external coach are disabled.

```bash
docker build --target demo -t fws-demo .
docker run --rm -p 127.0.0.1:8081:8080 fws-demo
```

Open [Atlas vs Boreal](http://127.0.0.1:8081/#/challenge/Boreal). Pick an opener, reveal the draft and follow a fight time. Pause the replay and pin a note. Open **Fearless draft**, fill the remaining turns and choose a practice winner. Game 2 locks out all ten previous picks. Open **Playbook** to download a PDF.

For a native build, install Go 1.27.3 with cgo, a C/C++ toolchain, Make and Node 22.13+ and run `npm --prefix web ci && make demo`. Use `make test` to run Go and frontend tests after installing dependencies. Integration tests that require licensed inputs skip when those inputs are absent.

For a static practice site, run `npm --prefix web ci` and `scripts/practice-site.sh`. Serve only the generated directory with `python3 -m http.server 8081 --bind 127.0.0.1 --directory .cache/judge-site/dist`. The site uses the Go scouting logic compiled to WebAssembly, 40 generated games and a browser adapter for the other practice endpoints. It has no server-side database, credentials or external AI calls. To verify either practice build in a fresh Chromium session with Python Playwright and Chromium installed, run `python3 scripts/browser_check.py 8081`.

## Coach workflow

| Screen | What to try |
|---|---|
| Draft intelligence | Filter by opponent, recent series, game, patch, blue or red side, draft order and champion availability. Compare opening pairs with and without a ban, inspect 95% intervals, and review sampled jungle paths and first dragon setups. Save the scouting advice with its sample size. |
| Historical challenge | Choose a meeting and make a call using earlier head-to-head Game 1s. Reveal the actual choices and watch the results. |
| Coach study | Compare a filtered game log with the app’s scouting view on two fictional cases. Reviewers can preview both tasks without exporting data. |
| Fearless draft | Plan up to five games with shared pick lockouts, expiring bans, independent map side and first pick, role-aware suggestions, team comfort warnings and undo. |
| Team dashboard and should-win fights | Compare teamfight results with model estimates. Filter losses by zone, review tag or opponent. |
| Fight replay | Inspect positioning, contributions and timing. Change nearby players, ultimates or gold to see how the model responds. Pin the current timestamp. |
| Match-day playbook | Collect advice, notes and the current draft. Exchange editable reviews with teammates, preview changes, then merge notes or opt into draft replacement. Print or download an A4 PDF with links to the replays. |
| Opponent report | Compare fight locations, timing, drafts and head-to-head outcomes. |
| Ask the coach | Ask about opening picks, bans, dragon setup, fight locations or favored losses. The local classifier works without credentials and cites replays. Anthropic and OpenAI-compatible providers are optional on the local build. |
| Call the Fight | Guess the winner of an anonymised fight and watch it play out. |

### Evidence for reviewers

The [forward draft test](docs/draft-validation.md) covers 377 games. Open **Fearless draft → How often did the shortlist match?** on the authorized build for overall, Cloud9 and late-game results. The planner beat recent popularity overall. Cloud9 ban suggestions had no clear advantage.

Open [the study protocol](docs/coach-study.md) for offline use. There are no verified coach outcomes yet. The [JetBrains walkthrough](AI_SHOWCASE.md) includes the original inspection and a reproducible failed test.

One draft series and a set of notes are stored per matchup in this browser. Changing browsers, ports or devices changes the storage location. PDF replay links require access to the original app and match database. Keep real-data briefs private.

## Run with the licensed GRID pack

Rebuild caches created before the role and rotation update with `make data`. Keep the authorized data clone beside this repo. Set `STL_DATA_DIR` to use a different location.

```text
hackathon/
├── stl-hackathon-2026-grid-starter/
└── fights-we-should-win/
```

Use `docker compose up --build` to mount the clone read-only and create a separate cache. For a native build, run these commands from the project root.

```bash
make hooks
make data
make web
make run
```

Open [Cloud9 Kia vs LYON](http://127.0.0.1:8080/#/scout/54198). Try **Last 4**, **Head-to-head**, **Game 1**, **Lucian**. Compare **Unbanned & unlocked** with **Banned against rival**. The sample is small, so use it to decide which draft to rehearse.

In 2026, Cloud9 Kia had 322 decided teamfights. The model rated them at least 65% likely to win 145. They lost 22 of those, and 18 have at least one review tag. These are retrospective estimates. Location inputs include information from the fight itself.

![Holdout calibration for the fitted GRID model](docs/img/calibration.png)

Rebuild an older native cache with `make data` while the local app is stopped to include the new tags and corrected location features. To refit the model, install [uv](https://docs.astral.sh/uv/) and run `make train score`. The in-browser coach runs locally by default.

### Optional external coach

Select an authorized provider before enabling the external coach in the chat screen. You can use Anthropic with `ANTHROPIC_API_KEY`, or an OpenAI-compatible server with `FWS_LLM_PROVIDER=openai`, `FWS_LLM_MODEL`, `FWS_LLM_BASE_URL` and, when required, `FWS_LLM_API_KEY` or `OPENAI_API_KEY`. The default OpenAI endpoint is `https://api.openai.com/v1`. A local compatible server can run without a key. `FWS_AGENT=off` disables the external coach. `FWS_MODEL` refers to the fight scorer JSON file. Keep keys in your environment.

### Publishing the judge demo

The GitHub Pages branch `gh-pages` serves only the contents of `.cache/judge-site/dist/` generated by `scripts/practice-site.sh`. Run `python3 scripts/verify_practice.py` before publishing. The root HTML uses relative URLs so it works under the repository path. Test any deployed copy by setting `PRACTICE_URL` to its base URL and running `python3 scripts/browser_check.py`.

### Consolidation notes

The current engine combines the draft and replay tools with the earlier provider adapters, opponent report, league rankings and loss tags. The [earlier implementation](https://github.com/amila-t-kumarasekara/fights-we-should-win/tree/f44343e3936858204c2947b4c2889f756cc52087) used different fight definitions and a different database schema. Preserve any earlier cache before running `make data` for the new schema. Historical counts in the [original case study](AI_SHOWCASE.md) use that earlier version. The current rules flag 735 of 869 favored losses across all teams.

## MCP server

In the licensed local build the same eight tools power the in-app agent and any MCP client (JetBrains Air, Junie, Claude):

| Tool | Purpose |
|---|---|
| `list_teams` | Find team IDs by name, league, event or year |
| `find_fights` | Search fights by team, opponent, outcome, p(win), zone, minute, split, loss tag |
| `get_fight` | Full explanation of one fight |
| `team_fight_profile` | A team's fight habits and FPAE vs the league |
| `opponent_report` | Pre-match brief on an opponent |
| `scout_draft` | Filter rival drafts, opening pairs and teamfight evidence |
| `compare_teams` | Two teams side by side |
| `league_baselines` | League averages for any scope |

**stdio:** `make build`, then point your client at it:

```json
{ "mcpServers": { "fights-we-should-win": {
    "command": "/abs/path/fights-we-should-win/bin/mcp",
    "args": ["-db", "/abs/path/fights-we-should-win/.cache/fws.duckdb", "-model", "/abs/path/fights-we-should-win/model/model.json"] } } }
```

**HTTP:** while `make run` is up, use `http://127.0.0.1:8080/mcp` (streamable HTTP).

## Architecture

```
GRID .jsonl.zst ──► ingest (Go) ──► DuckDB (.cache/fws.duckdb, gitignored)
                     replay state        │
                     detect fights       ├──► train.py (Python, offline) ──► model/model.json
                     fight setup inputs  │
                     loss tags           ◄── score (Go, reads model.json)
                                         │
                              internal/query (one read layer)
                              ├── REST API (chi)  ──► React app
                              ├── MCP server (stdio + HTTP)
                              └── coach agent (provider adapters, tool use)
```

| Path | What |
|---|---|
| `internal/grid` | zstd streaming, partial-state merge, per-second player snapshots, kills, objectives |
| `internal/fights` | fight detection, outcome labels, fight setup inputs, loss tags |
| `internal/mapgeo` | schematic zones of Summoner's Rift |
| `internal/store` | DuckDB schema, appenders, `team_fights` view |
| `internal/model` | `model.json` scorer with per-feature contributions |
| `internal/query` | every metric the API, MCP and agent report |
| `internal/tools`, `internal/mcpserver`, `internal/agent` | tool registry, MCP server, coach agent |
| `training/` | `train.py` (fit, calibrate, export), `sample_fights.py` (Gate 1 checklist) |
| `web/` | React + TypeScript + Vite, hand-drawn SVG map and charts |

See the [methods and limits](docs/methodology.md), [implementation plan](docs/implementation-plan.md), [JetBrains and AI workflow](docs/ai-workflow.md), [walkthrough](docs/demo-script.md) and [submission checklist](docs/submission-checklist.md).

## Data license

The GRID data is licensed only for this hackathon. This repo contains **code, the model coefficients, and aggregate charts only**: no feeds, extracts, caches or `meta/` copies. `.gitignore`, the pre-commit hook (`make hooks`) and CI enforce this; `make check-data` verifies it.

- **Coach agent:** questions and the tool results it reads (fight rows, team and player names) are sent to the configured provider only when you opt in. Use an API organization with data retention and training turned off where available, as the data license requires for AI tools. The fictional build disables external model calls.
- **After the hackathon:** `model/model.json` is fitted on the licensed data. Like the data, it must not be used once the hackathon ends.

Match data provided by GRID. League of Legends is a trademark of Riot Games, Inc. This project is not endorsed by Riot Games. The map is our own schematic, not Riot map art.

## License

MIT, see [LICENSE](LICENSE).
