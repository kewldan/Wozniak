package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/monitor"
	"github.com/kewldan/Wozniak/internal/store"
)

func TestNotificationsPersistAndCaptureFastRuns(t *testing.T) {
	ctx := context.Background()
	pool := startServer(t, testDatabase(t), []config.JobSpec{{ID: "test-job", Name: "Test", StartInterval: time.Hour, MaxDuration: time.Minute}})
	defer pool.Close()

	// These executions finish between deadline checks.
	recorder := store.NewEventService(pool).WithNotifications()
	for _, code := range []int16{1, 1, 0} {
		duration := int64(100)
		run := uuid.Must(uuid.NewV7())
		for _, kind := range []string{"start", "finish", "finish"} {
			_, err := recorder.RecordEvent(ctx, store.EventInput{
				RunID: run, JobID: "test-job", Type: kind, OccurredAt: time.Now().UTC(),
				ExitCode: &code, DurationMs: &duration, Payload: []byte("{}"),
			})
			if err != nil {
				t.Fatal(err)
			}
		}
	}

	// A new queue reader sees the persistent outbox.
	q := store.New(pool)
	for _, want := range []monitor.Status{monitor.Failed, monitor.Succeeded} {
		n, err := q.PeekNotification(ctx)
		if err != nil || n.Status != want || n.JobID != "test-job" {
			t.Fatalf("notification = %+v, %v; want %s", n, err, want)
		}
		dispatchNotification(t, ctx, q, n.ID)
	}
	if _, err := q.PeekNotification(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("outbox should be empty, got %v", err)
	}

	now := time.Now().UTC()
	states := []monitor.Status{monitor.FinishOverdue, monitor.Running, monitor.FinishOverdue, monitor.StartOverdue, monitor.Succeeded}
	for i, state := range states {
		status := store.JobStatus{Job: store.Job{ID: "test-job"}, State: monitor.JobState{State: state}}
		if err := q.ObserveNotifications(ctx, now.Add(time.Duration(i+1)*time.Second), []store.JobStatus{status}); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []monitor.Status{monitor.FinishOverdue, monitor.StartOverdue, monitor.Succeeded} {
		n, err := q.PeekNotification(ctx)
		if err != nil || n.Status != want {
			t.Fatalf("notification = %+v, %v; want %s", n, err, want)
		}
		dispatchNotification(t, ctx, q, n.ID)
	}
	if _, err := q.PeekNotification(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("outbox should be empty, got %v", err)
	}
}

func dispatchNotification(t *testing.T, ctx context.Context, q *store.Queries, id int64) {
	t.Helper()
	started, err := q.BeginNotification(ctx, id)
	if err != nil || !started {
		t.Fatalf("dispatch started = %v, %v", started, err)
	}
	if err := q.FinishNotification(ctx, id); err != nil {
		t.Fatal(err)
	}
}

func TestNotificationSurvivesRestartBeforeDispatch(t *testing.T) {
	ctx := t.Context()
	pool := startServer(t, testDatabase(t), []config.JobSpec{{ID: "test-job", Name: "Test", StartInterval: time.Hour, MaxDuration: time.Minute}})
	defer pool.Close()

	worker := store.New(pool)
	status := store.JobStatus{Job: store.Job{ID: "test-job"}, State: monitor.JobState{State: monitor.Failed}}
	if err := worker.ObserveNotifications(ctx, time.Now(), []store.JobStatus{status}); err != nil {
		t.Fatal(err)
	}
	pending, err := worker.PeekNotification(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// Replace the worker after preparing the notification but before recording dispatch.
	restarted := store.New(pool)
	recovered, err := restarted.PeekNotification(ctx)
	if err != nil || recovered != pending {
		t.Fatalf("after restart = %+v, %v; want %+v", recovered, err, pending)
	}
	if started, err := restarted.BeginNotification(ctx, recovered.ID); err != nil || !started {
		t.Fatalf("dispatch started = %v, %v", started, err)
	}
	// A second interruption after the durable boundary leaves delivery ambiguous.
	anotherWorker := store.New(pool)
	if _, err := anotherWorker.PeekNotification(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("unconfirmed dispatch unexpectedly offered again: %v", err)
	}
	if started, err := anotherWorker.BeginNotification(ctx, recovered.ID); err != nil || started {
		t.Fatalf("second dispatch started = %v, %v", started, err)
	}
	if err := restarted.RetryNotification(ctx, recovered.ID, 0); err != nil {
		t.Fatal(err)
	}
	if got, err := anotherWorker.PeekNotification(ctx); err != nil || got != recovered {
		t.Fatalf("confirmed retry = %+v, %v; want %+v", got, err, recovered)
	}
}

func TestNotificationQueueFailureDoesNotRollBackRun(t *testing.T) {
	ctx := t.Context()
	pool := startServer(t, testDatabase(t), []config.JobSpec{{ID: "test-job", Name: "Test", StartInterval: time.Hour, MaxDuration: time.Minute}})
	defer pool.Close()
	if _, err := pool.Exec(ctx, "ALTER TABLE telegram_outbox RENAME TO unavailable_outbox"); err != nil {
		t.Fatal(err)
	}

	recorder := store.NewEventService(pool).WithNotifications()
	run := uuid.Must(uuid.NewV7())
	code, duration := int16(1), int64(100)
	for _, kind := range []string{"start", "finish"} {
		receipt, err := recorder.RecordEvent(ctx, store.EventInput{
			RunID: run, JobID: "test-job", Type: kind, OccurredAt: time.Now().UTC(),
			ExitCode: &code, DurationMs: &duration, Payload: []byte("{}"),
		})
		if err != nil || receipt.Duplicate {
			t.Fatalf("record %s = %+v, %v", kind, receipt, err)
		}
	}
	saved, err := store.New(pool).GetRun(ctx, run)
	if err != nil || saved.StartReceivedAt == nil || saved.FinishReceivedAt == nil || saved.ExitCode == nil || *saved.ExitCode != code {
		t.Fatalf("persisted run = %+v, %v", saved, err)
	}
	var events int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM events WHERE run_id = $1", run).Scan(&events); err != nil || events != 2 {
		t.Fatalf("stored events = %d, %v; want 2", events, err)
	}
}

func TestPruneNotificationsKeepsPendingAndRecentAttempts(t *testing.T) {
	ctx := t.Context()
	pool := startServer(t, testDatabase(t), []config.JobSpec{{ID: "test-job", Name: "Test", StartInterval: time.Hour, MaxDuration: time.Minute}})
	defer pool.Close()

	// Both attempted rows are excluded from dispatch. The older one expires;
	// an even older pending message still needs a delivery attempt.
	if _, err := pool.Exec(ctx, `
INSERT INTO telegram_outbox (job_id, status, ready_at, dispatch_started_at)
VALUES ('test-job', 'failed', now() - INTERVAL '10 days', now() - INTERVAL '8 days'),
       ('test-job', 'failed', now() - INTERVAL '10 days', now() - INTERVAL '6 days'),
       ('test-job', 'failed', now() - INTERVAL '10 days', NULL)`); err != nil {
		t.Fatal(err)
	}
	q := store.New(pool)
	if err := q.PruneNotifications(ctx, time.Now().Add(-7*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	var pending, recent, expired int
	if err := pool.QueryRow(ctx, `
SELECT count(*) FILTER (WHERE dispatch_started_at IS NULL),
       count(*) FILTER (WHERE dispatch_started_at >= now() - INTERVAL '7 days'),
       count(*) FILTER (WHERE dispatch_started_at < now() - INTERVAL '7 days')
FROM telegram_outbox`).Scan(&pending, &recent, &expired); err != nil {
		t.Fatal(err)
	}
	if pending != 1 || recent != 1 || expired != 0 {
		t.Fatalf("pending = %d, recent = %d, expired = %d; want 1, 1, 0", pending, recent, expired)
	}
}
