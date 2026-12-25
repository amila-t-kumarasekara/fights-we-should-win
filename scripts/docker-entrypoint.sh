#!/bin/sh
# Builds the local fight cache from the judge's own data clone on first run,
# then serves the app, the API and the MCP endpoint.
set -e
if [ "${FWS_DEMO:-}" = 1 ]; then
  export FWS_AGENT=off
  unset ANTHROPIC_API_KEY ANTHROPIC_AUTH_TOKEN OPENAI_API_KEY FWS_LLM_API_KEY
  ./bin/ingest -demo -db /tmp/practice.duckdb
  ./bin/score -db /tmp/practice.duckdb -model model/demo.json
  exec ./bin/api -db /tmp/practice.duckdb -model model/demo.json -web web/dist
fi
if [ ! -f "$STL_DATA_DIR/lol/series.csv" ]; then
  echo "GRID data not found at $STL_DATA_DIR. Set STL_DATA_DIR to your stl-hackathon-2026-grid-starter clone." >&2
  exit 1
fi
if [ ! -f "$FWS_DB.setup-v5" ] || [ ! -f "$FWS_DB" ] || [ -n "$FWS_REINGEST" ]; then
  ./bin/ingest -data "$STL_DATA_DIR" -db "$FWS_DB"
  ./bin/score -db "$FWS_DB" -model model/model.json
  touch "$FWS_DB.setup-v5"
fi
exec ./bin/api -db "$FWS_DB" -model model/model.json -web web/dist
