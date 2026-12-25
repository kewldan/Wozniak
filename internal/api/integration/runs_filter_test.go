package integration

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/store"
)

func TestReadAPIRunFilters(t *testing.T) {
	pool := openPool(t, testJobs())
	handler := handlerOf(pool)

	// Oldest first. The job allows one minute from start to finish.
	now := time.Now().UTC().Truncate(time.Microsecond)
	at := func(ago time.Duration) *time.Time {
		value := now.Add(-ago)
		return &value
	}
	runs := []struct {
		name          string
		start, finish *time.Time
		exitCode      int
		late          bool
	}{
		{"ok", at(50 * time.Minute), at(50*time.Minute - time.Second), 0, false},
		{"ok-late", at(40 * time.Minute), at(30 * time.Minute), 0, true},
		{"failed", at(20 * time.Minute), at(20*time.Minute - time.Second), 3, false},
		{"overdue", at(10 * time.Minute), nil, 0, true},
		{"failed-late", at(9 * time.Minute), at(5 * time.Minute), 1, true},
		{"finish-only", nil, at(4 * time.Minute), 0, false},
		{"running", at(time.Second), nil, 0, false},
	}
	names := make(map[string]string, len(runs))
	for _, r := range runs {
		id := uuid.Must(uuid.NewV7())
		names[id.String()] = r.name
		seen := r.start
		if seen == nil {
			seen = r.finish
		}
		var exitCode, duration *int
		if r.finish != nil {
			value := 1000
			exitCode, duration = &r.exitCode, &value
		}
		// The late column is set only when a finish arrives.
		if _, err := pool.Exec(t.Context(), `
INSERT INTO runs (run_id, job_id, first_seen_at, start_received_at, start_occurred_at,
  finish_received_at, finish_occurred_at, exit_code, reported_duration_ms, late)
VALUES ($1, $2, $3, $4, $4, $5, $5, $6, $7, $8)`,
			id, testJobID, seen, r.start, r.finish, exitCode, duration, r.late && r.finish != nil); err != nil {
			t.Fatal(err)
		}
	}

	list := func(query string) ([]string, *float64) {
		t.Helper()
		var got []string
		var median *float64
		cursor := ""
		for range len(runs) + 1 {
			target := "/api/v1/jobs/" + testJobID + "/runs?limit=2&" + query
			if cursor != "" {
				target += "&cursor=" + cursor
			}
			rec := request(t, handler, http.MethodGet, target, "")
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status = %d, body = %s", target, rec.Code, rec.Body)
			}
			page := decodeBody[apigen.RunPage](t, rec)
			median = page.MedianDurationMs
			for _, item := range page.Items {
				got = append(got, names[item.RunId.String()])
			}
			if page.NextCursor == nil {
				return got, median
			}
			cursor = *page.NextCursor
		}
		t.Fatalf("%s: pages do not end", query)
		return nil, nil
	}

	for _, tt := range []struct {
		query string
		want  []string // oldest first
	}{
		{"", []string{"ok", "ok-late", "failed", "overdue", "failed-late", "finish-only", "running"}},
		{"status=succeeded", []string{"ok", "ok-late", "finish-only"}},
		{"status=failed", []string{"failed", "failed-late"}},
		{"status=finish_overdue", []string{"overdue"}},
		{"status=running", []string{"running"}},
		{"late=true", []string{"ok-late", "overdue", "failed-late"}},
		{"late=false", []string{"ok", "failed", "finish-only", "running"}},
		{"status=succeeded&late=true", []string{"ok-late"}},
		{"status=running&late=true", nil},
	} {
		got, median := list(tt.query + "&order=oldest")
		if !slices.Equal(got, tt.want) {
			t.Errorf("%q oldest first = %v, want %v", tt.query, got, tt.want)
		}
		if median == nil || *median != 1000 {
			t.Errorf("%q: median = %v, want the job-wide 1000", tt.query, median)
		}
		want := slices.Clone(tt.want)
		slices.Reverse(want)
		if got, _ := list(tt.query); !slices.Equal(got, want) {
			t.Errorf("%q newest first = %v, want %v", tt.query, got, want)
		}
	}
}

func TestReadAPIHidesRemovedJob(t *testing.T) {
	pool := openPool(t, testJobs())
	handler := handlerOf(pool)
	id := uuid.Must(uuid.NewV7())
	if rec := request(t, handler, http.MethodPost, "/api/v1/events", eventBody("start", id, time.Now(), 0, 0)); rec.Code != http.StatusCreated {
		t.Fatalf("start: %d %s", rec.Code, rec.Body)
	}

	other := []config.JobSpec{{ID: "other", Name: "Other", StartInterval: time.Hour, MaxDuration: time.Minute}}
	if _, err := store.SyncJobs(t.Context(), pool, other); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"/api/v1/jobs/" + testJobID, "/api/v1/jobs/" + testJobID + "/runs", "/api/v1/jobs/" + testJobID + "/trend",
		"/api/v1/jobs/" + testJobID + "/stats", "/api/v1/runs/" + id.String(), "/api/v1/runs/" + id.String() + "/metrics",
		"/api/v1/hosts/unknown", "/api/v1/hosts/%00",
	} {
		if rec := request(t, handler, http.MethodGet, target, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", target, rec.Code)
		}
	}
}

// Everything the handler lets through must fit the jsonb column.
func TestEventPayloadLimits(t *testing.T) {
	pool := openPool(t, testJobs())
	handler := handlerOf(pool)
	for _, tt := range []struct {
		value string
		want  int
	}{
		{`"\ud83d\ude00"`, http.StatusCreated},
		{`"\ud83d"`, http.StatusBadRequest},
		{`"\ude00"`, http.StatusBadRequest},
		{`{"\ud800":1}`, http.StatusBadRequest},
		{`1e131071`, http.StatusCreated},
		{`-9.9e131071`, http.StatusCreated},
		{`1e131072`, http.StatusBadRequest},
		{`1e-16383`, http.StatusCreated},
		{`1.5e-16383`, http.StatusBadRequest},
		{`1e999999`, http.StatusBadRequest},
		{nested(99), http.StatusCreated},
		{nested(100), http.StatusBadRequest},
	} {
		start := eventBody("start", uuid.Must(uuid.NewV7()), time.Now(), 0, 0)
		body := start[:len(start)-1] + `,"future":` + tt.value + "}"
		if rec := request(t, handler, http.MethodPost, "/api/v1/events", body); rec.Code != tt.want {
			t.Errorf("%.40s: status = %d, want %d, body = %s", tt.value, rec.Code, tt.want, rec.Body)
		}
	}
}

func nested(depth int) string {
	out := make([]byte, 0, 2*depth)
	for range depth {
		out = append(out, '[')
	}
	for range depth {
		out = append(out, ']')
	}
	return string(out)
}
