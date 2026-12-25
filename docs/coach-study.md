# Coach study

**Status · No verified coach results.** Automated checks exercise the software. They do not measure time saved by a coach. This pilot targets the cost of reading a draft comparison. It cannot establish whether the product improves coaching strategy, saves time across a whole match week or changes game outcomes.

## What to send

The standalone study needs no account, server, internet connection or match data. From the repository root run `node web/build-study.mjs` with the web dependencies installed. Open `.cache/demo/Coach-study.html` in a browser. The in-app **Coach study** uses the same component. Use **Preview both tasks** for reviewers only. It has no result export.

Suggested invitation, to be sent only with approval

> Could you try a short draft-prep exercise using two fictional teams? You’ll identify the most frequent opening pair with a champion available and banned. You’ll use a game log for one opponent and a scouting view for the other. We’ll compare time and accuracy. There are no names or real match details in the file. Your assigned code is [code]. You can stop at any point. If you choose to take part, please skip Preview, complete both tasks in one tab and return the downloaded file privately. We will report only aggregate results.

## Keep the comparison fair

1. Recruit independent coaches who currently prepare competitive matches. Verify each role separately and obtain agreement before testing. Use one new code per participant in sequence, C001 through C999. Keep the code list private. Avoid names and contacts in study files. Identify anyone who saw the answers or participated in the preview before the session and exclude them from the verified list. Keep analysts separate.
2. Use blocks of four to rotate case and order. Aim for at least two complete blocks as a **descriptive pilot**. Decide the stopping point in advance and retain unsuccessful sessions. Record incomplete sessions and any extra assistance separately. The exporter can only count completed sessions.
3. Use the same screen and input device for both tasks. Read the on-screen instructions once. Give no hints or feedback. Both opponents have 12 games and matched group counts. Each participant reads one filterable table and one pair of the real scouting cards. The task is to identify the leading ordered pair and its frequency for both availability conditions.
4. Time starts when each task renders and ends on a valid submission. There is an untimed break between tasks. Hidden tabs are flagged. At the end collect a usefulness rating from 1 to 5. A participant decides whether to return the coded file. Discarding after download does not erase a downloaded copy. Keep all responses outside version control and delete them after the agreed retention period.

| Code in each block | First task | Second task |
|---|---|---|
| 1 | Ember table | Tide scouting |
| 2 | Tide table | Ember scouting |
| 3 | Ember scouting | Tide table |
| 4 | Tide scouting | Ember table |

## Analyze only verified sessions

Place reviewed files in a private folder such as `.cache/pilot`. Put only the eligible verified coach codes in `verified.txt`, one per line. The list records a facilitator's check. The app cannot authenticate identity or prevent file editing. Review the original files and retain counts of exclusions.

```sh
node scripts/study-results.mjs --verified .cache/pilot/verified.txt .cache/pilot/study-C*.json
```

The analyzer recomputes answers, rejects duplicate codes, malformed records and missing consent, and counts analyst, unverified and interrupted exclusions separately. One point is available per correct pair and one per correct numerator **and** denominator, for four points per task. The primary outcome is the median of each coach’s table seconds minus scouting seconds. Publish both accuracy totals, the number faster with equal or better accuracy, assignment counts, exclusions and median usefulness alongside the time difference. A difference between two group medians is a different statistic.

Interpret a positive median saving cautiously and only alongside accuracy. If accuracy falls, report that tradeoff. Report unfavorable results and small samples. A successful pilot would warrant a separate study of full scouting, handoff and decision quality. No endorsement may be inferred from participation.

## Software check

Run `python3 scripts/study_check.py` with Playwright and Chromium installed. It exercises both presentation modes offline, checks mobile width, confirms the export gate and applies the analyzer to a temporary synthetic file. It deletes the test directory after the run.
