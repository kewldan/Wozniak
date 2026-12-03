package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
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
		{name: "unavailable server", unavailable: true, wantExit: 3, wantText: "after 3 attempt(s)"},
		{name: "internal server error", status: http.StatusInternalServerError, wantExit: 3, wantText: "after 3 attempt(s): HTTP 500", wantCalls: 6},
		{name: "timeout", slow: true, wantExit: 3, wantText: "deadline exceeded"},
		{name: "unauthorized", status: http.StatusUnauthorized, wantExit: 3, wantText: "HTTP 401", wantCalls: 2},
		{name: "failed command with working server", status: http.StatusCreated, wantExit: 3, wantCalls: 2},
		{name: "successful command during outage", status: http.StatusServiceUnavailable, wantExit: 0, wantText: "after 3 attempt(s): HTTP 503", wantCalls: 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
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
			delivery.backoff = 0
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
