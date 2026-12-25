# Fights We Should Win | Where should a coach rewind?

**Cloud9 × JetBrains · Sky’s The Limit 2026 · League of Legends**

A coach sees that Cloud9 lost a fight it was favored to win. Where should the team start the replay? If a player was caught ten seconds before dragon, starting at the first kill near the objective misses the very decision worth reviewing.

## JetBrains Air and Claude Code · Finding the start of a mistake

I used **JetBrains Air** to run **Claude Code** during development. Claude Code helped build the match replay pipeline, fight detector and coaching interface. One challenge was giving coaches a specific reason to rewind. “Outnumbered” describes the situation at the start of a fight. It leaves open how the team got there.

We added three review tags for a player getting picked before a fight, a team overextending, and an objective given up. The [fight detector tests](https://github.com/amila-t-kumarasekara/fights-we-should-win/blob/7766698fe154f6a68fccbbdb01324a1c926e4607/internal/fights/engine_test.go) show how we checked the distinction using fictional events.

1. Start with a fight where blue takes dragon. Red gets the objective tag.
2. Change one detail. Ten seconds earlier, a red player dies away from the fight and is still down when it starts.
3. Check that red now gets both the outnumbered and prior-pick tags. The coach has a reason to rewind ten seconds.

In the [earlier engine’s documented evaluation](https://github.com/amila-t-kumarasekara/fights-we-should-win/blob/7766698fe154f6a68fccbbdb01324a1c926e4607/docs/ai-workflow.md), the number of favored losses with at least one review tag rose from **600 to 764 out of 961**. That gave a coach a starting point for 164 additional reviews. The tags are prompts for film review. They cannot establish what caused a loss.

## IntelliJ IDEA and Codex · When a shorter check accepted the wrong answer

For the [coach study](docs/coach-study.md) shown in the demo, I used **OpenAI Codex** to help implement and test the importer. **IntelliJ IDEA 2026.3.1** inspected the TypeScript code using the shared MatchPrep profile. Its `PointlessBooleanExpressionJS` inspection suggested shortening a consent check.

The declared type was Boolean, but a file can supply the string `"false"`. JavaScript treats that nonempty string as truthy. I tested the suggestion in an isolated copy before changing the importer.

| Rejection condition | Boolean `true` | Boolean `false` | Text `"false"` |
| --- | --- | --- | --- |
| Suggested `!record.consent` | Accept | Reject | **Accept** |
| Strict `record.consent !== true` | Accept | Reject | **Reject** |

I kept the strict check and made the input boundary explicit.

```ts
function hasConsent(value: unknown): value is true {
  return value === true;
}
```

The suggested version failed the malformed-consent test. The strict version passed all three study tests. When I repeated the IntelliJ inspection, that specific warning was gone.

### Try the edge case

Run this in a browser console or Node.js. It uses synthetic values and needs no match data or study files.

```js
const values = [true, false, "false", "true", 1, null, undefined];
const acceptedBySuggestion = values.filter(value => Boolean(value));
const acceptedByGuard = values.filter(value => value === true);
console.log(acceptedBySuggestion); // [true, "false", "true", 1]
console.log(acceptedByGuard);      // [true]
```

Both examples changed how I review AI-assisted work. For a coaching rule, I change one event and look for a different explanation. For an import rule, I try a value the type declaration says should never arrive. Those small tests decide which suggestions make it into the tool.

## Reproduce the inspection

The [original XML](docs/inspection/consent.xml), [inspection transcript](docs/inspection/workflow.txt), [input guard](web/src/study.ts) and [regression test](web/study.test.mjs) document the complete check. With Node 24, Python 3.10+ and IntelliJ IDEA with JavaScript support, run these commands from the project root.

```sh
python3 scripts/idea_review.py
node --test web/study.test.mjs
```

Set `IDEA_INSPECT` to the location of your IntelliJ inspection launcher if needed. The script creates isolated copies, reproduces the original warning, tests the proposed change separately and repeats the inspection with the strict guard. No participant files or licensed database are needed. See the [current evaluation](docs/draft-validation.md) for the consolidated draft planner.
