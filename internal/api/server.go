package api

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/store"
)

const (
	healthTimeout = 2 * time.Second
	// jobrun gives up on an attempt after 5 s. Answering 503 earlier lets it
	// tell a slow database from a dead server.
	eventTimeout = 4 * time.Second
	readTimeout  = 10 * time.Second
)

type Server struct {
	pool        *pgxpool.Pool
	events      EventRecorder
	metrics     MetricsReader
	panel       PanelReader
	hosts       HostReader
	hostMetrics HostMetricsReader
	token       string
	rejected    rejectLog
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

type route struct {
	pattern string
	timeout time.Duration
	handler http.HandlerFunc
}

// contractRoutes are the operations of api/openapi.yaml; a test compares the two.
func (s *Server) contractRoutes() []route {
	return []route{
		{"GET /api/v1/health", healthTimeout, s.handleHealth},
		{"POST /api/v1/events", eventTimeout, s.requireToken(s.handleEvent)},
		{"GET /api/v1/jobs", readTimeout, s.handleListJobs},
		{"GET /api/v1/jobs/{job_id}", readTimeout, s.handleGetJob},
		{"GET /api/v1/jobs/{job_id}/runs", readTimeout, s.handleListRuns},
		{"GET /api/v1/jobs/{job_id}/trend", readTimeout, s.handleJobTrend},
		{"GET /api/v1/jobs/{job_id}/stats", readTimeout, s.handleJobStats},
		{"GET /api/v1/runs/{run_id}", readTimeout, s.handleGetRun},
		{"GET /api/v1/runs/{run_id}/metrics", readTimeout, s.handleRunMetrics},
		{"GET /api/v1/hosts", readTimeout, s.handleListHosts},
		{"GET /api/v1/hosts/{host}", readTimeout, s.handleGetHost},
		{"GET /api/v1/hosts/{host}/metrics", readTimeout, s.handleHostMetrics},
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	for _, r := range s.contractRoutes() {
		mux.Handle(r.pattern, withTimeout(r.timeout, r.handler))
	}
	// Old address of the health check, kept for existing monitors.
	mux.Handle("GET /api/healthz", withTimeout(healthTimeout, s.handleHealth))
	mux.HandleFunc("GET /api/openapi.yaml", s.handleOpenAPI)
	mux.HandleFunc("GET /api/docs", s.handleDocs)
	mux.Handle("GET /api/docs/", http.StripPrefix("/api/docs/", docsFiles))

	return withProblems(mux)
}

// withTimeout bounds the work of a handler. The server's WriteTimeout does not
// cancel the request context, so a stuck query would hold its connection.
func withTimeout(timeout time.Duration, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		next(w, r.WithContext(ctx))
	})
}

// withProblems replaces the plain-text 404 and 405 answers of the mux.
func withProblems(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallback, pattern := mux.Handler(r)
		if pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}

		answer := discardWriter{header: make(http.Header)}
		fallback.ServeHTTP(&answer, r)
		if answer.status == http.StatusMethodNotAllowed {
			w.Header().Set("Allow", answer.header.Get("Allow"))
			writeProblem(w, newProblem("Method not allowed", http.StatusMethodNotAllowed, apigen.ErrorCodeMethodNotAllowed, ""))
			return
		}
		notFound(w, "no such endpoint")
	})
}

type discardWriter struct {
	header http.Header
	status int
}

func (w *discardWriter) Header() http.Header         { return w.header }
func (w *discardWriter) Write(b []byte) (int, error) { return len(b), nil }
func (w *discardWriter) WriteHeader(status int)      { w.status = status }

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.pool.Ping(r.Context()); err != nil {
		log.Printf("health check: database ping failed: %v", err)
		writeProblem(w, newProblem("Service unavailable", http.StatusServiceUnavailable, apigen.ErrorCodeUnavailable, "database is unreachable"))
		return
	}

	writeJSON(w, http.StatusOK, apigen.Health{
		Status:     apigen.Ok,
		ServerTime: time.Now().UTC(),
	})
}
