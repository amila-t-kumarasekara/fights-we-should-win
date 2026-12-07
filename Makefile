STL_DATA_DIR ?= ../stl-hackathon-2026-grid-starter
export STL_DATA_DIR
PY := training/.venv/bin/python

.PHONY: all build web pipeline ingest fights train score serve dev mcp test check-data gate1 docker clean

all: build web

build:
	go build -o bin/ ./cmd/...

web:
	cd web && npm install --no-audit --no-fund && npm run build

$(PY):
	python3 -m venv training/.venv && $(PY) -m pip install -q -r training/requirements.txt

# Full pipeline: GRID feeds -> DuckDB -> fights -> model -> scores
pipeline: build $(PY) ingest fights train score

ingest:
	./bin/ingest

fights:
	./bin/fights

train: $(PY)
	$(PY) training/train.py

score:
	./bin/fights -score-only

serve: build
	./bin/api

# API on :8080 plus Vite dev server on :5173
dev: build
	./bin/api & cd web && npm run dev

mcp: build
	./bin/mcp

test:
	go test ./...

# Print 30 random teamfights for the Gate 1 hand check (output stays local).
gate1:
	$(PY) scripts/gate1_sample.py

# The starter repo's check: must print nothing.
check-data:
	@git ls-files | grep -Ei '\.(zst|jsonl|parquet|sqlite|duckdb)$$|stl-hackathon-2026-grid-starter' && exit 1 || echo "ok: no data files tracked"

docker:
	docker compose up --build

clean:
	rm -rf bin web/dist .cache training/model.json
