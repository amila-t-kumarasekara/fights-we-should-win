# Fights We Should Win — common tasks.
# The GRID data clone lives next to this repo; never inside it.
STL_DATA_DIR ?= ../stl-hackathon-2026-grid-starter
FWS_DB       ?= .cache/fws.duckdb
export STL_DATA_DIR FWS_DB

.PHONY: all build hooks data ingest train score web run mcp test check-data gate1 docker clean

all: hooks build web data

build:            ## compile the Go commands into bin/
	go build -o bin/ ./cmd/...

hooks:            ## install the pre-commit hook that blocks licensed data
	@mkdir -p .git/hooks
	@if ! cmp -s scripts/check-no-data.sh .git/hooks/pre-commit; then cp scripts/check-no-data.sh .git/hooks/pre-commit; fi
	@chmod +x .git/hooks/pre-commit
	@echo "pre-commit data guard installed"

ingest: build     ## replay every LoL feed into DuckDB (fights + features)
	./bin/ingest -data $(STL_DATA_DIR) -db $(FWS_DB)

train:            ## fit + calibrate the model, write model/model.json (needs uv)
	uv run --project training python training/train.py --db $(FWS_DB)

score: build      ## score every fight with model/model.json
	./bin/score -db $(FWS_DB)

data: ingest score ## build the local cache with the committed model

web:              ## build the React app into web/dist
	npm --prefix web ci --no-audit --no-fund && npm --prefix web run build

run: build        ## serve API + web + MCP (HTTP) on :8080
	./bin/api -db $(FWS_DB)

mcp: build        ## MCP server over stdio (for JetBrains Air / Junie / Claude)
	./bin/mcp -db $(FWS_DB)

test:
	go test ./...
	node --experimental-strip-types --test web/*.test.mjs

gate1:            ## 30 random teamfights to hand-check (writes .cache/gate1_checklist.md)
	uv run --project training python training/sample_fights.py --db $(FWS_DB)

check-data:       ## fail if any licensed data is tracked by git
	@! git ls-files | grep -Ei '\.(zst|jsonl|parquet|sqlite|duckdb)$$|stl-hackathon-2026-grid-starter' && echo "OK: no data files tracked"

docker:
	docker compose up --build

clean:
	rm -rf bin web/dist .cache/fws.duckdb*

.PHONY: demo
demo: build
	npm --prefix web run build
	./bin/ingest -demo -db .cache/practice.duckdb
	./bin/score -db .cache/practice.duckdb -model model/demo.json
	./bin/api -addr 127.0.0.1:8081 -db .cache/practice.duckdb -model model/demo.json
