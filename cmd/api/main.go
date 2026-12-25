// Command api serves the REST API, the coach agent, the MCP server over
// streamable HTTP (at /mcp) and the built web app.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"fws/internal/agent"
	"fws/internal/mcpserver"
	"fws/internal/model"
	"fws/internal/query"
	"fws/internal/store"
	"fws/internal/tools"
)

func main() {
	addr := flag.String("addr", envOr("FWS_ADDR", "127.0.0.1:8080"), "listen address")
	dbPath := flag.String("db", envOr("FWS_DB", ".cache/fws.duckdb"), "DuckDB path")
	modelPath := flag.String("model", envOr("FWS_MODEL", "model/model.json"), "model.json path")
	webDir := flag.String("web", envOr("FWS_WEB", "web/dist"), "built web app to serve")
	flag.Parse()

	db, err := store.OpenReadOnly(*dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	m, err := model.Load(*modelPath)
	if err != nil {
		log.Printf("WARN: %v (model info unavailable)", err)
	}
	s := &query.Store{DB: db, Model: m}
	r := newRouter(s, *webDir)
	log.Printf("Fights We Should Win listening on %s", *addr)
	srv := &http.Server{Addr: *addr, Handler: r, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

func newRouter(s *query.Store, webDir string) http.Handler {
	db := s.DB
	ts := tools.All(s)
	demo := s.Model == nil || s.Model.Kind == "illustrative"
	var ag *agent.Coach
	var provider, modelName string
	if !demo {
		if cfg, enabled, err := agent.ConfigFromEnv(); err != nil {
			log.Printf("External coach disabled: %v", err)
		} else if enabled {
			p, err := agent.NewProvider(cfg)
			if err != nil {
				log.Printf("External coach disabled: %v", err)
			} else {
				ag = agent.New(p, ts)
				provider, modelName = ag.Provider()
			}
		}
	}

	r := chi.NewRouter()
	r.Use(middleware.Recoverer, middleware.Compress(5))
	r.Use(middleware.Timeout(3 * time.Minute))

	r.Route("/api", func(r chi.Router) {
		r.Get("/meta", func(w http.ResponseWriter, r *http.Request) {
			meta, err := s.Meta(r.Context())
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, map[string]any{"meta": meta, "agent": ag != nil, "provider": provider, "agent_model": modelName})
		})
		r.Get("/teams", func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			res, err := s.Teams(r.Context(), query.TeamFilter{League: q.Get("league"), Event: q.Get("event"),
				Year: atoi(q.Get("year")), Query: q.Get("q")})
			reply(w, res, err)
		})
		r.Get("/teams/{id}/fights", func(w http.ResponseWriter, r *http.Request) {
			f := filterFrom(r)
			f.TeamID = chi.URLParam(r, "id")
			res, err := s.FindFights(r.Context(), f)
			reply(w, res, err)
		})
		r.Get("/teams/{id}/profile", func(w http.ResponseWriter, r *http.Request) {
			res, err := s.TeamProfile(r.Context(), chi.URLParam(r, "id"), filterFrom(r))
			reply(w, res, err)
		})
		r.Get("/teams/{id}/report", func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			res, err := s.OpponentReport(r.Context(), chi.URLParam(r, "id"), q.Get("vs"), atoi(q.Get("lastN")))
			reply(w, res, err)
		})
		r.Get("/teams/{id}/draft", func(w http.ResponseWriter, r *http.Request) {
			res, err := s.DraftPool(r.Context(), chi.URLParam(r, "id"), r.URL.Query().Get("vs"), atoi(r.URL.Query().Get("game")))
			reply(w, res, err)
		})
		r.Get("/champions", func(w http.ResponseWriter, r *http.Request) {
			res, err := s.Champions(r.Context())
			reply(w, res, err)
		})
		r.Get("/teams/{id}/scout", func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			res, err := s.Scouting(r.Context(), query.ScoutFilter{
				Team: q.Get("vs"), Opponent: chi.URLParam(r, "id"), Game: atoi(q.Get("game")),
				Last: atoi(q.Get("lastN")), Patch: q.Get("patch"), Order: q.Get("order"), Side: q.Get("side"),
				Champion: q.Get("champion"), Status: q.Get("status"), MeetingsOnly: q.Get("meetings") == "true", HeadToHead: q.Get("h2h") == "true",
				Challenge: q.Get("challenge"), Reveal: q.Get("reveal") == "true",
			})
			reply(w, res, err)
		})
		r.Get("/compare", func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			res, err := s.CompareTeams(r.Context(), q.Get("a"), q.Get("b"), filterFrom(r))
			reply(w, res, err)
		})
		r.Post("/fights/{id}/scenario", func(w http.ResponseWriter, r *http.Request) {
			var in query.Scenario
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&in); err != nil {
				fail(w, query.ErrFilter)
				return
			}
			res, err := s.WhatIf(r.Context(), chi.URLParam(r, "id"), in)
			reply(w, res, err)
		})
		r.Get("/fights/{id}", func(w http.ResponseWriter, r *http.Request) {
			res, err := s.GetFight(r.Context(), chi.URLParam(r, "id"))
			reply(w, res, err)
		})
		r.Get("/league/baselines", func(w http.ResponseWriter, r *http.Request) {
			res, err := s.LeagueBaselines(r.Context(), filterFrom(r))
			reply(w, res, err)
		})
		// Fan mode: a random, anonymised close-ish fight to call.
		r.Get("/fan/fight", func(w http.ResponseWriter, r *http.Request) {
			var id string
			err := db.QueryRowContext(r.Context(), `SELECT f.fight_id FROM fights f JOIN latest_scores s USING (fight_id)
				WHERE f.kind = 'teamfight' AND f.outcome <> 'even' AND s.p_win_blue BETWEEN 0.25 AND 0.75
				ORDER BY random() LIMIT 1`).Scan(&id)
			if err != nil {
				fail(w, err)
				return
			}
			res, err := s.GetFight(r.Context(), id)
			reply(w, res, err)
		})
		r.Post("/agent/ask", func(w http.ResponseWriter, r *http.Request) {
			if ag == nil {
				http.Error(w, `{"error":"External coach is disabled"}`, http.StatusForbidden)
				return
			}
			var in struct {
				Question string       `json:"question"`
				Team     string       `json:"team"`
				Opponent string       `json:"opponent"`
				History  []agent.Turn `json:"history"`
			}
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || strings.TrimSpace(in.Question) == "" {
				http.Error(w, `{"error":"question is required"}`, http.StatusBadRequest)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 170*time.Second)
			defer cancel()
			contextTeam := in.Team
			if in.Opponent != "" {
				contextTeam += ". The opponent is " + in.Opponent
			}
			res, err := ag.Ask(ctx, in.History, in.Question, contextTeam)
			reply(w, res, err)
		})
	})

	// MCP over streamable HTTP, same tools as the stdio server.
	if !demo {
		r.Handle("/mcp", mcpserver.HTTPHandler(ts))
		r.Handle("/mcp/*", mcpserver.HTTPHandler(ts))
	}

	// Web app (single-page: unknown paths fall back to index.html).
	if st, err := os.Stat(webDir); err == nil && st.IsDir() {
		fs := http.FileServer(http.Dir(webDir))
		r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
			p := filepath.Join(webDir, filepath.Clean("/"+r.URL.Path))
			if fi, err := os.Stat(p); err != nil || fi.IsDir() {
				http.ServeFile(w, r, filepath.Join(webDir, "index.html"))
				return
			}
			fs.ServeHTTP(w, r)
		})
	} else {
		log.Printf("web app not built (%s missing); API only. Run `make web`.", webDir)
	}
	return r
}

func filterFrom(r *http.Request) query.FightFilter {
	q := r.URL.Query()
	return query.FightFilter{
		OppID: q.Get("opp"), Outcome: q.Get("outcome"), MinP: atof(q.Get("minP")), MaxP: atof(q.Get("maxP")),
		Zone: q.Get("zone"), MinMinute: atof(q.Get("minMinute")), MaxMinute: atof(q.Get("maxMinute")),
		Event: q.Get("event"), League: q.Get("league"), Year: atoi(q.Get("year")), Kind: q.Get("kind"),
		Tag: q.Get("tag"), ShouldWin: q.Get("shouldWin") == "true", LastN: atoi(q.Get("lastN")),
		Sort: q.Get("sort"), Limit: atoi(q.Get("limit")),
	}
}

func reply(w http.ResponseWriter, v any, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, v)
}

func fail(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	if errors.Is(err, query.ErrFilter) {
		code = http.StatusBadRequest
	}
	if errors.Is(err, query.ErrNotFound) {
		code = http.StatusNotFound
	}
	log.Printf("error: %v", err)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func atoi(s string) int     { n, _ := strconv.Atoi(s); return n }
func atof(s string) float64 { f, _ := strconv.ParseFloat(s, 64); return f }

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
