package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/store"
)

const healthTimeout = 2 * time.Second

type Server struct {
	pool        *pgxpool.Pool
	events      EventRecorder
	metrics     MetricsReader
	panel       PanelReader
	hosts       HostReader
	hostMetrics HostMetricsReader
	token       string
}

func New(pool *pgxpool.Pool, events EventRecorder, token string) *Server {
	queries := store.New(pool)

	return &Server{
		pool:        pool,
		events:      events,
		metrics:     queries,
		panel:       queries,
		hosts:       queries,
		hostMetrics: queries,
		token:       token,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	mux.HandleFunc("GET /api/healthz", s.handleHealth)
	mux.Handle("POST /api/v1/events", s.requireToken(http.HandlerFunc(s.handleEvent)))
	mux.HandleFunc("GET /api/v1/runs/{run_id}/metrics", s.handleRunMetrics)
	mux.HandleFunc("GET /api/v1/jobs/{job_id}/trend", s.handleJobTrend)
	mux.HandleFunc("GET /api/v1/jobs/{job_id}/stats", s.handleJobStats)
	mux.HandleFunc("GET /api/v1/jobs", s.handleListJobs)
	mux.HandleFunc("GET /api/v1/jobs/{job_id}", s.handleGetJob)
	mux.HandleFunc("GET /api/v1/jobs/{job_id}/runs", s.handleListRuns)
	mux.HandleFunc("GET /api/v1/runs/{run_id}", s.handleGetRun)
	mux.HandleFunc("GET /api/v1/hosts", s.handleListHosts)
	mux.HandleFunc("GET /api/v1/hosts/{host}", s.handleGetHost)
	mux.HandleFunc("GET /api/v1/hosts/{host}/metrics", s.handleHostMetrics)
	mux.HandleFunc("GET /api/openapi.yaml", s.handleOpenAPI)
	mux.HandleFunc("GET /api/docs", s.handleDocs)
	mux.Handle("GET /api/docs/", http.StripPrefix("/api/docs/", docsFiles))

	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
	defer cancel()

	if err := s.pool.Ping(ctx); err != nil {
		log.Printf("health check: database ping failed: %v", err)
		writeProblem(w, http.StatusServiceUnavailable, apigen.Problem{
			Title:  "Service unavailable",
			Status: http.StatusServiceUnavailable,
			Code:   apigen.ErrorCodeUnavailable,
		})
		return
	}

	writeJSON(w, http.StatusOK, apigen.Health{
		Status:     apigen.Ok,
		ServerTime: time.Now().UTC(),
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("write json response: %v", err)
	}
}

func writeProblem(w http.ResponseWriter, status int, problem apigen.Problem) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(problem); err != nil {
		log.Printf("write problem response: %v", err)
	}
}
