package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/store"
)

func eventSpecs() []config.JobSpec {
	spec := func(id string) config.JobSpec {
		return config.JobSpec{ID: id, Name: id, StartInterval: 5 * time.Minute, MaxDuration: time.Minute, StartGrace: time.Minute}
	}
	return []config.JobSpec{spec("a"), spec("b")}
}

func startEvent(runID uuid.UUID, jobID string) store.EventInput {
	return store.EventInput{
		RunID:      runID,
		JobID:      jobID,
		Type:       "start",
		OccurredAt: time.Now().UTC(),
		Payload:    []byte(`{}`),
	}
}

func finishEvent(runID uuid.UUID, jobID string) store.EventInput {
	code, duration := int16(0), int64(10)
	return store.EventInput{
		RunID:      runID,
		JobID:      jobID,
		Type:       "finish",
		OccurredAt: time.Now().UTC(),
		ExitCode:   &code,
		DurationMs: &duration,
		Payload:    []byte(`{}`),
	}
}

func TestRecordEventConcurrentFirstEvents(t *testing.T) {
	pool := startServer(t, testDatabase(t), eventSpecs())
	events := store.NewEventService(pool)
	ctx := context.Background()

	for range 10 {
		runID := uuid.Must(uuid.NewV7())
		inputs := []store.EventInput{
			startEvent(runID, "a"), startEvent(runID, "a"),
			finishEvent(runID, "a"), finishEvent(runID, "a"),
		}
		receipts := make([]store.EventReceipt, len(inputs))
		errs := make([]error, len(inputs))
		var wg sync.WaitGroup
		for i, in := range inputs {
			wg.Go(func() { receipts[i], errs[i] = events.RecordEvent(ctx, in) })
		}
		wg.Wait()

		stored := 0
		for i, err := range errs {
			if err != nil {
				t.Fatalf("run %s event %d: %v", runID, i, err)
			}
			if !receipts[i].Duplicate {
				stored++
			}
		}
		if stored != 2 {
			t.Fatalf("run %s: %d events stored, want 2 (one start, one finish)", runID, stored)
		}
	}
}

func TestRecordEventRunJobMismatch(t *testing.T) {
	pool := startServer(t, testDatabase(t), eventSpecs())
	events := store.NewEventService(pool)
	ctx := context.Background()
	runID := uuid.Must(uuid.NewV7())

	if _, err := events.RecordEvent(ctx, startEvent(runID, "a")); err != nil {
		t.Fatalf("start: %v", err)
	}
	_, err := events.RecordEvent(ctx, finishEvent(runID, "b"))
	if !errors.Is(err, store.ErrRunJobMismatch) {
		t.Fatalf("finish for another job: err = %v, want ErrRunJobMismatch", err)
	}
	run, err := store.New(pool).GetRun(ctx, runID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if run.JobID != "a" || run.FinishReceivedAt != nil {
		t.Fatalf("run changed: job %q, finish %v", run.JobID, run.FinishReceivedAt)
	}
}

func TestRecordEventDuplicateKeepsFirstReceivedAt(t *testing.T) {
	pool := startServer(t, testDatabase(t), eventSpecs())
	events := store.NewEventService(pool)
	ctx := context.Background()
	runID := uuid.Must(uuid.NewV7())

	first, err := events.RecordEvent(ctx, startEvent(runID, "a"))
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	time.Sleep(10 * time.Millisecond)
	again, err := events.RecordEvent(ctx, startEvent(runID, "a"))
	if err != nil {
		t.Fatalf("repeated start: %v", err)
	}
	if !again.Duplicate {
		t.Fatal("repeated start is not a duplicate")
	}
	if !again.ReceivedAt.Equal(first.ReceivedAt.Truncate(time.Microsecond)) {
		t.Fatalf("duplicate received_at = %s, want first %s", again.ReceivedAt, first.ReceivedAt)
	}
}
