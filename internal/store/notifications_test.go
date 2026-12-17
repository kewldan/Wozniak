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
		n, err := q.TakeNotification(ctx)
		if err != nil || n.Status != want || n.JobID != "test-job" {
			t.Fatalf("notification = %+v, %v; want %s", n, err, want)
		}
	}
	if _, err := q.TakeNotification(ctx); !errors.Is(err, pgx.ErrNoRows) {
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
		n, err := q.TakeNotification(ctx)
		if err != nil || n.Status != want {
			t.Fatalf("notification = %+v, %v; want %s", n, err, want)
		}
	}
	if _, err := q.TakeNotification(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("outbox should be empty, got %v", err)
	}
}
