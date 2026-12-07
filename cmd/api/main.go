// Command api serves the REST API, the MCP server over streamable HTTP (/mcp),
// the coach agent (/api/coach) and the built web app.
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

	"github.com/amilak/fights-we-should-win/internal/agent"
	"github.com/amilak/fights-we-should-win/internal/mcpserver"
	"github.com/amilak/fights-we-should-win/internal/model"
	"github.com/amilak/fights-we-should-win/internal/query"
	"github.com/amilak/fights-we-should-win/internal/store"
)

func main() {
	addr := flag.String("addr", envOr("FWS_ADDR", ":8080"), "listen address")
	dbPath := flag.String("db", store.Path(), "DuckDB path (FWS_DB)")
	webDir := flag.String("web", envOr("FWS_WEB_DIR", "web/dist"), "built web app directory")
	modelPath := flag.String("model", envOr("FWS_MODEL_JSON", "training/model.json"), "model.json (for /api/meta)")
	flag.Parse()

	db, err := store.OpenReadOnly(*dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	q := query.New(db.DB)
	m, err := model.Load(*modelPath)
	if err != nil {
		log.Printf("model metadata unavailable: %v", err)
	}
	tools := mcpserver.Tools(q)
	var coach *agent.Coach
	cfg, ok, err := agent.ConfigFromEnv()
	switch {
	case err != nil:
		log.Printf("coach agent disabled: %v", err)
	case !ok:
		log.Printf("coach agent disabled (set ANTHROPIC_API_KEY, or FWS_LLM_PROVIDER=openai with FWS_LLM_BASE_URL/FWS_LLM_MODEL); every other screen works")
	default:
		p, err := agent.NewProvider(cfg)
		if err != nil {
			log.Printf("coach agent disabled: %v", err)
			break
		}
		coach = agent.New(p, tools)
		if cfg.Provider == "openai" {
			log.Printf("coach agent enabled: openai-compatible %s at %s", cfg.Model, cfg.BaseURL)
		} else {
			log.Printf("coach agent enabled: %s %s", cfg.Provider, cfg.Model)
		}
	}

	s := &server{q: q, m: m, coach: coach}
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, middleware.Compress(5))
	r.Route("/api", func(r chi.Router) {
		r.Get("/meta", s.meta)
		r.Get("/splits", s.splits)
		r.Get("/teams", s.teams)
		r.Get("/teams/{id}", s.team)
		r.Get("/teams/{id}/fights", s.teamFights)
		r.Get("/teams/{id}/profile", s.profile)
		r.Get("/teams/{id}/report", s.report)
		r.Get("/fights/{id}", s.fight)
		r.Get("/league/baselines", s.baselines)
		r.Post("/coach", s.ask)
	})
	r.Handle("/mcp", mcpserver.HTTPHandler(q))
	r.Handle("/mcp/*", mcpserver.HTTPHandler(q))
	r.Handle("/*", spa(*webDir))

	log.Printf("listening on %s (UI, /api, /mcp)", *addr)
	srv := &http.Server{Addr: *addr, Handler: r, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

type server struct {
	q     *query.Q
	m     *model.Model
	coach *agent.Coach
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	if errors.Is(err, query.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	log.Printf("error: %v", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
}

func scope(r *http.Request) query.Scope {
	v := r.URL.Query()
	n, _ := strconv.Atoi(firstNonEmpty(v.Get("lastN"), v.Get("last_n")))
	return query.Scope{League: v.Get("league"), Split: v.Get("split"), Year: v.Get("year"), LastN: n}
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

func fnum(r *http.Request, k string) float64 {
	f, _ := strconv.ParseFloat(r.URL.Query().Get(k), 64)
	return f
}

func (s *server) meta(w http.ResponseWriter, r *http.Request) {
	mi, err := s.q.ModelInfo(r.Context(), s.m)
	if err != nil {
		fail(w, err)
		return
	}
	agentInfo := map[string]any{"enabled": s.coach != nil}
	if s.coach != nil {
		agentInfo["provider"], agentInfo["model"] = s.coach.Provider()
	}
	writeJSON(w, 200, map[string]any{"model": mi, "agent_enabled": s.coach != nil, "agent": agentInfo, "should_win_p": query.ShouldWinP})
}

func (s *server) splits(w http.ResponseWriter, r *http.Request) {
	sp, err := s.q.Splits(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, sp)
}

func (s *server) teams(w http.ResponseWriter, r *http.Request) {
	t, err := s.q.ListTeams(r.Context(), scope(r), r.URL.Query().Get("name"))
	if err != nil {
		fail(w, err)
		return
	}
	if t == nil {
		t = []query.TeamSummary{}
	}
	writeJSON(w, 200, t)
}

func (s *server) team(w http.ResponseWriter, r *http.Request) {
	t, err := s.q.Team(r.Context(), chi.URLParam(r, "id"), scope(r))
	if err != nil {
		fail(w, err)
		return
	}
	if t.Name == "" {
		fail(w, query.ErrNotFound)
		return
	}
	writeJSON(w, 200, t)
}

func (s *server) teamFights(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	limit, _ := strconv.Atoi(v.Get("limit"))
	f := query.FightFilter{
		TeamID: chi.URLParam(r, "id"), OpponentID: v.Get("vs"), Outcome: v.Get("outcome"),
		MinP: fnum(r, "minP"), MaxP: fnum(r, "maxP"), Zone: v.Get("zone"),
		MinMinute: fnum(r, "minMinute"), MaxMinute: fnum(r, "maxMinute"), Kind: v.Get("kind"),
		Tag: v.Get("tag"), SeriesID: v.Get("series"), ShouldWin: v.Get("shouldWin") == "true",
		Sort: v.Get("sort"), Limit: limit, Scope: scope(r),
	}
	page, err := s.q.FindFights(r.Context(), f)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, page)
}

func (s *server) profile(w http.ResponseWriter, r *http.Request) {
	p, err := s.q.TeamProfile(r.Context(), chi.URLParam(r, "id"), scope(r))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, p)
}

func (s *server) report(w http.ResponseWriter, r *http.Request) {
	rep, err := s.q.OpponentReport(r.Context(), chi.URLParam(r, "id"), r.URL.Query().Get("vs"), scope(r))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, rep)
}

func (s *server) fight(w http.ResponseWriter, r *http.Request) {
	d, err := s.q.GetFight(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, d)
}

func (s *server) baselines(w http.ResponseWriter, r *http.Request) {
	b, err := s.q.LeagueBaseline(r.Context(), scope(r))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, b)
}

func (s *server) ask(w http.ResponseWriter, r *http.Request) {
	if s.coach == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "The coach agent is off. Configure an LLM (ANTHROPIC_API_KEY, or FWS_LLM_PROVIDER=openai with FWS_LLM_BASE_URL and FWS_LLM_MODEL) and restart; every other screen works without it."})
		return
	}
	var req struct {
		Question string       `json:"question"`
		History  []agent.Turn `json:"history"`
		Team     string       `json:"team"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || strings.TrimSpace(req.Question) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "question is required"})
		return
	}
	if len(req.History) > 20 {
		req.History = req.History[len(req.History)-20:]
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
	defer cancel()
	ans, err := s.coach.Ask(ctx, req.History, req.Question, req.Team)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, ans)
}

// spa serves the built web app, falling back to index.html for client routes.
func spa(dir string) http.Handler {
	fs := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := filepath.Join(dir, filepath.Clean("/"+r.URL.Path))
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}
		index := filepath.Join(dir, "index.html")
		if _, err := os.Stat(index); err != nil {
			http.Error(w, "web app not built: run `make web` (the API is at /api)", http.StatusNotFound)
			return
		}
		http.ServeFile(w, r, index)
	})
}
