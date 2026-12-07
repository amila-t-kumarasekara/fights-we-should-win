# Judge build: one image that builds the web app and Go binaries, then on first
# start replays the mounted GRID data into DuckDB, trains the model and serves.
# The licensed data is mounted read-only at /data and never copied into the image.

FROM node:24-bookworm-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.27-bookworm AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends python3 python3-venv ca-certificates \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY training/requirements.txt training/requirements.txt
RUN python3 -m venv /opt/venv && /opt/venv/bin/pip install --no-cache-dir -r training/requirements.txt
COPY training/train.py training/train.py
COPY scripts/docker-entrypoint.sh /usr/local/bin/fws-start
COPY --from=go /out/ /usr/local/bin/
COPY --from=web /src/web/dist web/dist
ENV STL_DATA_DIR=/data \
    FWS_DB=/cache/fws.duckdb \
    FWS_MODEL_JSON=/cache/model.json \
    FWS_WEB_DIR=/app/web/dist \
    FWS_ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/fws-start"]
