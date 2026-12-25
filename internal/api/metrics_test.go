package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/store"
)

type fakeMetrics struct {
	jobs    map[string]bool
	metrics map[uuid.UUID]store.RunMetrics
	trend   []store.ListJobTrendRow
	stats   []store.StatsBucket
	err     error

	trendLimit int
	statsSize  store.BucketSize
	statsFrom  time.Time
	statsTo    time.Time
}

// metricsPanel looks up jobs for the metrics handlers.
type metricsPanel struct {
	fakePanel
	metrics *fakeMetrics
}

func (p *metricsPanel) PanelJob(_ context.Context, id string) (store.Job, error) {
	if p.metrics.err != nil {
		return store.Job{}, p.metrics.err
	}
	if !p.metrics.jobs[id] {
		return store.Job{}, store.ErrJobNotFound
	}
	return store.Job{ID: id}, nil
}

func (f *fakeMetrics) RunMetrics(_ context.Context, runID uuid.UUID) (store.RunMetrics, error) {
	if f.err != nil {
		return store.RunMetrics{}, f.err
	}
	m, ok := f.metrics[runID]
	if !ok {
		return store.RunMetrics{}, store.ErrRunNotFound
	}
	return m, nil
}

func (f *fakeMetrics) JobTrend(_ context.Context, _ string, limit int) ([]store.ListJobTrendRow, error) {
	f.trendLimit = limit
	return f.trend, nil
}

func (f *fakeMetrics) JobStats(_ context.Context, _ string, size store.BucketSize, from, to time.Time) ([]store.StatsBucket, error) {
	f.statsSize, f.statsFrom, f.statsTo = size, from, to
	return f.stats, nil
}

func getMetrics(t *testing.T, reader *fakeMetrics, target string) *httptest.ResponseRecorder {
	t.Helper()
	srv := &Server{metrics: reader, panel: &metricsPanel{metrics: reader}}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return out
}

func finishWithResources(resources string) string {
	return strings.Replace(finishBody, `"exit_code": 2,`,
		`"exit_code": 2, "resources": `+resources+`,`, 1)
}

func TestEventFinishWithResources(t *testing.T) {
	recorder := &fakeRecorder{}
	rec := postEvent(t, recorder, finishWithResources(`{
		"cpu_time_ms": 9120, "peak_rss_bytes": 73400320, "sample_interval_ms": 5000,
		"samples": [
			{"offset_ms": 5001, "cpu_time_ms": 2950, "rss_bytes": 41943040},
			{"offset_ms": 10003, "cpu_time_ms": 6010, "rss_bytes": 73400320}
		]}`))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	res := recorder.inputs[0].Resources
	if res == nil {
		t.Fatal("resources were not passed to the store")
	}
	want := store.ResourceUsage{
		CPUTimeMs: 9120, PeakRSSBytes: 73400320, SampleIntervalMs: 5000,
		Samples: []store.ResourceSample{
			{OffsetMs: 5001, CPUTimeMs: 2950, RSSBytes: 41943040},
			{OffsetMs: 10003, CPUTimeMs: 6010, RSSBytes: 73400320},
		},
	}
	if fmt.Sprint(*res) != fmt.Sprint(want) {
		t.Errorf("resources = %+v, want %+v", *res, want)
	}
}

func TestEventFinishAllowsZeroResources(t *testing.T) {
	for _, samples := range []string{`[]`, `[{"offset_ms":0,"cpu_time_ms":0,"rss_bytes":0}]`} {
		body := finishWithResources(`{"cpu_time_ms":0,"peak_rss_bytes":0,"sample_interval_ms":5000,"samples":` + samples + `}`)
		recorder := &fakeRecorder{}
		if rec := postEvent(t, recorder, body); rec.Code != http.StatusCreated {
			t.Fatalf("samples %s: %d %s", samples, rec.Code, rec.Body)
		}
		if recorder.inputs[0].Resources == nil {
			t.Fatal("missing resources")
		}
	}
}

func TestEventFinishRejectsBadResources(t *testing.T) {
	sample := func(offset, cpu int) string {
		return fmt.Sprintf(`{"offset_ms": %d, "cpu_time_ms": %d, "rss_bytes": 1}`, offset, cpu)
	}
	usage := func(interval int, samples ...string) string {
		return fmt.Sprintf(`{"cpu_time_ms": 10, "peak_rss_bytes": 1, "sample_interval_ms": %d, "samples": [%s]}`,
			interval, strings.Join(samples, ","))
	}
	many := make([]string, maxResourceSamples+1)
	for i := range many {
		many[i] = sample(i+1, i)
	}

	for name, resources := range map[string]string{
		"null resources":            `null`,
		"only interval":             `{"sample_interval_ms":5000}`,
		"missing CPU":               `{"peak_rss_bytes":0,"sample_interval_ms":5000,"samples":[]}`,
		"missing peak":              `{"cpu_time_ms":0,"sample_interval_ms":5000,"samples":[]}`,
		"missing interval":          `{"cpu_time_ms":0,"peak_rss_bytes":0,"samples":[]}`,
		"missing samples":           `{"cpu_time_ms":0,"peak_rss_bytes":0,"sample_interval_ms":5000}`,
		"null samples":              `{"cpu_time_ms":0,"peak_rss_bytes":0,"sample_interval_ms":5000,"samples":null}`,
		"empty sample":              usage(5000, `{}`),
		"missing offset":            usage(5000, `{"cpu_time_ms":0,"rss_bytes":0}`),
		"missing sample CPU":        usage(5000, `{"offset_ms":0,"rss_bytes":0}`),
		"missing RSS":               usage(5000, `{"offset_ms":0,"cpu_time_ms":0}`),
		"null RSS in second sample": usage(5000, sample(1, 0), `{"offset_ms":2,"cpu_time_ms":0,"rss_bytes":null}`),
		"interval too small":        usage(99),
		"interval too large":        usage(maxSampleIntervalMs + 1),
		"negative total":            `{"cpu_time_ms": -1, "peak_rss_bytes": 1, "sample_interval_ms": 1000, "samples": []}`,
		"negative sample":           usage(1000, `{"offset_ms": 1, "cpu_time_ms": 1, "rss_bytes": -1}`),
		"offset not increased":      usage(1000, sample(10, 1), sample(10, 2)),
		"cpu decreased":             usage(1000, sample(10, 5), sample(20, 4)),
		"too many samples":          usage(1000, many...),
		"offset past the run":       usage(5000, sample(161495+5001, 1)),
		"offset overflows":          usage(5000, `{"offset_ms":9223372036854775807,"cpu_time_ms":1,"rss_bytes":1}`),
	} {
		t.Run(name, func(t *testing.T) {
			recorder := &fakeRecorder{}
			rec := postEvent(t, recorder, finishWithResources(resources))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400, body = %s", rec.Code, rec.Body)
			}
			if problem := decode[apigen.Problem](t, rec); problem.Code != apigen.ErrorCodeValidationFailed {
				t.Errorf("code = %s", problem.Code)
			}
			if len(recorder.inputs) != 0 {
				t.Error("invalid event was recorded")
			}
		})
	}
}

func TestRunMetrics(t *testing.T) {
	runID := uuid.MustParse(testRunID)
	bare := uuid.MustParse("019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e62")
	at := time.Date(2026, 11, 20, 3, 0, 5, 0, time.FixedZone("MSK", 3*3600))
	reader := &fakeMetrics{metrics: map[uuid.UUID]store.RunMetrics{
		runID: {
			Run:       store.Run{RunID: runID, JobID: "nightly-backup"},
			Resources: &store.RunResource{CpuTimeMs: 9120, PeakRssBytes: 73400320, SampleIntervalMs: 5000},
			Samples: []store.RunSample{
				{At: at, OffsetMs: 5001, CpuPercent: 58.99, RssBytes: 41943040},
			},
		},
		bare: {Run: store.Run{RunID: bare, JobID: "nightly-backup"}},
	}}

	rec := getMetrics(t, reader, "/api/v1/runs/"+testRunID+"/metrics")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	got := decode[apigen.RunMetrics](t, rec)
	if got.CpuTimeMs == nil || *got.CpuTimeMs != 9120 || got.SampleIntervalMs == nil || *got.SampleIntervalMs != 5000 {
		t.Errorf("totals = %+v", got)
	}
	if len(got.Samples) != 1 || !got.Samples[0].At.Equal(at) || got.Samples[0].At.Location() != time.UTC {
		t.Errorf("samples = %+v", got.Samples)
	}

	rec = getMetrics(t, reader, "/api/v1/runs/"+bare.String()+"/metrics")
	if rec.Code != http.StatusOK {
		t.Fatalf("bare run status = %d", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"cpu_time_ms":null`) || !strings.Contains(body, `"samples":[]`) {
		t.Errorf("bare run body = %s, want null totals and empty samples", body)
	}

	for _, target := range []string{
		"/api/v1/runs/019aa1f0-7c3e-7d2a-9b1e-000000000000/metrics",
		"/api/v1/runs/not-a-uuid/metrics",
	} {
		if rec := getMetrics(t, reader, target); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", target, rec.Code)
		}
	}

	failing := &fakeMetrics{err: errors.New("boom")}
	if rec := getMetrics(t, failing, "/api/v1/runs/"+testRunID+"/metrics"); rec.Code != http.StatusInternalServerError {
		t.Errorf("store error: status = %d, want 500", rec.Code)
	}
}

func TestJobTrend(t *testing.T) {
	cpu, rss := int64(9120), int64(73400320)
	reader := &fakeMetrics{
		jobs: map[string]bool{"nightly-backup": true},
		trend: []store.ListJobTrendRow{
			{RunID: uuid.MustParse(testRunID), ExitCode: 0, DurationMs: 15608, CpuTimeMs: &cpu, PeakRssBytes: &rss},
			{RunID: uuid.New(), ExitCode: 3, DurationMs: 0, CpuTimeMs: &cpu},
			{RunID: uuid.New(), ExitCode: 0, DurationMs: 100, Late: true},
		},
	}

	rec := getMetrics(t, reader, "/api/v1/jobs/nightly-backup/trend")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if reader.trendLimit != defaultTrendLimit {
		t.Errorf("limit = %d, want %d", reader.trendLimit, defaultTrendLimit)
	}
	got := decode[apigen.JobTrend](t, rec).Items
	if len(got) != 3 {
		t.Fatalf("items = %d, want 3", len(got))
	}
	if got[0].AvgCpuPercent == nil || fmt.Sprintf("%.2f", *got[0].AvgCpuPercent) != "58.43" {
		t.Errorf("avg cpu = %v, want 58.43", got[0].AvgCpuPercent)
	}
	if got[1].Status != apigen.TrendPointStatusFailed || got[1].AvgCpuPercent != nil {
		t.Errorf("failed zero-duration point = %+v", got[1])
	}
	if got[2].CpuTimeMs != nil || !got[2].Late {
		t.Errorf("point without resources = %+v", got[2])
	}

	if rec := getMetrics(t, reader, "/api/v1/jobs/nightly-backup/trend?limit=200"); rec.Code != http.StatusOK || reader.trendLimit != 200 {
		t.Errorf("limit=200: status = %d, limit = %d", rec.Code, reader.trendLimit)
	}
	for _, target := range []string{
		"/api/v1/jobs/nightly-backup/trend?limit=0",
		"/api/v1/jobs/nightly-backup/trend?limit=201",
		"/api/v1/jobs/nightly-backup/trend?limit=x",
	} {
		if rec := getMetrics(t, reader, target); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", target, rec.Code)
		}
	}
	for _, target := range []string{
		"/api/v1/jobs/unknown/trend",
		"/api/v1/jobs/Bad.ID/trend",
	} {
		if rec := getMetrics(t, reader, target); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", target, rec.Code)
		}
	}
	if rec := getMetrics(t, &fakeMetrics{err: errors.New("boom")}, "/api/v1/jobs/nightly-backup/trend"); rec.Code != http.StatusInternalServerError {
		t.Errorf("store error: status = %d, want 500", rec.Code)
	}
}

func TestStatsRange(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 30, 0, 0, time.UTC)
	day := 24 * time.Hour
	for _, tc := range []struct {
		query    string
		size     store.BucketSize
		from, to time.Time
		err      string
	}{
		{query: "", size: store.BucketHour, from: now.Add(-48 * time.Hour).Truncate(time.Hour), to: now.Truncate(time.Hour).Add(time.Hour)},
		{query: "bucket=day", size: store.BucketDay, from: now.Add(-30 * day).Truncate(day), to: now.Truncate(day).Add(day)},
		{
			query: "bucket=hour&from=2026-12-01T10:15:00%2B03:00&to=2026-12-01T12:00:00Z",
			size:  store.BucketHour,
			from:  time.Date(2026, 12, 1, 7, 0, 0, 0, time.UTC),
			to:    time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
		},
		{ // Exactly the longest range, not aligned to hours.
			query: "from=2026-11-01T00:30:00Z&to=2026-12-02T00:30:00Z",
			size:  store.BucketHour,
			from:  time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
			to:    time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC),
		},
		{ // Exactly 400 days, not aligned to days.
			query: "bucket=day&from=2025-01-01T12:00:00Z&to=2026-02-05T12:00:00Z",
			size:  store.BucketDay,
			from:  time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			to:    time.Date(2026, 2, 6, 0, 0, 0, 0, time.UTC),
		},
		{query: "from=2026-11-01T00:30:00Z&to=2026-12-02T00:30:01Z", err: "31 days"},
		{query: "from=2026-12-01T10:20:00Z&to=2026-12-01T10:10:00Z", err: "before"},
		{query: "to=9999-12-31T23:30:00Z", err: "to: is out of range"},
		{query: "to=0000-01-01T05:00:00Z", err: "from: is out of range"},
		{query: "bucket=week", err: "bucket"},
		{query: "from=yesterday", err: "from"},
		{query: "to=tomorrow", err: "to"},
		{query: "from=2026-12-04T12:00:00Z", err: "before"},
		{query: "from=2026-10-01T00:00:00Z", err: "31 days"},
		{query: "bucket=day&from=2025-01-01T00:00:00Z", err: "400 days"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/x?"+tc.query, nil)
			size, from, to, err := statsRange(r, now)
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("err = %v, want containing %q", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if size != tc.size || !from.Equal(tc.from) || !to.Equal(tc.to) {
				t.Errorf("got %s [%s, %s), want %s [%s, %s)", size, from, to, tc.size, tc.from, tc.to)
			}
		})
	}
}

func TestJobStats(t *testing.T) {
	avg, peak := int64(15608), int64(73400320)
	cpu := 60.65
	start := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	reader := &fakeMetrics{
		jobs: map[string]bool{"nightly-backup": true},
		stats: []store.StatsBucket{
			{Start: start, Runs: 2, Failed: 1, Late: 1, AvgDurationMs: &avg, MaxDurationMs: &avg, AvgCPUPercent: &cpu, MaxRSSBytes: &peak},
		},
	}

	rec := getMetrics(t, reader, "/api/v1/jobs/nightly-backup/stats?bucket=day&from=2026-11-19T00:00:00Z&to=2026-11-21T00:00:00Z")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if reader.statsSize != store.BucketDay || !reader.statsFrom.Equal(start.Add(-24*time.Hour)) || !reader.statsTo.Equal(start.Add(24*time.Hour)) {
		t.Errorf("reader got %s [%s, %s)", reader.statsSize, reader.statsFrom, reader.statsTo)
	}
	got := decode[apigen.JobStats](t, rec)
	if got.Bucket != apigen.Day || len(got.Items) != 1 || got.Items[0].Runs != 2 || *got.Items[0].MaxRssBytes != peak {
		t.Errorf("stats = %+v", got)
	}

	if rec := getMetrics(t, reader, "/api/v1/jobs/nightly-backup/stats?bucket=week"); rec.Code != http.StatusBadRequest {
		t.Errorf("bad bucket: status = %d, want 400", rec.Code)
	}
	if rec := getMetrics(t, reader, "/api/v1/jobs/unknown/stats"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown job: status = %d, want 404", rec.Code)
	}
}
