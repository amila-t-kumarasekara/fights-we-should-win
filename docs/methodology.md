# Methodology

## Data

GRID League of Legends series feeds (LCS, LCK, LEC, LTA North/South/Cross-Conference; 2025–2026): 745 series, 1,741 games.

`cmd/ingest` streams each `.jsonl.zst` once (one goroutine per file) and replays series state:

- Partial `seriesState` objects are merged by ID into a per-game state (players, teams, NPCs, structures, draft).
- Game time comes from `clock.currentSeconds`, with sub-second precision from `occurredAt` since the clock value last changed; it falls back to `occurredAt − startedAt`.
- Rollbacks: games undone by `series-!started-game` are dropped; `team-!picked/banned-character` removes the draft action; `player-!killed-player` removes the kill.
- Kill assists come from `killAssistsGiven` in the kill's `seriesStateDelta`.
- Per-player snapshots (position, net worth, health, alive, level, last ultimate cast) are written whenever an event touches the player, de-duplicated to at most one per second unless something material changes.
- Validation: the replayed winner of every valid game matches `meta/games.csv` (1697/1697).

### What the feed does not give us

- **Positions only at events.** There is no continuous movement; replays interpolate between event moments.
- **Ultimate readiness.** The feed reports `ready: false` when an ability is cast but never reports it coming back. We estimate: ready if level ≥ 6 and the last `*-r` cast was at least 120/100/80 s ago (rank 1/2/3 by level 6/11/16).
- **Level** is `1 + increaseLevel.completionCount`.

## Fight detection

1. Kills are sorted by time. A kill joins the nearest open fight if it is within **15 s** of that fight's last kill and within **2,500 units** of its centroid (mean victim position); otherwise it starts a new fight.
2. Participants: killers, assisters and victims, plus any player with a position (≤ **10 s** old) within 2,500 units of the centroid during the fight.
3. **Teamfight** = 3+ kills, or 2 kills with 3+ participants per side. Others are `skirmish` (2 kills) or `pick` (1 kill) and are stored but not modelled.
4. Zone from the centroid using our own schematic polygons: dragon pit, Baron pit, top/bot river, four jungle quadrants, top/mid/bot lane, bases.
5. **Outcome**: each side scores its kills plus **1.5** per objective type (drake, elder, baron, herald, grubs, atakhan, tower, inhibitor, nexus) taken between the first kill and 30 s after the last, within 3,000 units. Higher score wins; ties are `even` and excluded from training and FPAE.

Result: 25,304 kill clusters, 9,252 teamfights (1,074 even).

## Pre-fight features (blue's point of view, 5 s before the first kill)

| Feature | Definition |
|---|---|
| `nw_diff_k`, `nw_ratio` | team net-worth difference (k gold) and as a share of total |
| `level_diff` | average level difference |
| `alive_diff` | players alive |
| `near_diff` | players alive within 2,500 units of the centroid at the first kill |
| `ult_diff` | ultimates ready (estimated) among living players |
| `hp_diff` | mean health % of players near the fight |
| `game_minute` | game time |
| `drake_diff`, `soul_point_*` | dragons taken; on 3 dragons |
| `towers_diff` | towers taken |
| `obj_drake_up`, `obj_baron_up` | an epic objective alive within 3,000 units |
| `zone_blue_half`, `zone_pit` | map context |

## Model

L2-regularized logistic regression on standardized features (scikit-learn), `C` chosen by 5-fold group CV on log loss. Trained on 8,178 decided teamfights. Evaluated two ways, both split by series so no series is in train and test:

| | Log loss | Brier | AUC | Max calibration gap |
|---|---|---|---|---|
| Full model, out-of-fold (5 folds) | 0.505 | 0.167 | 0.832 | 2.0 pts |
| Gold only, out-of-fold | 0.545 | 0.184 | 0.795 | 3.6 pts |
| Full model, single 20% held-out split | 0.515 | 0.171 | 0.827 | 6.7 pts |
| Gold only, single held-out split | 0.563 | 0.191 | 0.781 | 7.8 pts |

Gate 2 (beat gold-only on held-out log loss; calibration within ±5 points per bin) passes on the out-of-fold evaluation. The single 20% split shows a shifted base rate (test blue fight-win rate lower than train), which is why its bins sit systematically low; the 5-fold read uses every series.

The exported `model.json` holds the scaler and coefficients; Go scores fights with no Python at serve time and splits each prediction into per-feature log-odds contributions, which the replay screen shows as "why the model favored this team".

Strongest weights (standardized): average level lead, net-worth lead, fight on blue's half (negative: fighting on your own half often means defending), dragons, players at the fight.

## Team metrics

- **Should-win fight**: the team's pre-fight p(win) ≥ 0.65 and it lost the fight.
- **FPAE** = Σ (won − p(win)) over decided teamfights. Positive: the team wins more fights than its setups predict.
- League baselines use both sides of every fight in the same league and scope.

## Loss tags (rule-based, auditable)

| Tag | Rule |
|---|---|
| Outnumbered start | fewer players near the fight than the enemy at the first kill |
| Late arrival | a teammate joined more than 5 s after the first kill |
| Carry caught first | the team's highest net-worth living player was the fight's first death |
| Ultimates down | 2+ fewer ultimates ready |
| Fought off objective | ahead by 1,500+ gold with no epic objective alive within 3,000 units |
| Overextended | ahead by 1,500+ gold and the team's mean pre-fight position is at least 3,600 units (x + y) past the river toward the enemy base, about halfway to it |
| Objective given up | the enemy took an epic objective (dragon, elder, baron, herald, Atakhan) anywhere on the map during the fight or within 60 s after it |
| Picked before the fight | only with *Outnumbered start*: a teammate died in the 20 s before the first kill and was still dead when it started. It explains the outnumbered start rather than adding a new cause |

Tags are not model inputs; changing them does not require retraining. Coverage (the share of should-win losses with at least one tag, across all teams) is shown on the *How it works* page so new tags are judged league-wide, not on one team.

## Known limits

- Fight boundaries come from kills only; a fight with no kills is invisible, and a disengage after one kill becomes a pick.
- Ultimate readiness and health are estimates from the feed as described above.
- The "near" count uses positions at the first kill, so it describes who showed up, not who was rotating.
- Thresholds are starting values; Gate 1 (`make gate1`, 30 fights hand-checked against VODs) is the check on boundaries and winners.
