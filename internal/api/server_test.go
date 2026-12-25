package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/store"
)

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &out
}

func testPool(t *testing.T, address string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), "postgres://u:p@"+address+"/x?sslmode=disable&pool_max_conns=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func postTo(handler http.Handler, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, request)
	return rec
}

func get(handler http.Handler, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestDatabaseDown(t *testing.T) {
	captureLog(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	pool := testPool(t, address)
	handler := New(pool, store.NewEventService(pool), testToken).Handler()

	answers := map[string]*httptest.ResponseRecorder{"POST events": postTo(handler, startBody)}
	for _, target := range []string{
		"/api/v1/health", "/api/v1/jobs", "/api/v1/jobs/a", "/api/v1/jobs/a/runs", "/api/v1/jobs/a/trend",
		"/api/v1/jobs/a/stats", "/api/v1/runs/" + testRunID, "/api/v1/runs/" + testRunID + "/metrics",
		"/api/v1/hosts", "/api/v1/hosts/a", "/api/v1/hosts/a/metrics",
	} {
		answers[target] = get(handler, target)
	}
	for name, rec := range answers {
		if rec.Code != http.StatusServiceUnavailable || problemCode(t, rec) != apigen.ErrorCodeUnavailable {
			t.Errorf("%s: status = %d, body = %s", name, rec.Code, rec.Body)
		}
	}
}

// A database that accepts connections but never answers queries must not hold
// requests and connections forever.
func TestDatabaseHangs(t *testing.T) {
	captureLog(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	pool := testPool(t, listener.Addr().String())
	var mu sync.Mutex
	var conns []net.Conn
	// Runs before the cleanup of the pool, which waits for its connections.
	t.Cleanup(func() {
		_ = listener.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, conn := range conns {
			_ = conn.Close()
		}
	})
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, conn)
			mu.Unlock()
			go serveSilentPostgres(conn)
		}
	}()

	server := New(pool, store.NewEventService(pool), testToken)
	// The same middleware as in production with a shorter limit.
	for name, answer := range map[string]func() *httptest.ResponseRecorder{
		"event": func() *httptest.ResponseRecorder {
			return postTo(withTimeout(100*time.Millisecond, server.requireToken(server.handleEvent)), startBody)
		},
		"jobs": func() *httptest.ResponseRecorder {
			return get(withTimeout(100*time.Millisecond, server.handleListJobs), "/api/v1/jobs")
		},
	} {
		started := time.Now()
		rec := answer()
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: status = %d, body = %s", name, rec.Code, rec.Body)
		}
		if elapsed := time.Since(started); elapsed > 5*time.Second {
			t.Errorf("%s: took %s", name, elapsed)
		}
	}
}

func serveSilentPostgres(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	backend := pgproto3.NewBackend(conn, conn)
	if _, err := backend.ReceiveStartupMessage(); err != nil {
		return
	}
	backend.Send(&pgproto3.AuthenticationOk{})
	backend.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
	if backend.Flush() != nil {
		return
	}
	_, _ = io.Copy(io.Discard, conn)
}

func TestRequestTimeouts(t *testing.T) {
	for _, r := range (&Server{}).contractRoutes() {
		if r.timeout <= 0 {
			t.Errorf("%s has no timeout", r.pattern)
		}
		if r.pattern == "POST /api/v1/events" && r.timeout >= 5*time.Second {
			t.Errorf("events: timeout %s is not below the 5 s of a jobrun attempt", r.timeout)
		}
	}
}

func TestEventStoreErrors(t *testing.T) {
	captureLog(t)
	for _, tt := range []struct {
		name string
		err  error
		want int
	}{
		{"unknown job", store.ErrJobNotFound, http.StatusUnprocessableEntity},
		{"timeout", fmt.Errorf("begin: %w", context.DeadlineExceeded), http.StatusServiceUnavailable},
		{"statement timeout", &pgconn.PgError{Code: "57014"}, http.StatusServiceUnavailable},
		{"lock timeout", &pgconn.PgError{Code: "55P03"}, http.StatusServiceUnavailable},
		{"shutdown", &pgconn.PgError{Code: "57P01"}, http.StatusServiceUnavailable},
		{"connection lost", fmt.Errorf("commit: %w", io.ErrUnexpectedEOF), http.StatusServiceUnavailable},
		{"value refused", fmt.Errorf("insert: %w", &pgconn.PgError{Code: "22P05"}), http.StatusBadRequest},
		{"constraint", &pgconn.PgError{Code: "23514"}, http.StatusInternalServerError},
		{"other", errors.New("boom"), http.StatusInternalServerError},
	} {
		if rec := postEvent(t, &fakeRecorder{recordErr: tt.err}, startBody); rec.Code != tt.want {
			t.Errorf("%s: status = %d, want %d", tt.name, rec.Code, tt.want)
		} else if strings.Contains(rec.Body.String(), "SQLSTATE") {
			t.Errorf("%s: internals in the answer: %s", tt.name, rec.Body)
		}
	}
}

func TestRejectedEventsAreLogged(t *testing.T) {
	out := captureLog(t)
	server := New(nil, &fakeRecorder{jobErr: store.ErrJobNotFound}, testToken)
	handler := server.Handler()

	postTo(handler, startBody)
	if line := out.String(); !strings.Contains(line, "code=unknown_job job=nightly-backup client=192.0.2.1") {
		t.Errorf("log = %q", line)
	}

	out.Reset()
	const secret = "wrong-secret-0123456789abcdef0123456789"
	for range 3 * rejectLogLimit {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(`{"body":"private"}`))
		request.Header.Set("Authorization", "Bearer "+secret)
		request.Header.Set("X-Real-IP", "203.0.113.7\nforged")
		handler.ServeHTTP(httptest.NewRecorder(), request)
	}
	got := out.String()
	if lines := strings.Count(got, "\n"); lines != rejectLogLimit {
		t.Errorf("logged %d lines, want %d", lines, rejectLogLimit)
	}
	for _, private := range []string{secret, testToken, "private", "forged"} {
		if strings.Contains(got, private) {
			t.Errorf("log contains %q", private)
		}
	}

	out.Reset()
	postTo(handler, strings.Replace(startBody, "nightly-backup", `Bad\nID`, 1))
	if line := out.String(); !strings.Contains(line, "code=validation_failed job=- ") || strings.Count(line, "\n") != 1 {
		t.Errorf("log = %q", line)
	}
}

func TestRejectLogWindow(t *testing.T) {
	var l rejectLog
	now := time.Now()
	for range rejectLogLimit + 5 {
		l.allow(apigen.ErrorCodeUnauthorized, now)
	}
	if ok, _ := l.allow(apigen.ErrorCodeUnknownJob, now); !ok {
		t.Error("another code must have its own limit")
	}
	if ok, dropped := l.allow(apigen.ErrorCodeUnauthorized, now.Add(rejectLogWindow)); !ok || dropped != 5 {
		t.Errorf("next window: ok = %v, dropped = %d, want 5", ok, dropped)
	}
}

func TestUnknownRoutesAnswerJSON(t *testing.T) {
	handler := (&Server{}).Handler()
	for _, tt := range []struct {
		method, target string
		status         int
		code           apigen.ErrorCode
	}{
		{http.MethodGet, "/api/v1/nope", http.StatusNotFound, apigen.ErrorCodeNotFound},
		{http.MethodDelete, "/api/v1/jobs", http.StatusMethodNotAllowed, apigen.ErrorCodeMethodNotAllowed},
		{http.MethodGet, "/api/v1/events", http.StatusMethodNotAllowed, apigen.ErrorCodeMethodNotAllowed},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.target, nil))
		if rec.Code != tt.status || rec.Header().Get("Content-Type") != "application/problem+json" || problemCode(t, rec) != tt.code {
			t.Errorf("%s %s: status = %d, body = %s", tt.method, tt.target, rec.Code, rec.Body)
		}
		if tt.status == http.StatusMethodNotAllowed && rec.Header().Get("Allow") == "" {
			t.Errorf("%s %s: no Allow header", tt.method, tt.target)
		}
	}
}

func TestUnencodableBodyIsAnError(t *testing.T) {
	captureLog(t)
	rec := httptest.NewRecorder()
	writeJSON(rec, http.StatusOK, time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC))
	if rec.Code != http.StatusInternalServerError || problemCode(t, rec) != apigen.ErrorCodeInternal {
		t.Errorf("status = %d, body = %q", rec.Code, rec.Body)
	}
}

func TestInvalidJobPath(t *testing.T) {
	// A nil panel panics when the handler reaches the store.
	handler := (&Server{}).Handler()
	for _, suffix := range []string{"", "/runs", "/trend", "/stats"} {
		if rec := get(handler, "/api/v1/jobs/%00"+suffix); rec.Code != http.StatusNotFound {
			t.Errorf("%q: status = %d, want 404", suffix, rec.Code)
		}
	}
}
