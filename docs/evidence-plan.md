# Evidence plan

1. Freeze the split before testing. Order series by scheduled start. Use the first 60% for development, the next 20% to compare ranking methods, and the last 20% once for reporting. Keep simultaneous starts together. Freeze all history within each series. Do not use match results or inferred roles from the game being predicted.
2. Replay the real planner before each legal turn in complete, ordered Fearless drafts. Compare the first four suggestions with field popularity for that action, applying the same bans and locks. Count abstentions as misses. Report picks and bans separately, including late games. Measure change in hit rate with paired resampling of series. Evaluate the existing full-draft win estimate against a side-only baseline on log loss and Brier score. Withhold the headline probability if unreliable. A match measures historical agreement, never the causal effect of a decision.
3. Make ties and sparse evidence explicit. Test the corrections in the app. Show sample sizes and limitations with the results.
4. Run a counterbalanced timed study with matched fictional cases. Score decision correctness separately from time. Require consent and a real coach before reporting coach outcomes. Keep test automation out of results. Prepare an invitation and an offline analysis workflow.
5. Use IntelliJ IDEA on a reproducible defect in the draft workflow. Preserve the before and after, inspection or test artifacts, and a visual walkthrough. Verify the application and deliverables and commit source separately from private data.

## Selection before final evaluation

The development period included 370 eligible games. Adding four times the natural log of one plus the count of this action in the last 100 games improved top-four pick agreement from 31.5% to 38.2%, and ban agreement from 26.9% to 38.8%. Freeze this ranker for the final split. Include an additional recent-popularity baseline, Cloud9-only turns and a diagnostic for how often the same ordered opening pair occurred at least twice in the last three meetings and then recurred. Keep all series on the same scheduled UTC day out of that day's history.
