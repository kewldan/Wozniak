package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kewldan/Wozniak/internal/agentapi"
)

var version = "dev"

const (
	defaultAgentListen  = "127.0.0.1:9105"
	minAgentTokenLength = 32
	agentShutdownWait   = 5 * time.Second
)

type agentConfig struct {
	listen string
	token  string
	disks  []string
}

func loadAgentConfig(getenv func(string) string) (agentConfig, error) {
	cfg := agentConfig{
		listen: strings.TrimSpace(getenv("WOZNIAK_AGENT_LISTEN")),
		token:  getenv("WOZNIAK_AGENT_TOKEN"),
	}
	if cfg.listen == "" {
		cfg.listen = defaultAgentListen
	}
	if _, port, err := net.SplitHostPort(cfg.listen); err != nil {
		return agentConfig{}, fmt.Errorf("WOZNIAK_AGENT_LISTEN must be an address like %q, got %q", defaultAgentListen, cfg.listen)
	} else if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
		return agentConfig{}, fmt.Errorf("WOZNIAK_AGENT_LISTEN must use a port between 1 and 65535, got %q", cfg.listen)
	}
	if len(strings.TrimSpace(cfg.token)) < minAgentTokenLength {
		return agentConfig{}, fmt.Errorf("WOZNIAK_AGENT_TOKEN must be at least %d characters", minAgentTokenLength)
	}
	if strings.HasPrefix(cfg.token, "change-me") {
		return agentConfig{}, errors.New("WOZNIAK_AGENT_TOKEN still has the example value")
	}
	disks, err := agentDisks(getenv("WOZNIAK_AGENT_DISKS"))
	if err != nil {
		return agentConfig{}, err
	}
	cfg.disks = disks
	return cfg, nil
}

type agent struct {
	host      string
	version   string
	token     string
	startedAt time.Time
	now       func() time.Time
	disks     []string
	disk      diskLog
}

func newAgent(token string) *agent {
	host := ""
	if name := hostName(); name != nil {
		host = *name
	}
	now := time.Now
	return &agent{host: host, version: version, token: token, startedAt: now().UTC(), now: now}
}

func (a *agent) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.handleHealth)
	mux.HandleFunc("GET /metrics", a.handleMetrics)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(token)), []byte(a.token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "missing or invalid agent token", http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (a *agent) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(agentapi.AgentHealth{
		Host:      a.host,
		Version:   a.version,
		StartedAt: a.startedAt,
		AgentTime: a.now().UTC(),
	})
}

func runAgent(getenv func(string) string, stderr io.Writer) int {
	cfg, err := loadAgentConfig(getenv)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "jobrun agent: %v\n", err)
		return 2
	}
	listener, err := net.Listen("tcp", cfg.listen)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "jobrun agent: %v\n", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	a := newAgent(cfg.token)
	a.disks = cfg.disks
	a.disk.out = stderr
	if err := serveAgent(ctx, listener, a, stderr); err != nil {
		_, _ = fmt.Fprintf(stderr, "jobrun agent: %v\n", err)
		return 1
	}
	return 0
}

func serveAgent(ctx context.Context, listener net.Listener, a *agent, stderr io.Writer) error {
	srv := &http.Server{
		Handler:           a.handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    8 << 10,
	}
	_, _ = fmt.Fprintf(stderr, "jobrun agent %s: listening on %s as %q\n", a.version, listener.Addr(), a.host)
	served := make(chan error, 1)
	go func() { served <- srv.Serve(listener) }()
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), agentShutdownWait)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
