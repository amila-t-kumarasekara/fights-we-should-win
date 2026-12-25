# Can the planner anticipate a professional draft?

The first four suggestions included the next pick in **32.4%** of turns and the next ban in **38.6%**. A stronger claim about which moves would win requires evidence this benchmark cannot supply. Most actual moves fell outside the four suggestions.

## Forward replay

We used the scheduled start dates of 728 series with game records. The [evaluation plan](evidence-plan.md) reserved roughly the first 60% for history, the next 20% for selection and the final 20% for reporting. The cutoffs move to the start of their UTC day. On 370 development games, adding recent activity improved pick agreement from 31.5% to 38.2% and ban agreement from 26.9% to 38.8%. The selected score adds `4 × log(1 + count)` for the relevant action in the previous 100 field games. We froze this choice for the final period.

The final period ran from 2 February to 12 October 2026. We replayed 377 games in 147 series. Three games were excluded by the legality or completeness checks. Each eligible game has 20 actions, a valid winner, distinct champions, consistent turn order and all earlier games needed for shared locks. We check eligibility before scoring. Earlier days enter history as they become available, including earlier test days. No team, role or popularity counts from the current day enter the scoring pool. Within a series the planner sees the previous games’ locks and the current draft up to the turn. Map side and first pick are known. The ranker never gets the next choice, the current roster’s inferred roles or the game result.

The [replay](../training/replay.mjs) calls the same [recommendation function](../web/src/planner.ts) as the app. The popularity baseline uses the four most frequent currently available champions for the same action across the last 100 field games, with no role or comfort constraints. It respects bans, picks and prior locks. The old ranker omits the new recency term. Abstentions count as misses. There were none on this split. The first suggestion on its own matched 11.0% of picks and 14.0% of bans.

| Slice | Turns per action | Pick top four | Recent picks | Ban top four | Recent bans |
|---|---:|---:|---:|---:|---:|
| All | 3,770 | 32.4% | 22.9% | 38.6% | 35.8% |
| Cloud9 Kia acting | 370 | 31.1% | 22.2% | 27.8% | 28.6% |
| Games 3–5 | 1,020 | 34.5% | 25.5% | 36.2% | 33.6% |
| Game 5 | 70 | 35.7% | 31.4% | 21.4% | 28.6% |

The old ranker matched 26.0% of picks and 22.3% of bans overall. All-history popularity matched 13.6% and 14.4%. Against recent popularity the paired gain was **9.5 percentage points for picks** (95% interval +8.1 to +11.0) and **2.7 for bans** (+1.2 to +4.3). We resampled whole series with replacement 2,000 times, seed 2026, and calculated the difference in turn-weighted hit rates in each draw. These intervals do not capture future patch shifts or dependence between teams across series.

Cloud9 contributed 25 series. Its ban difference was −0.8 points (−5.7 to +4.1). Seven series reached Game 5. These slices are exploratory and both ban results favor the simple baseline. Check comfort, patch availability and intended counters in scrims. The test measures single turns following the actual history. It cannot validate a whole auto-filled draft against an opponent reacting to different choices.

## Two claims we dropped

- **Predicting an exact opening.** In 294 Game 1 team directions, an ordered pair appeared at least twice in the previous three head-to-head openers just six times. The same pair recurred once. The challenge remains a practice exercise. When several alternatives tie, the comparison and local coach disclose the tie.
- **Predicting the winner.** For 377 complete drafts the old champion-based estimate had log loss 0.68798 and Brier score 0.24742. Prior blue-side win frequency with smoothing scored 0.68925 and 0.24805. Lower is better. The paired log-loss difference interval [−0.00574, +0.00331] includes zero. We removed this percentage from draft planning. The separate retrospective teamfight model has its own [evaluation](methodology.md).

## Reproduce locally

Use Node 24 and the authorized database built by `make data`. The practice fixtures have no historical validity. Keep the database and intermediate observations local. The commands emit aggregates only.

```sh
uv run --project training python training/validate_draft.py --split development
uv run --project training python training/validate_draft.py --split test
node --test web/replay.test.mjs
```

The in-app figures describe this fixed historical evaluation, independent of the current team selection. A new data pack or ranking change needs a fresh evaluation. The current test results are known and should not be used to select the next model.
