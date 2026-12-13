package store_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/store"
)

const lockNotAvailable = "55P03"

func record(
	t *testing.T, pool *pgxpool.Pool, in store.EventInput,
) store.EventReceipt {
	t.Helper()
	if in.Payload == nil {
		in.Payload = []byte(`{}`)
	}
	receipt, err := store.NewEventService(pool).RecordEvent(context.Background(), in)
	if err != nil {
		t.Fatalf("record %s of %s: %v", in.Type, in.RunID, err)
	}
	return receipt
}

func finish(
	runID uuid.UUID, jobID string, exitCode int16, durationMs int64,
	res *store.ResourceUsage,
) store.EventInput {
	return store.EventInput{
		RunID: runID, JobID: jobID, Type: "finish", OccurredAt: time.Now(),
		ExitCode: &exitCode, DurationMs: &durationMs, Resources: res,
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestRunMetricsStored(t *testing.T) {
	dsn := testDatabase(t)
	ctx := context.Background()
	spec := func(id string) config.JobSpec {
		return config.JobSpec{
			ID: id, Name: id, StartInterval: time.Hour,
			MaxDuration: time.Minute, StartGrace: time.Minute,
		}
	}
	pool := startServer(t, dsn, []config.JobSpec{spec("heavy"), spec("light")})
	defer pool.Close()
	q := store.New(pool)

	usage := &store.ResourceUsage{
		CPUTimeMs: 9120, PeakRSSBytes: 73400320, SampleIntervalMs: 5000,
		Samples: []store.ResourceSample{
			{OffsetMs: 5001, CPUTimeMs: 2950, RSSBytes: 41943040},
			{OffsetMs: 10003, CPUTimeMs: 6010, RSSBytes: 73400320},
			{OffsetMs: 15004, CPUTimeMs: 9100, RSSBytes: 52428800},
		},
	}

	withStart := uuid.Must(uuid.NewV7())
	started := record(t, pool, store.EventInput{
		RunID: withStart, JobID: "heavy", Type: "start", OccurredAt: time.Now(),
	})
	record(t, pool, finish(withStart, "heavy", 0, 15608, usage))
	again := *usage
	again.CPUTimeMs, again.Samples = 1, usage.Samples[:1]
	if r := record(t, pool, finish(withStart, "heavy", 0, 15608, &again)); !r.Duplicate {
		t.Fatal("repeated finish was not a duplicate")
	}

	m, err := q.RunMetrics(ctx, withStart)
	if err != nil {
		t.Fatalf("run metrics: %v", err)
	}
	if m.Resources == nil || m.Resources.CpuTimeMs != 9120 || len(m.Samples) != 3 {
		t.Fatalf("metrics = %+v, want the first finish only", m)
	}
	for i, want := range []float64{58.99, 61.18, 61.79} {
		s := m.Samples[i]
		if !near(s.CpuPercent, want) {
			t.Errorf("sample %d cpu = %.2f, want %.2f", i, s.CpuPercent, want)
		}
		wantAt := started.ReceivedAt.Add(time.Duration(s.OffsetMs) * time.Millisecond).Truncate(time.Microsecond)
		if !s.At.Equal(wantAt) {
			t.Errorf("sample %d at = %s, want %s", i, s.At, wantAt)
		}
	}

	finishOnly := uuid.Must(uuid.NewV7())
	finished := record(t, pool, finish(finishOnly, "heavy", 3, 20000, &store.ResourceUsage{
		CPUTimeMs: 100, PeakRSSBytes: 1 << 20, SampleIntervalMs: 1000,
		Samples: []store.ResourceSample{{OffsetMs: 1000, CPUTimeMs: 100, RSSBytes: 1 << 20}},
	}))
	m, err = q.RunMetrics(ctx, finishOnly)
	if err != nil {
		t.Fatalf("run metrics: %v", err)
	}
	wantAt := finished.ReceivedAt.Add(-19 * time.Second).Truncate(time.Microsecond)
	if len(m.Samples) != 1 || !m.Samples[0].At.Equal(wantAt) {
		t.Errorf("finish-only sample = %+v, want at %s", m.Samples, wantAt)
	}

	bare := uuid.Must(uuid.NewV7())
	record(t, pool, finish(bare, "heavy", 0, 50, nil))
	m, err = q.RunMetrics(ctx, bare)
	if err != nil || m.Resources != nil || len(m.Samples) != 0 {
		t.Errorf("run without resources = %+v, %v", m, err)
	}
	if _, err := q.RunMetrics(ctx, uuid.Must(uuid.NewV7())); err != store.ErrRunNotFound {
		t.Errorf("unknown run error = %v, want ErrRunNotFound", err)
	}

	trend, err := q.JobTrend(ctx, "heavy", 10)
	if err != nil {
		t.Fatalf("trend: %v", err)
	}
	if len(trend) != 3 || trend[0].RunID != withStart || trend[2].RunID != bare {
		t.Fatalf("trend = %+v, want oldest first", trend)
	}
	if *trend[0].CpuTimeMs != 9120 || *trend[0].PeakRssBytes != 73400320 ||
		trend[1].ExitCode != 3 || trend[2].CpuTimeMs != nil {
		t.Errorf("trend values = %+v", trend)
	}
	if last, _ := q.JobTrend(ctx, "heavy", 1); len(last) != 1 || last[0].RunID != bare {
		t.Errorf("trend limit 1 = %+v, want the latest run", last)
	}
	if empty, _ := q.JobTrend(ctx, "light", 10); len(empty) != 0 {
		t.Errorf("light trend = %+v, want empty", empty)
	}

	now := time.Now().UTC()
	check := func(label string, size store.BucketSize) {
		t.Helper()
		step := size.Duration()
		from := now.Add(-step).Truncate(step)
		to := now.Truncate(step).Add(2 * step)
		buckets, err := q.JobStats(ctx, "heavy", size, from, to)
		if err != nil {
			t.Fatalf("%s: stats: %v", label, err)
		}
		var runs, failed int
		var peak int64
		var cpu float64
		for _, b := range buckets {
			runs += b.Runs
			failed += b.Failed
			if b.MaxRSSBytes != nil && *b.MaxRSSBytes > peak {
				peak = *b.MaxRSSBytes
			}
			if b.AvgCPUPercent != nil {
				cpu = *b.AvgCPUPercent
			}
		}
		if runs != 3 || failed != 1 || peak != 73400320 {
			t.Errorf("%s: runs=%d failed=%d peak=%d, want 3, 1, 73400320 (%s)",
				label, runs, failed, peak, dump(buckets))
		}
		if len(buckets) == 1 && !near(cpu, (58.99+61.18+61.79+10)/4) {
			t.Errorf("%s: avg cpu = %.2f", label, cpu)
		}
	}
	check("hour, real time", store.BucketHour)
	check("day, real time", store.BucketDay)

	for _, view := range []string{"run_samples_hourly", "run_samples_daily"} {
		refreshAggregate(t, pool, view)
	}
	check("hour, materialized", store.BucketHour)
	check("day, materialized", store.BucketDay)
}

func refreshAggregate(t *testing.T, pool *pgxpool.Pool, view string) {
	t.Helper()
	query := fmt.Sprintf("CALL refresh_continuous_aggregate('%s', NULL, NULL)", view)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		_, err := pool.Exec(context.Background(), query)
		if err == nil {
			return
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != lockNotAvailable || time.Now().After(deadline) {
			t.Fatalf("refresh %s: %v", view, err)
		}
	}
}

func dump(buckets []store.StatsBucket) string {
	out := ""
	for _, b := range buckets {
		out += fmt.Sprintf("{%s runs=%d", b.Start.Format(time.RFC3339), b.Runs)
		if b.MaxRSSBytes != nil {
			out += fmt.Sprintf(" rss=%d cpu=%.2f", *b.MaxRSSBytes, *b.AvgCPUPercent)
		}
		out += "} "
	}
	return out
}
