# From scouting to match day

Build one workflow across the existing Go query layer, DuckDB and React app. Each stage has a check before moving on. Keep the current team dashboard, replays, MCP and optional coach available. No cloud credentials should be needed for any new screen.

1. **Scouting and synergy**. Read actual pick order separately from map side. Apply team, opponent, date, last series, game, patch, pick order and ban filters before reporting first picks, pairs, fallback choices and player pair results. Use distinct games for draft counts and separate win/loss/even counts for fights. Check filters against the local cache and synthetic cases.
2. **Evidence and historical challenge**. Generate three coaching suggestions from observed patterns with denominators and replay links. Hide a chosen head-to-head game on the server, excluding its whole series and all later series from scouting. Require a coach choice before revealing the opening and comparing outcomes. Test sparse samples, date boundaries and reveal.
3. **Fearless practice**. Implement 20 actions per game, independent first pick and map side, shared champion lockouts for previous picks only, undo and five games of planning. Offer history-based options and allow manual overrides. Test pick order, duplicates, side changes, ban release and Game 5.
4. **Fight review**. Add transparent position, carry and objective tags. Run hypothetical proximity, ult and gold adjustments through the fitted model, including interaction terms. Label retrospective inputs and uncertainty. Rebuild the cache separately and compare tag coverage and scores.
5. **Playbook**. Save draft plans, advice and timestamped replay notes per matchup on this browser. Restore plans, jump to annotations and provide print / Save as PDF. Exercise persistence and removal.
6. **Judge experience**. Supply a separate synthetic demo with no licensed inputs or external AI calls. Check the local build, container, and JetBrains tooling. Update the pitch, demo script, methods and submission checklist with verified facts only.
7. **Release checks**. Run unit, integration, build and browser checks. Inspect layouts, empty states and print. Fix regressions and repeat affected tests. Audit staged paths and commit locally. Public hosting, account actions and submission remain separate from local development.

## Success case

Choose Cloud9 and LYON, compare leaving Lucian open against banning him, then use only earlier meetings to rehearse the next Game 1. Reveal the actual opener, watch a cited fight, adjust its setup and pin a coaching note. Draft a series, reopen it and print a brief. Reproduce the workflow with fictional teams on a clean install.

## Verification record · 24 December 2026

| Steps | Checks completed |
|---|---|
| 1–2 | Generated games and licensed-cache tests for game counts, side, order, availability, sparse samples and the chronological cutoff. Replayed the Cloud9–LYON reveal in the browser. |
| 3 | Played through Game 5 in the browser. Automated turn, duplicate, lockout, undo and persistence validation. |
| 4 | Rebuilt the licensed cache separately. Compared all 24,673 outcomes and verified both team perspectives. Fixed the objective-location feature and repeated series-grouped validation. |
| 5 | Saved a timestamp, reloaded and followed it. Tested PDF structure and link destinations and visually checked a two-page export with five drafts. |
| 6–7 | Ran native and Docker builds, IntelliJ formatting and inspection, Go tests and vet, TypeScript build, frontend tests, desktop and narrow-screen checks. |

External publication, live agent validation and manual fight review are tracked in the [submission checklist](submission-checklist.md).
