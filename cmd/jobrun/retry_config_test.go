package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRetryConfigFromEnv(t *testing.T) {
	defaults := [4]time.Duration{10 * time.Second, time.Minute, 500 * time.Millisecond, 5 * time.Second}
	for _, tt := range []struct {
		name     string
		env      map[string]string
		want     [4]time.Duration
		warnings []string
	}{
		{name: "defaults", want: defaults},
		{
			name: "overrides including upper budget limits",
			env: map[string]string{
				"WOZNIAK_START_BUDGET":      "1m",
				"WOZNIAK_FINISH_BUDGET":     "10m",
				"WOZNIAK_RETRY_BACKOFF":     "250ms",
				"WOZNIAK_RETRY_MAX_BACKOFF": "10m",
			},
			want: [4]time.Duration{time.Minute, 10 * time.Minute, 250 * time.Millisecond, 10 * time.Minute},
		},
		{
			name: "malformed and out of range values",
			env: map[string]string{
				"WOZNIAK_START_BUDGET":      "1m1ns",
				"WOZNIAK_FINISH_BUDGET":     "10m1ns",
				"WOZNIAK_RETRY_BACKOFF":     "soon",
				"WOZNIAK_RETRY_MAX_BACKOFF": "11m",
			},
			want: defaults,
			warnings: []string{
				"WOZNIAK_START_BUDGET", "WOZNIAK_FINISH_BUDGET",
				"WOZNIAK_RETRY_BACKOFF", "WOZNIAK_RETRY_MAX_BACKOFF",
			},
		},
		{
			name: "nonpositive and unrelated valid setting",
			env: map[string]string{
				"WOZNIAK_START_BUDGET":      "0s",
				"WOZNIAK_FINISH_BUDGET":     "30s",
				"WOZNIAK_RETRY_BACKOFF":     "-1s",
				"WOZNIAK_RETRY_MAX_BACKOFF": "4s",
			},
			want:     [4]time.Duration{10 * time.Second, 30 * time.Second, 500 * time.Millisecond, 4 * time.Second},
			warnings: []string{"WOZNIAK_START_BUDGET", "WOZNIAK_RETRY_BACKOFF"},
		},
		{
			name: "inverted backoff bounds",
			env: map[string]string{
				"WOZNIAK_RETRY_BACKOFF":     "5s",
				"WOZNIAK_RETRY_MAX_BACKOFF": "4s",
			},
			want:     defaults,
			warnings: []string{"WOZNIAK_RETRY_BACKOFF exceeds WOZNIAK_RETRY_MAX_BACKOFF"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			delivery := defaultEventDelivery().withEnv(func(key string) string { return tt.env[key] }, &stderr)
			got := [4]time.Duration{delivery.startBudget, delivery.finishBudget, delivery.backoff, delivery.maxBackoff}
			if got != tt.want {
				t.Errorf("delivery durations = %v, want %v", got, tt.want)
			}
			if got := strings.Count(stderr.String(), "\n"); got != len(tt.warnings) {
				t.Errorf("got %d warnings, want %d: %s", got, len(tt.warnings), stderr.String())
			}
			for _, warning := range tt.warnings {
				if !strings.Contains(stderr.String(), warning) {
					t.Errorf("stderr=%q, missing %q", stderr.String(), warning)
				}
			}
		})
	}
}

func TestRetryPauseStaysWithinJitterBounds(t *testing.T) {
	for _, backoff := range []time.Duration{0, time.Nanosecond, 500 * time.Millisecond, 5 * time.Second, maxFinishBudget} {
		spread := backoff / 5
		for range 200 {
			if got := retryPause(backoff); got < backoff-spread || got > backoff+spread {
				t.Fatalf("retryPause(%s) = %s, outside [%s, %s]", backoff, got, backoff-spread, backoff+spread)
			}
		}
	}
}

func TestRunAppliesDeliveryBudgetsToInFlightRequests(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)

	env := map[string]string{
		"WOZNIAK_URL":           server.URL,
		"WOZNIAK_TOKEN":         "test-token",
		"WOZNIAK_START_BUDGET":  "60ms",
		"WOZNIAK_FINISH_BUDGET": "100ms",
		"WOZNIAK_RETRY_BACKOFF": "invalid",
	}
	var stdout, stderr bytes.Buffer
	started := time.Now()
	code := run([]string{"backup", "--", "sh", "-c", "printf ran; exit 7"},
		func(key string) string { return env[key] }, nil, &stdout, &stderr, defaultEventDelivery())
	if code != 7 || stdout.String() != "ran" {
		t.Fatalf("exit=%d stdout=%q stderr=%q; want exit 7 and command output", code, stdout.String(), stderr.String())
	}
	if elapsed := time.Since(started); elapsed >= 2*time.Second {
		t.Errorf("delivery lasted %s, want both event budgets to end before the 5s HTTP timeout", elapsed)
	}
	for _, want := range []string{"WOZNIAK_RETRY_BACKOFF", "cannot report start", "cannot report finish", "deadline exceeded"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr=%q, missing %q", stderr.String(), want)
		}
	}
}
