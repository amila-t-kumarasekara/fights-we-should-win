#!/bin/sh
# First start: build the cache from the mounted data clone. Later starts reuse it.
set -e
if [ ! -f "$STL_DATA_DIR/lol/series.csv" ]; then
  echo "GRID data not found at $STL_DATA_DIR. Set STL_DATA_DIR to your stl-hackathon-2026-grid-starter clone." >&2
  exit 1
fi
mkdir -p "$(dirname "$FWS_DB")"
if [ ! -f "$FWS_DB" ] || [ ! -f "$FWS_MODEL_JSON" ] || [ "$FWS_REBUILD" = "1" ]; then
  echo "== ingest: replaying GRID feeds into $FWS_DB"
  ingest -data "$STL_DATA_DIR" -db "$FWS_DB"
  echo "== fights: detecting fights and features"
  fights -db "$FWS_DB" -model "$FWS_MODEL_JSON"
  echo "== train: fitting the win model"
  /opt/venv/bin/python training/train.py --db "$FWS_DB" --out "$FWS_MODEL_JSON"
  echo "== score: scoring fights with the trained model"
  fights -db "$FWS_DB" -model "$FWS_MODEL_JSON" -score-only
fi
exec api
