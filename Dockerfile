# syntax=docker/dockerfile:1
FROM node:22-bookworm-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.27-bookworm AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
# DuckDB needs cgo; the driver ships prebuilt static libraries.
RUN CGO_ENABLED=1 go build -o /out/ ./cmd/...

FROM debian:bookworm-slim AS runtime
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=go /out/ ./bin/
COPY --from=web /src/web/dist ./web/dist
COPY model/demo.json ./model/
COPY scripts/docker-entrypoint.sh ./entrypoint.sh
ENV STL_DATA_DIR=/data FWS_DB=/cache/fws.duckdb FWS_ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["./entrypoint.sh"]

FROM runtime AS demo
ENV FWS_DEMO=1

FROM runtime AS local
COPY model/model.json ./model/
