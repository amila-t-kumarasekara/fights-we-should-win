#!/bin/sh
# pre-commit hook: blocks commits that would add GRID data or anything derived from it.
# The GRID data license forbids redistribution; committing it to a pushed repo redistributes it.
PATTERN='\.(zst|jsonl|parquet|sqlite|duckdb|wal)$|stl-hackathon-2026-grid-starter|^\.cache/|(^|/)meta/.*\.csv$|series\.csv$|^training/.*\.csv$'

if git diff --cached --name-only --diff-filter=ACMR | grep -Ei "$PATTERN"; then
  echo "pre-commit: refusing to commit GRID data or derived extracts (files listed above)." >&2
  exit 1
fi
# The starter repo's own check, over everything already tracked.
if git ls-files | grep -Ei '\.(zst|jsonl|parquet|sqlite|duckdb)$|stl-hackathon-2026-grid-starter'; then
  echo "pre-commit: data files are already tracked; remove them from history before pushing." >&2
  exit 1
fi
exit 0
