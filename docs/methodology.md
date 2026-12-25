# Methodology

*Fights We Should Win* scores the setup around a fight’s first death for retrospective review. The fitted model uses the hackathon pack of 745 League of Legends series and 1,697 valid games. Practice mode uses separate fictional inputs and hand-set weights.

## 1. Replaying the feeds

Each series file is streamed once with `klauspost/compress/zstd` (a worker per file; the full pack ingests in about 4 seconds on a laptop). For every event we merge the partial `seriesState` into a live copy of the game:

- **Every** event's partial state carries all ten players' `position` and `netWorth`, so positions are much denser than kills alone: roughly one sample per second during fights.
- `alive`, `currentHealth`/`maxHealth`, ultimate `ready` flags (`*-r` abilities) and level (`increaseLevel` completions) are merged when present; full states (frequent in LoL, e.g. on NPC respawn clocks) refresh everything.
- The state is snapshotted once per game second. Kills (`player-killed-player`, plus executes via `team-killed-player`), assisters (players whose `killAssistsGiven` changed in the event's delta) and objectives (`player/team-completed-slay*`, `destroyTower`, `destroyFortifier`) are recorded with game time from `clock.currentSeconds`.
- Only games present in `meta/games.csv` with `session_valid = true` are kept, which drops rolled-back and invalid sessions. **Feed winners match `meta/games.csv` for 100% of kept games.**

## 2. Fight detection

| Rule | Value |
|---|---|
| A kill joins an open fight if within | 15 s of its last kill **and** 2,500 units of its centroid |
| Participants | killers, assisters, victims, plus anyone alive within 2,500 units during the fight |
| Teamfight | 3+ kills, or 2+ kills with 3+ participants per side |
| Outcome | Kills plus 1.5 per distinct objective type per team within 3,000 units from the first kill through 30 s after the last. Excludes the nexus and events without positions. Ties are `even`. |

Result: 24,673 fights: 9,029 teamfights, 1,096 skirmishes, 14,548 picks. Teamfights average 3.4 kills, 9.1 participants and 9 s from first to last kill.

`make gate1` draws 30 random teamfights into a checklist with replay links for the Gate 1 hand check (27/30 to pass).

## 3. Setup features

The model takes blue minus red for team differences. Let T be the first kill.

| Input | How it is measured |
|---|---|
| Gold lead (thousands), average level lead and ready ultimates | Economic snapshot at T−5 s. Ultimates count living players. |
| Alive players and players nearby | Snapshot at T−1 s. Nearby means alive and within 3,000 units of the first victim’s death location. |
| Game minute and gold × minute | Time of the first kill and an interaction term that lets gold have a different weight later. |
| Zone group | Location of the first death. |
| Depth and proximity to a live objective | Mean position of nearby living players at T−5 s, with the first death location as fallback. |
| Dragons, soul point, Baron and Elder buffs, towers | Objective events before T. |

**Why the timestamp matters.** The center of all kills can drift toward the losing team’s base as players retreat. Earlier versions used that center for depth and then still used it for objective proximity. The current inputs exclude it. A regression test moves a later death across the objective boundary and checks that all setup features stay identical. The replay, zone summaries, outcome and post-fight tags can still use the full fight.

The location of the first death is only known after the fact. The model supports review, and its estimates should not be used as live forecasts. Health is displayed for context. It refreshes inconsistently and adding it had negligible impact on held-out log loss.

## 4. Win model

L2-regularized logistic regression (C = 0.5) on standardized features, trained on 8,551 decided teamfights and skirmishes from 728 series. Validation always splits **by series**, so no series appears in both train and test.

| | Log loss | Brier | AUC |
|---|---|---|---|
| Gold lead only (20% of series held out) | 0.5444 | 0.1831 | 0.7967 |
| **Full model** (same hold-out) | **0.5179** | **0.1712** | **0.8237** |
| Full model, 5-fold out-of-fold (all 8,551) | 0.5186 | 0.1727 | 0.8213 |

**Calibration** (5-fold out-of-fold, bins of 676–1,168 fights): the largest gap between predicted and observed win rate is **2.85 percentage points**, inside the ±5 point Gate 2 target. The app shows the out-of-fold curve. `docs/img/calibration.png` shows the separate held-out comparison.

Strongest standardized coefficients: gold lead (+1.09), level lead (+0.65), gold lead × minute (−0.57), players at the fight (+0.37), dragon lead (+0.24), Elder buff (+0.17).

The Go scorer reads `model/model.json` (means, scales, coefficients) and splits each prediction into per-feature log-odds contributions relative to an average fight; those are the bars on the replay screen.

## 5. Should-win fights, FPAE and loss tags

- **Should-win fight:** the team's retrospective win estimate was ≥ 0.65 and it lost. League-wide in LCS 2026, favored teams lose 17% of those fights.
- **FPAE** (fight performance above expected) = Σ (won − p(win)) over a team's decided teamfights. It is ~0 for the league by construction, and positive for teams that win more fights than their setups predict.
- **Loss tags** are rules, so a coach can audit them:
  - *Outnumbered start*: fewer players near the first kill than the enemy.
  - *Late arrival*: a teammate first came within range more than 5 s after the first kill.
  - *Carry caught first*: the team's highest net-worth living player at T−5 s was the fight's first death.
  - *Ultimates down*: 2+ fewer ultimates ready than the enemy.
  - *Fought off objective*: more than 1k gold ahead, a major objective alive, and the fight more than 3,000 units from it.
  - *Isolated carry* requires the same carry to die within five seconds of T. At T−5 s, at least one teammate must be alive, all their positions known and none within 1,400 units.
  - *Two early deaths* requires both opening victims to be on this team, at most five seconds apart.
  - *Inside enemy base* uses the zone at the center of the fight’s deaths.
  - *Objective conceded* means the opponent gained an objective counted in this fight’s score.

  - *Picked before the fight* requires a numbers disadvantage and a death on that side in the previous 20 seconds without evidence of a respawn before the fight.
  - *Overextended* flags a team leading by more than 1,500 gold with its living participants averaging at least 3,600 map units beyond the diagonal midpoint on the sum of the two axes.
  - *Epic objective given up* marks an enemy dragon, Elder, Baron, Herald or Atakhan during the fight or in the following 60 seconds, including cross-map trades. It does not affect fight scoring.

A team can have multiple tags, including on wins. These are observations to check on film. In Cloud9 Kia’s 2026 sample, 18 of 22 favored losses have at least one tag. Four are unclassified. Across all teams, 735 of 869 favored losses carry at least one tag.

**What if.** Each slider change starts from the recorded features and recomputes the fitted score, including gold × minute and the red-side sign. The gold slider adjusts the team difference. Nearby players and ultimates set counts for the selected side. All other inputs stay fixed. These changes measure model sensitivity and cannot establish that changing a play would cause a win. The app scores with the final refit on all eligible fights. The metrics above evaluate separate series-grouped splits.

## 6. Draft scouting and rehearsal

The API selects the latest N eligible series for the rival, optionally restricting them to meetings against the selected team. It filters by game number, patch, actual first selection, map side and champion status. A draft needs five observed rival picks. An open champion is unbanned by both sides and was never picked earlier in the series. A ban against the rival comes from the other team.

Draft actions, rosters and teamfights are loaded separately. An opener preserves order. Champion and player pairs are unordered. Each game contributes once to a given pattern, while fight outcomes count wins, losses and even results separately. Player pairs describe shared rosters. They do not measure joint participation or individual impact. Zone counts use only the fights in that zone. Samples under five games are flagged. Advice uses observed openers, bans and the busiest fight zone, with replay examples where available.

The historical challenge defaults to the three previous head-to-head Game 1s. The server excludes the selected series and every series at or after its scheduled start. The first response lists dates and identifiers. The user calls an opener before the app requests the reveal. This is a rehearsal exercise. The champion list spans the full pack and the fight model uses the full training sample.

The best-of-five planner follows [Riot’s Fearless rules](https://lolesports.com/en-AU/news/fst-2025-primer) for shared champion lockouts. Each game has 20 turns. Picks stay unavailable to both teams and bans expire. Map side and first pick can be set independently. The selectable pool contains champions observed in the loaded drafts. Automatic fill combines all observed field, team and game-number starts. Team history receives double weight in a sum of log counts. Bans also use the acting team's ban history. The planner searches feasible flex assignments and checks that distinct champions remain for both teams’ missing roles. It stops if it cannot support another choice. A role needs at least 20% of the champion's starts. Fewer than three team starts triggers a comfort warning.

Roster order varies by match. Every five seconds between 1:45 and 7:00 we score each player's early lane and jungle presence. From 4:00, lower relative net worth provides additional support evidence. We maximize the sum across the 120 possible assignments, excluding sides with fewer than 20 usable samples. Lane swaps, roaming and substitutions can still mislead the heuristic. The practice fixtures assign roles explicitly. The ranker also adds four times the natural log of one plus the field count for this action over the last 100 games. [Historical replay](draft-validation.md) measured agreement before each turn. We removed the draft win estimate after its log-loss difference against map side alone proved inconclusive. The displayed benchmark uses a fixed evaluation period. It is independent of selected filters. Check patch availability, player comfort and champion interactions manually.

Jungle routes connect the inferred jungler’s observed positions at two, three and four minutes. The lines interpolate gaps. First dragon setup counts games with three or more living teammates within 3,000 units of the dragon pit 30 seconds before the take. We exclude missing snapshots and samples more than eight seconds old. Each metric has its own denominator. The comparison panel uses 95% Wilson intervals for each leading pair within its own games. These descriptive intervals do not control for repeated opponents, patches or selection of the most frequent pair.

The local coach uses a small multinomial Naive Bayes classifier over five topic vocabularies. It routes questions to structured queries and formats the resulting counts and links. Unrecognized topics can return a scope reminder. It cannot answer arbitrary tactical questions or measure causal effects.

## 7. Forward evaluation and boundary checks

For the forward test, group decided teamfights by scheduled series start. Train a separate scaler and logistic regression on the earlier 582 series. Test both models on 1,753 fights from the following 146 series starting 2 February 2026 UTC. Simultaneous starts stay together. The full model achieved 0.5270 log loss, 0.1761 Brier score and 0.8124 AUC. Gold alone achieved 0.5481, 0.1859 and 0.7879. The shipped review coefficients use all eligible fights. No claim about pre-engagement forecasts follows from this evaluation.

An internal event-timeline pass on 30 sampled fights found consistent score arithmetic. Six had nearby deaths outside the cluster that merit a second look. A replay now flags deaths within 4,000 units and a 20-second margin around the cluster. The review protocol in [validation.md](validation.md) separates this diagnostic from independent human review.

## 8. Limits

- Positions exist only at GRID event moments; replays interpolate linearly between samples.
- "Players at the fight" is measured just before the first kill. It captures who showed up, which is partly decided during the engage, so it is not purely pre-fight.
- Fight boundaries are heuristics. The thresholds are starting values, and Gate 1 checks them against hand-reviewed fights.
- Objectives taken by minions (`team-completed-*`) have no position and don't count toward fight outcomes.
- The model is fitted across all regions. Different leagues may value the same lead differently.
