package store_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/monitor"
	"github.com/kewldan/Wozniak/internal/store"
)

func testDatabase(t *testing.T) string {
	t.Helper()
	base := os.Getenv("WOZNIAK_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("WOZNIAK_TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close(ctx) })

	name := fmt.Sprintf("wozniak_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
	})

	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	u.Path = "/" + name
	return u.String()
}

func startServer(t *testing.T, dsn string, specs []config.JobSpec) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}

	db := stdlib.OpenDBFromPool(pool)
	err = store.Migrate(ctx, db)
	_ = db.Close()
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := store.SyncJobs(ctx, pool, specs); err != nil {
		t.Fatalf("sync jobs: %v", err)
	}
	return pool
}

func insertRun(
	t *testing.T, pool *pgxpool.Pool, jobID string,
	seen time.Time, started, finished *time.Time, exitCode int, late bool,
) {
	t.Helper()
	var code *int16
	var duration *int64
	if finished != nil {
		c, d := int16(exitCode), int64(0)
		code, duration = &c, &d
	}
	_, err := pool.Exec(context.Background(), `
		INSERT INTO runs (
		  run_id, job_id, first_seen_at,
		  start_received_at, start_occurred_at,
		  finish_received_at, finish_occurred_at,
		  exit_code, reported_duration_ms, late
		) VALUES ($1, $2, $3, $4, $4, $5, $5, $6, $7, $8)`,
		uuid.Must(uuid.NewV7()), jobID, seen,
		started, finished, code, duration, late)
	if err != nil {
		t.Fatalf("insert run for %s: %v", jobID, err)
	}
}

func statesAt(
	t *testing.T, pool *pgxpool.Pool, now time.Time,
) map[string]monitor.JobState {
	t.Helper()
	statuses, err := store.New(pool).JobStatuses(context.Background(), now)
	if err != nil {
		t.Fatalf("job statuses: %v", err)
	}
	out := make(map[string]monitor.JobState, len(statuses))
	for _, s := range statuses {
		out[s.Job.ID] = s.State
	}
	return out
}

type want struct {
	state monitor.Status
	since time.Duration
}

func checkStates(
	t *testing.T, label string, got map[string]monitor.JobState,
	m time.Time, wants map[string]want,
) {
	t.Helper()
	if len(got) != len(wants) {
		t.Errorf("%s: got %d jobs, want %d", label, len(got), len(wants))
	}
	for id, w := range wants {
		st, ok := got[id]
		if !ok {
			t.Errorf("%s: job %s missing", label, id)
			continue
		}
		if st.State != w.state || !st.Since.Equal(m.Add(w.since)) {
			t.Errorf("%s: job %s is %s since %s, want %s since %s", label, id,
				st.State, st.Since.Sub(m), w.state, w.since)
		}
	}
}

func at(m time.Time, d time.Duration) *time.Time {
	t := m.Add(d)
	return &t
}

func TestStatesSurviveRestart(t *testing.T) {
	dsn := testDatabase(t)
	spec := func(id string) config.JobSpec {
		return config.JobSpec{
			ID:            id,
			Name:          id,
			StartInterval: 5 * time.Minute,
			MaxDuration:   time.Minute,
			StartGrace:    time.Minute,
		}
	}
	specs := []config.JobSpec{
		spec("idle"), spec("hung"), spec("ok"), spec("broken"), spec("reordered"),
	}

	pool := startServer(t, dsn, specs)
	job, err := store.New(pool).GetJob(context.Background(), "idle")
	if err != nil {
		t.Fatalf("get job: %v", err)
	}
	m := job.MonitoringSince

	minute := func(n float64) time.Duration {
		return time.Duration(n * float64(time.Minute))
	}
	insertRun(t, pool, "hung", *at(m, minute(1)), at(m, minute(1)), nil, 0, false)
	insertRun(t, pool, "ok", *at(m, minute(1)),
		at(m, minute(1)), at(m, minute(1.5)), 0, false)
	insertRun(t, pool, "broken", *at(m, minute(1)),
		at(m, minute(1)), at(m, minute(3)), 1, true)
	insertRun(t, pool, "reordered", *at(m, minute(2)),
		at(m, minute(5)), at(m, minute(2)), 0, false)
	insertRun(t, pool, "reordered", *at(m, minute(4)),
		at(m, minute(4)), at(m, minute(4)), 0, false)

	checkStates(t, "before stop", statesAt(t, pool, m.Add(minute(5.5))), m,
		map[string]want{
			"idle":      {monitor.Pending, 0},
			"hung":      {monitor.FinishOverdue, minute(2)},
			"ok":        {monitor.Succeeded, minute(1.5)},
			"broken":    {monitor.Failed, minute(3)},
			"reordered": {monitor.Succeeded, minute(4)},
		})
	pool.Close()

	pool = startServer(t, dsn, specs)
	defer pool.Close()

	job, err = store.New(pool).GetJob(context.Background(), "idle")
	if err != nil {
		t.Fatalf("get job after restart: %v", err)
	}
	if !job.MonitoringSince.Equal(m) {
		t.Fatalf("monitoring_since moved on restart: %s -> %s",
			m, job.MonitoringSince)
	}

	checkStates(t, "after restart", statesAt(t, pool, m.Add(minute(10.5))), m,
		map[string]want{
			"idle":      {monitor.StartOverdue, minute(6)},
			"hung":      {monitor.FinishOverdue, minute(2)},
			"ok":        {monitor.StartOverdue, minute(7)},
			"broken":    {monitor.StartOverdue, minute(7)},
			"reordered": {monitor.Succeeded, minute(4)},
		})
}

func TestFinishGraceIsStoredAndMovesTheDeadline(t *testing.T) {
	dsn := testDatabase(t)
	spec := func(id string, grace time.Duration) config.JobSpec {
		return config.JobSpec{
			ID:            id,
			Name:          id,
			StartInterval: 5 * time.Minute,
			MaxDuration:   time.Minute,
			StartGrace:    time.Minute,
			FinishGrace:   grace,
		}
	}

	pool := startServer(t, dsn, []config.JobSpec{
		spec("strict", 0), spec("graced", 30*time.Second),
	})
	defer pool.Close()
	ctx := context.Background()
	job, err := store.New(pool).GetJob(ctx, "graced")
	if err != nil {
		t.Fatalf("get job: %v", err)
	}
	if job.FinishGraceSeconds != 30 {
		t.Errorf("finish_grace_seconds = %d, want 30", job.FinishGraceSeconds)
	}
	m := job.MonitoringSince

	insertRun(t, pool, "strict", *at(m, time.Minute), at(m, time.Minute), nil, 0, false)
	insertRun(t, pool, "graced", *at(m, time.Minute), at(m, time.Minute), nil, 0, false)

	now := m.Add(2*time.Minute + 15*time.Second)
	checkStates(t, "with grace", statesAt(t, pool, now), m, map[string]want{
		"strict": {monitor.FinishOverdue, 2 * time.Minute},
		"graced": {monitor.Running, time.Minute},
	})

	if _, err := store.SyncJobs(ctx, pool, []config.JobSpec{
		spec("strict", 0), spec("graced", 0),
	}); err != nil {
		t.Fatalf("resync jobs: %v", err)
	}
	checkStates(t, "grace removed", statesAt(t, pool, now), m, map[string]want{
		"strict": {monitor.FinishOverdue, 2 * time.Minute},
		"graced": {monitor.FinishOverdue, 2 * time.Minute},
	})
}
