package store_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/monitor"
	"github.com/kewldan/Wozniak/internal/store"
)

func notifySpec() config.JobSpec {
	return config.JobSpec{ID: "test-job", Name: "Test", StartInterval: time.Hour, MaxDuration: time.Minute}
}

func notifyPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := startServer(t, testDatabase(t), []config.JobSpec{notifySpec()})
	t.Cleanup(pool.Close)
	return pool
}

func recordRun(t *testing.T, events *store.EventService, id uuid.UUID, kind string, code int16) {
	t.Helper()
	duration := int64(100)
	if _, err := events.RecordEvent(t.Context(), store.EventInput{
		RunID: id, JobID: "test-job", Type: kind, OccurredAt: time.Now().UTC(),
		ExitCode: &code, DurationMs: &duration, Payload: []byte("{}"),
	}); err != nil {
		t.Fatal(err)
	}
}

func observeNow(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	statuses, err := store.New(pool).JobStatuses(t.Context(), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.NewNotificationObserver(pool).Observe(t.Context(), statuses); err != nil {
		t.Fatal(err)
	}
}

// shiftBack moves everything the database knows into the past instead of
// waiting for deadlines.
func shiftBack(t *testing.T, pool *pgxpool.Pool, by time.Duration) {
	t.Helper()
	for _, query := range []string{
		"UPDATE jobs SET monitoring_since = monitoring_since - $1::interval",
		"UPDATE runs SET first_seen_at = first_seen_at - $1::interval, start_received_at = start_received_at - $1::interval, finish_received_at = finish_received_at - $1::interval",
		"UPDATE job_notification_state SET problem_since = problem_since - $1::interval",
	} {
		if _, err := pool.Exec(t.Context(), query, by); err != nil {
			t.Fatal(err)
		}
	}
}

// takeAlerts empties the outbox and returns the announced statuses in order.
func takeAlerts(t *testing.T, pool *pgxpool.Pool) []monitor.Status {
	t.Helper()
	q := store.New(pool)
	alerts := []monitor.Status{}
	for {
		n, err := q.PeekNotification(t.Context())
		if errors.Is(err, store.ErrNoNotification) {
			return alerts
		}
		if err != nil {
			t.Fatal(err)
		}
		alerts = append(alerts, n.Status)
		dispatchNotification(t, t.Context(), q, n.ID)
	}
}

func wantAlerts(t *testing.T, label string, pool *pgxpool.Pool, want ...monitor.Status) {
	t.Helper()
	if got := takeAlerts(t, pool); !slices.Equal(got, want) {
		t.Fatalf("%s: alerts = %v, want %v", label, got, want)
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

func TestNotificationsCaptureFastRuns(t *testing.T) {
	pool := notifyPool(t)
	events := store.NewEventService(pool).WithNotifications()
	var failed uuid.UUID
	for i, code := range []int16{3, 1, 0} {
		id := uuid.Must(uuid.NewV7())
		if i == 0 {
			failed = id
		}
		for _, kind := range []string{"start", "finish", "finish"} {
			recordRun(t, events, id, kind, code)
		}
	}
	n, err := store.New(pool).PeekNotification(t.Context())
	if err != nil || n.JobName != "Test" || n.RunID == nil || *n.RunID != failed || n.ExitCode == nil || *n.ExitCode != 3 || n.Since == nil {
		t.Fatalf("notification = %+v, %v; want the details of the first failure", n, err)
	}
	wantAlerts(t, "fast runs", pool, monitor.Failed, monitor.Succeeded)
}

func TestNotificationLifecycle(t *testing.T) {
	pool := notifyPool(t)
	events := store.NewEventService(pool).WithNotifications()

	observeNow(t, pool)
	wantAlerts(t, "new job", pool)
	shiftBack(t, pool, 2*time.Hour)
	observeNow(t, pool)
	observeNow(t, pool)
	wantAlerts(t, "missed start", pool, monitor.StartOverdue)

	hung := uuid.Must(uuid.NewV7())
	recordRun(t, events, hung, "start", 0)
	observeNow(t, pool)
	wantAlerts(t, "running proves nothing", pool)
	shiftBack(t, pool, 5*time.Minute)
	observeNow(t, pool)
	wantAlerts(t, "missing finish", pool, monitor.FinishOverdue)
	recordRun(t, events, hung, "finish", 0)
	observeNow(t, pool)
	wantAlerts(t, "late finish", pool, monitor.Succeeded)

	older, latest := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	recordRun(t, events, older, "start", 0)
	recordRun(t, events, latest, "start", 0)
	recordRun(t, events, older, "finish", 1)
	observeNow(t, pool)
	wantAlerts(t, "older run failed", pool, monitor.Failed)
	recordRun(t, events, latest, "finish", 0)
	observeNow(t, pool)
	wantAlerts(t, "latest run succeeded", pool, monitor.Succeeded)
}

func TestNotificationsAfterConfigurationChanges(t *testing.T) {
	pool := notifyPool(t)
	ctx := t.Context()
	events := store.NewEventService(pool).WithNotifications()
	sync := func(specs ...config.JobSpec) {
		t.Helper()
		if _, err := store.SyncJobs(ctx, pool, specs); err != nil {
			t.Fatal(err)
		}
	}
	other := notifySpec()
	other.ID = "other"

	run := uuid.Must(uuid.NewV7())
	recordRun(t, events, run, "start", 0)
	recordRun(t, events, run, "finish", 0)
	shiftBack(t, pool, 2*time.Hour)
	observeNow(t, pool)
	wantAlerts(t, "missed start", pool, monitor.StartOverdue)

	longer := notifySpec()
	longer.StartInterval = 24 * time.Hour
	sync(longer)
	observeNow(t, pool)
	wantAlerts(t, "a longer interval is not a recovery", pool)
	sync(notifySpec())
	observeNow(t, pool)
	// Leave this alert in the queue: it must go away with the job.

	open := uuid.Must(uuid.NewV7())
	recordRun(t, events, open, "start", 0)
	sync(other)
	wantAlerts(t, "removed job", pool)
	shiftBack(t, pool, 2*time.Hour)
	sync(other, notifySpec())
	observeNow(t, pool)
	wantAlerts(t, "returned job with an abandoned run", pool, monitor.StartOverdue) // Only "other".
	shiftBack(t, pool, 2*time.Hour)
	observeNow(t, pool)
	wantAlerts(t, "returned job misses a start again", pool, monitor.StartOverdue)
}

// The checker may have read a state just before an event changed it.
func TestObserverIgnoresStaleStates(t *testing.T) {
	pool := notifyPool(t)
	ctx := t.Context()
	events := store.NewEventService(pool).WithNotifications()
	observer := store.NewNotificationObserver(pool)

	run := uuid.Must(uuid.NewV7())
	recordRun(t, events, run, "start", 0)
	shiftBack(t, pool, 5*time.Minute)
	observeNow(t, pool)
	wantAlerts(t, "missing finish", pool, monitor.FinishOverdue)

	stale, err := store.New(pool).JobStatuses(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	recordRun(t, events, run, "finish", 0)
	if err := observer.Observe(ctx, stale); err != nil {
		t.Fatal(err)
	}
	observeNow(t, pool)
	wantAlerts(t, "late finish seen once", pool, monitor.Succeeded)

	// The same while the event is not committed yet: the observer must wait.
	stale, err = store.New(pool).JobStatuses(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	stale[0].State.State = monitor.FinishOverdue
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.New(tx).GetJobForNotification(ctx, "test-job"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "UPDATE runs SET exit_code = 1, finish_received_at = now()"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- observer.Observe(ctx, stale) }()
	select {
	case err := <-done:
		t.Fatalf("Observe() = %v before the event was committed", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	wantAlerts(t, "committed failure", pool, monitor.Failed)
}

func TestObserverAndEventsConcurrently(t *testing.T) {
	pool := notifyPool(t)
	events := store.NewEventService(pool).WithNotifications()
	observer := store.NewNotificationObserver(pool)
	ctx := t.Context()

	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				statuses, err := store.New(pool).JobStatuses(ctx, time.Now().UTC())
				if err == nil {
					err = observer.Observe(ctx, statuses)
				}
				if err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	const runs = 60
	var want []monitor.Status
	for i := range runs {
		// Finishes without a start: the old state is a problem or a success,
		// the case where a stale state used to be announced again.
		code := int16((i + 1) % 2)
		recordRun(t, events, uuid.Must(uuid.NewV7()), "finish", code)
		want = append(want, map[int16]monitor.Status{0: monitor.Succeeded, 1: monitor.Failed}[code])
	}
	close(stop)
	wg.Wait()
	wantAlerts(t, "alternating runs", pool, want...)
}

func TestNotificationSurvivesRestartBeforeDispatch(t *testing.T) {
	ctx := t.Context()
	pool := notifyPool(t)
	recordRun(t, store.NewEventService(pool).WithNotifications(), uuid.Must(uuid.NewV7()), "finish", 1)

	pending, err := store.New(pool).PeekNotification(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Replace the worker after preparing the notification but before recording dispatch.
	restarted := store.New(pool)
	recovered, err := restarted.PeekNotification(ctx)
	if err != nil || recovered.ID != pending.ID {
		t.Fatalf("after restart = %+v, %v; want %+v", recovered, err, pending)
	}
	if started, err := restarted.BeginNotification(ctx, recovered.ID); err != nil || !started {
		t.Fatalf("dispatch started = %v, %v", started, err)
	}
	// A second interruption after the durable boundary leaves delivery ambiguous.
	anotherWorker := store.New(pool)
	if _, err := anotherWorker.PeekNotification(ctx); !errors.Is(err, store.ErrNoNotification) {
		t.Fatalf("unconfirmed dispatch unexpectedly offered again: %v", err)
	}
	if started, err := anotherWorker.BeginNotification(ctx, recovered.ID); err != nil || started {
		t.Fatalf("second dispatch started = %v, %v", started, err)
	}
	attempts := store.NotificationAttempts{Unsent: 2, Unconfirmed: 1}
	if err := restarted.RetryNotification(ctx, recovered.ID, time.Hour, attempts); err != nil {
		t.Fatal(err)
	}
	if _, err := anotherWorker.PeekNotification(ctx); !errors.Is(err, store.ErrNoNotification) {
		t.Fatalf("message offered before its pause ended: %v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE telegram_outbox SET ready_at = now()"); err != nil {
		t.Fatal(err)
	}
	if got, err := anotherWorker.PeekNotification(ctx); err != nil || got.ID != recovered.ID || got.Attempts != attempts {
		t.Fatalf("retry = %+v, %v; want %+v with its attempts", got, err, recovered)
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
