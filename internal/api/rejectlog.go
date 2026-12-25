package api

import (
	"log"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/config"
)

const (
	rejectLogWindow = time.Minute
	rejectLogLimit  = 10
)

// rejectLog limits log lines per error code, so a flood of one kind does not
// hide the others. The zero value is ready to use.
type rejectLog struct {
	mu      sync.Mutex
	windows map[apigen.ErrorCode]rejectWindow
}

type rejectWindow struct {
	start time.Time
	count int
}

// allow reports whether to log now and how many lines the previous window dropped.
func (l *rejectLog) allow(code apigen.ErrorCode, now time.Time) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.windows == nil {
		l.windows = make(map[apigen.ErrorCode]rejectWindow)
	}
	window := l.windows[code]
	dropped := 0
	if now.Sub(window.start) >= rejectLogWindow {
		dropped = max(0, window.count-rejectLogLimit)
		window = rejectWindow{start: now}
	}
	window.count++
	l.windows[code] = window
	return window.count <= rejectLogLimit, dropped
}

// rejectEvent answers and logs an event that was not accepted. The log line
// has no token and nothing from the body except a well-formed job ID.
func (s *Server) rejectEvent(w http.ResponseWriter, r *http.Request, jobID string, problem apigen.Problem) {
	if ok, dropped := s.rejected.allow(problem.Code, time.Now()); ok {
		if !config.ValidJobID(jobID) {
			jobID = "-"
		}
		log.Printf("event rejected: status=%d code=%s job=%s client=%s", problem.Status, problem.Code, jobID, clientAddr(r))
		if dropped > 0 {
			log.Printf("event rejected: %d more with code=%s were not logged", dropped, problem.Code)
		}
	}
	writeProblem(w, problem)
}

// clientAddr prefers the address nginx puts into X-Real-IP. It is for logs
// only: a client that reaches the server directly can set any value.
func clientAddr(r *http.Request) string {
	if addr, err := netip.ParseAddr(r.Header.Get("X-Real-IP")); err == nil && addr.Zone() == "" {
		return addr.String()
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return "unknown"
}
