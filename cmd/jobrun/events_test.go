package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestRunKeepsCommandResultOnDeliveryFailure(t *testing.T) {
	for _, tc := range []struct {
		name        string
		status      int
		unavailable bool
		slow        bool
		wantExit    int
		wantText    string
		wantCalls   int32
	}{
		{name: "unavailable server", unavailable: true, wantExit: 3, wantText: "attempt(s): post event"},
		{name: "internal server error", status: http.StatusInternalServerError, wantExit: 3, wantText: "attempt(s): HTTP 500", wantCalls: 4},
		{name: "timeout", slow: true, wantExit: 3, wantText: "deadline exceeded"},
		{name: "unauthorized", status: http.StatusUnauthorized, wantExit: 3, wantText: "HTTP 401", wantCalls: 2},
		{name: "bad gateway", status: http.StatusBadGateway, wantExit: 3, wantText: "attempt(s): HTTP 502", wantCalls: 4},
		{name: "gateway timeout", status: http.StatusGatewayTimeout, wantExit: 3, wantText: "attempt(s): HTTP 504", wantCalls: 4},
		{name: "too many requests", status: http.StatusTooManyRequests, wantExit: 3, wantText: "attempt(s): HTTP 429", wantCalls: 4},
		{name: "failed command with working server", status: http.StatusCreated, wantExit: 3, wantCalls: 2},
		{name: "successful command during outage", status: http.StatusServiceUnavailable, wantExit: 0, wantText: "attempt(s): HTTP 503", wantCalls: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			release := make(chan struct{})
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if tc.slow {
					select {
					case <-r.Context().Done():
					case <-release:
					}
					return
				}
				w.WriteHeader(tc.status)
			}))
			defer server.Close()
			defer close(release)
			if tc.unavailable {
				server.Close()
			}

			delivery := defaultEventDelivery()
			// With any jitter the second attempt starts about 900ms or more before the
			// budget ends and the next pause does not fit, so each event gets exactly
			// two attempts and the deadline cannot cut the last one short.
			delivery.backoff = 900 * time.Millisecond
			delivery.maxBackoff = 1800 * time.Millisecond
			delivery.startBudget = 2 * time.Second
			delivery.finishBudget = 2 * time.Second
			if tc.slow {
				delivery.client.Timeout = 50 * time.Millisecond
			}
			var stdout, stderr bytes.Buffer
			script := "printf ran; exit 3"
			if tc.wantExit == 0 {
				script = "printf ran; exit 0"
			}
			got := run([]string{"backup", "--", "sh", "-c", script}, eventTestEnv(server.URL), nil, &stdout, &stderr, delivery)
			if got != tc.wantExit || stdout.String() != "ran" {
				t.Fatalf("exit=%d stdout=%q stderr=%q; want exit=%d and command output", got, stdout.String(), stderr.String(), tc.wantExit)
			}
			if tc.wantText == "" {
				if stderr.Len() != 0 {
					t.Errorf("unexpected diagnostics: %q", stderr.String())
				}
			} else {
				for _, kind := range []string{"start", "finish"} {
					if !strings.Contains(stderr.String(), "cannot report "+kind) {
						t.Errorf("missing diagnostic for %s: %q", kind, stderr.String())
					}
				}
				if !strings.Contains(stderr.String(), tc.wantText) {
					t.Errorf("stderr=%q, want %q", stderr.String(), tc.wantText)
				}
			}
			if tc.wantCalls > 0 && calls.Load() != tc.wantCalls {
				t.Errorf("HTTP calls = %d, want %d", calls.Load(), tc.wantCalls)
			}
		})
	}
}

func TestRunRetriesSameEventBody(t *testing.T) {
	var mu sync.Mutex
	var requests [][]byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/events" ||
			r.Header.Get("Authorization") != "Bearer test-token" ||
			r.Header.Get("Content-Type") != "application/json" {
			t.Error("request does not match the event API")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, body)
		if len(requests)%2 == 1 {
			w.WriteHeader(http.StatusInternalServerError)
		} else {
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()

	delivery := defaultEventDelivery()
	delivery.backoff = 0
	var stderr bytes.Buffer
	if code := run([]string{"backup", "--", "true"}, eventTestEnv(server.URL), nil, io.Discard, &stderr, delivery); code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit=%d stderr=%q; want successful command and delivery", code, stderr.String())
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 4 {
		t.Fatalf("got %d requests, want start twice and finish twice", len(requests))
	}
	if !bytes.Equal(requests[0], requests[1]) || !bytes.Equal(requests[2], requests[3]) {
		t.Fatal("event changed between attempts")
	}
	type event struct {
		Type       string `json:"type"`
		RunID      string `json:"run_id"`
		ExitCode   *int   `json:"exit_code"`
		DurationMs *int64 `json:"duration_ms"`
	}
	var start, finish event
	if err := json.Unmarshal(requests[0], &start); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(requests[2], &finish); err != nil {
		t.Fatal(err)
	}
	if start.Type != "start" || finish.Type != "finish" || start.RunID == "" || finish.RunID != start.RunID ||
		start.ExitCode != nil || start.DurationMs != nil || finish.ExitCode == nil || *finish.ExitCode != 0 ||
		finish.DurationMs == nil || *finish.DurationMs < 0 {
		t.Fatalf("unexpected events: start=%+v finish=%+v", start, finish)
	}
}

func eventTestEnv(serverURL string) func(string) string {
	values := map[string]string{"WOZNIAK_URL": serverURL, "WOZNIAK_TOKEN": "test-token"}
	return func(key string) string { return values[key] }
}

func TestDeliveryStopsAtBudget(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()

	delivery := defaultEventDelivery()
	delivery.backoff = 40 * time.Millisecond
	delivery.maxBackoff = 40 * time.Millisecond
	delivery.startBudget = 100 * time.Millisecond
	delivery.finishBudget = 100 * time.Millisecond
	var stderr bytes.Buffer
	started := time.Now()
	code := run([]string{"backup", "--", "true"}, eventTestEnv(server.URL), nil, io.Discard, &stderr, delivery)
	if code != 0 {
		t.Fatalf("exit=%d, want 0", code)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("delivery took %s, want about the budget", elapsed)
	}
	if got := calls.Load(); got < 4 || got > 8 {
		t.Errorf("HTTP calls = %d, want 2-4 per event within the budget", got)
	}
}

func TestDeliveryRetriesUntilBudget(t *testing.T) {
	const failures = 25
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if bytes.Contains(body, []byte(`"finish"`)) && calls.Add(1) <= failures {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	delivery := defaultEventDelivery()
	delivery.backoff = time.Millisecond
	delivery.maxBackoff = time.Millisecond
	var stderr bytes.Buffer
	code := run([]string{"backup", "--", "true"}, eventTestEnv(server.URL), nil, io.Discard, &stderr, delivery)
	if code != 0 || stderr.Len() != 0 || calls.Load() != failures+1 {
		t.Fatalf("exit=%d finish calls=%d stderr=%q; want delivery on attempt %d", code, calls.Load(), stderr.String(), failures+1)
	}
}

func TestDeliveryRejectsUnusableToken(t *testing.T) {
	env := map[string]string{"WOZNIAK_URL": "http://127.0.0.1:1", "WOZNIAK_TOKEN": "secret-value\r"}
	var stderr bytes.Buffer
	started := time.Now()
	code := run([]string{"backup", "--", "sh", "-c", "exit 3"}, func(key string) string { return env[key] }, nil, io.Discard, &stderr, defaultEventDelivery())
	if code != 3 || time.Since(started) > 2*time.Second {
		t.Fatalf("exit=%d after %s, want 3 without retries", code, time.Since(started))
	}
	if !strings.Contains(stderr.String(), "WOZNIAK_TOKEN contains control characters") || strings.Contains(stderr.String(), "secret-value") {
		t.Fatalf("stderr=%q", stderr.String())
	}
}

func TestDeliveryReportsProblemCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"title":"Unknown job","status":422,"code":"unknown_job","detail":"job backup is not configured"}`))
	}))
	defer server.Close()

	var stderr bytes.Buffer
	run([]string{"backup", "--", "true"}, eventTestEnv(server.URL), nil, io.Discard, &stderr, defaultEventDelivery())
	if want := "HTTP 422 unknown_job: job backup is not configured"; !strings.Contains(stderr.String(), want) {
		t.Fatalf("stderr=%q, want %q", stderr.String(), want)
	}
}

func TestFinishMessage(t *testing.T) {
	for _, tc := range []struct {
		result commandResult
		want   string
	}{
		{commandResult{exitCode: 3}, "command exited with code 3"},
		{commandResult{exitCode: 143, signal: syscall.SIGTERM}, "command killed by signal 15 (terminated)"},
		{commandResult{exitCode: 143, signal: syscall.SIGTERM, skipped: true}, "command not started: jobrun got signal 15 (terminated)"},
		{commandResult{exitCode: 127, startErr: errors.New("no such file")}, "could not start command: no such file"},
	} {
		if got := finishMessage(tc.result); got != tc.want {
			t.Errorf("finishMessage(%+v) = %q, want %q", tc.result, got, tc.want)
		}
	}
}

func TestRunSendsHost(t *testing.T) {
	hosts := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var event struct {
			Host *string `json:"host"`
		}
		_ = json.NewDecoder(r.Body).Decode(&event)
		if event.Host != nil {
			hosts <- *event.Host
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	run([]string{"backup", "--", "true"}, eventTestEnv(server.URL), nil, io.Discard, io.Discard, defaultEventDelivery())
	want, _ := os.Hostname()
	if len(hosts) != 2 {
		t.Fatalf("got host in %d events, want 2", len(hosts))
	}
	if got := <-hosts; got != want {
		t.Errorf("host = %q, want %q", got, want)
	}
}
