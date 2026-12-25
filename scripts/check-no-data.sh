#!/bin/sh
# Blocks commits that would include licensed GRID data or anything derived from it.
# Install with: make hooks
bad=$( { git diff --cached --name-only --diff-filter=ACMR; git ls-files; } | sort -u | grep -Ei '\.(zst|jsonl|parquet|sqlite|duckdb|wal)$|^training/.*\.csv$|^training/model\.json$|(^|/)\.env(\.|$)|stl-hackathon-2026-grid-starter|(^|/)meta/.*\.csv$|series\.csv$|\.cache/' )
if [ -n "$bad" ]; then
  echo "pre-commit: refusing to commit licensed data files:" >&2
  echo "$bad" >&2
  exit 1
fi
