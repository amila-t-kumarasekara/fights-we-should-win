# Fights We Should Win

**Category 2 · League of Legends coaching and draft preparation**

## Should Cloud9 spend a ban on Lucian?

In the last four Game 1s against Cloud9 Kia in the available data, LYON opened Lucian and Milio all three times Lucian was available. In the one game Cloud9 banned Lucian, LYON opened Yunara and Lulu. Four games give the staff two openings to rehearse. They leave the value of that ban an open question.

Our historical challenge puts a coach back before the latest meeting. Call the opening pair based on earlier meetings, reveal the actual draft and follow the game into its fights. LYON picked Lucian and Milio, but Cloud9 won all five detected teamfights in that game. A predictable opener can still be one you’re happy to face.

## What the coach takes into practice

- **Scout the opponent.** Filter by patch, series, game number, side, first pick and champion availability. Compare open and banned responses with uncertainty intervals. Check early jungle paths, first dragon setups and fight zones. Each suggestion shows sample sizes and links to examples when available.
- **Draft the series.** Play out 20 turns per game. Set first pick independently of map side. Try responses manually or fill from role and team history. Check comfort warnings on unfamiliar picks. By Game 5, forty earlier picks are unavailable to both teams.
- **Review the evidence.** In 322 decided teamfights in 2026, Cloud9 Kia lost 22 of the 145 fights where our retrospective model gave them at least a 65% chance. Review signals flag 18 of those losses. Watch the replay, inspect the model contributions and try different numbers of nearby players, available ultimates or gold.
- **Bring a playbook.** Save the evidence, add coaching notes at exact replay times, exchange review files with teammates and export the draft and drills to PDF. The browser keeps a separate plan for each matchup.

## Method

Go reconstructs match state from 745 GRID series. DuckDB stores draft actions, rosters and 9,029 detected teamfights in 1,697 valid games. Scouting counts games separately from fights. The historical exercise excludes the selected series and all later series from its evidence.

The fight detector clusters kills by time and distance and credits nearby objectives. We evaluated logistic regression using series-grouped splits. Held-out log loss was 0.5179 against 0.5444 for gold alone. On 1,753 later fights, log loss was 0.5270 against 0.5481 for gold alone. The model uses the observed first death to locate the fight. Its score and hypothetical scenarios help identify moments worth reviewing. They cannot establish the cause of a result. See the [methodology](methodology.md) for definitions, evaluation and limitations.

## Draft validation and coaching evidence

In a [forward replay](draft-validation.md) of 377 games, the four suggestions included the next pick 32.4% of the time and the next ban 38.6% of the time. Recent popularity alone scored 22.9% and 35.8%. For Cloud9 bans, the planner scored 27.8% against 28.6%. We removed the draft win estimate because it did not reliably improve on map side alone. The shortlist helps staff choose lines to rehearse. Its agreement with past actions cannot establish better decisions.

The [offline study](coach-study.md) compares a game log and the app’s scouting cards under matched conditions. We have no verified participant results or endorsements.

## JetBrains tooling

We used IntelliJ IDEA 2026.3.1 to format the new TypeScript and React code and inspect the frontend with a shared [inspection profile](../.idea/inspectionProfiles/MatchPrep.xml). The inspection identified an implicit React namespace, an unhandled promise and redundant regular expression escapes. We fixed those findings and repeated the inspection. Our [JetBrains case study](../AI_SHOWCASE.md) shows how we tested and rejected a separate simplification that allowed the text “false” to count as consent. It includes the original inspection XML, the failing test and a reproducible second scan.

## Running the project

The [README](../README.md) includes a Docker practice build with fictional teams and a separate local build using a judge’s authorized GRID clone. The local question router looks up counts and replay citations without an API key. The practice build uses fictional data. The local build also exposes eight coaching tools through MCP and an optional Claude integration.

Match data provided by GRID. League of Legends is a trademark of Riot Games, Inc. This project is not endorsed by Riot Games. Code is licensed under MIT.
