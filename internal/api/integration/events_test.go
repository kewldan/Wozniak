package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/store"
)

func int16Ptr(value int16) *int16 { return &value }

func int64Ptr(value int64) *int64 { return &value }

func stringPtr(value string) *string { return &value }

func startInput(runID uuid.UUID, occurredAt time.Time) store.EventInput {
	return store.EventInput{
		RunID:      runID,
		JobID:      testJobID,
		Type:       "start",
		OccurredAt: occurredAt,
		Host:       stringPtr("vm-01"),
		Payload:    []byte(`{"type":"start"}`),
	}
}

func finishInput(runID uuid.UUID, occurredAt time.Time, exitCode int16, durationMs int64) store.EventInput {
	return store.EventInput{
		RunID:      runID,
		JobID:      testJobID,
		Type:       "finish",
		OccurredAt: occurredAt,
		Host:       stringPtr("vm-01"),
		ExitCode:   int16Ptr(exitCode),
		DurationMs: int64Ptr(durationMs),
		Payload:    []byte(`{"type":"finish"}`),
	}
}

func TestEventIngestionStoresRun(t *testing.T) {
	pool := openPool(t, testJobs())
	ctx := context.Background()
	events := store.NewEventService(pool)
	queries := store.New(pool)

	runID := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()

	receipt, err := events.RecordEvent(ctx, startInput(runID, now.Add(-90*time.Second)))
	if err != nil {
		t.Fatalf("record start: %v", err)
	}
	if receipt.Duplicate {
		t.Error("start was marked as a duplicate")
	}

	receipt, err = events.RecordEvent(ctx, finishInput(runID, now, 0, 41000))
	if err != nil {
		t.Fatalf("record finish: %v", err)
	}
	if receipt.Duplicate {
		t.Error("finish was marked as a duplicate")
	}

	run, err := queries.PanelRun(ctx, runID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if run.StartReceivedAt == nil || run.FinishReceivedAt == nil {
		t.Fatal("run must keep both events")
	}
	if run.ExitCode == nil || *run.ExitCode != 0 {
		t.Errorf("exit code = %v, want 0", run.ExitCode)
	}
	if run.ReportedDurationMs == nil || *run.ReportedDurationMs != 41000 {
		t.Errorf("duration = %v, want 41000", run.ReportedDurationMs)
	}
	if run.Late {
		t.Error("late = true for an on-time finish")
	}
	if total := count(t, pool, "SELECT count(*) FROM runs"); total != 1 {
		t.Errorf("runs = %d, want 1", total)
	}
}

func TestEventIngestionIgnoresRepeatedEvent(t *testing.T) {
	pool := openPool(t, testJobs())
	ctx := context.Background()
	events := store.NewEventService(pool)

	runID := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()

	if _, err := events.RecordEvent(ctx, startInput(runID, now)); err != nil {
		t.Fatalf("record start: %v", err)
	}
	if _, err := events.RecordEvent(ctx, finishInput(runID, now, 2, 5000)); err != nil {
		t.Fatalf("record finish: %v", err)
	}

	receipt, err := events.RecordEvent(ctx, finishInput(runID, now.Add(time.Second), 2, 5000))
	if err != nil {
		t.Fatalf("record repeated finish: %v", err)
	}
	if !receipt.Duplicate {
		t.Error("repeated finish must be reported as a duplicate")
	}

	if total := count(t, pool, "SELECT count(*) FROM runs"); total != 1 {
		t.Errorf("runs = %d, want 1", total)
	}
	if total := count(t, pool, "SELECT count(*) FROM events"); total != 3 {
		t.Errorf("events = %d, want 3: the raw log keeps duplicates", total)
	}
}

func TestEventIngestionFinishBeforeStart(t *testing.T) {
	pool := openPool(t, testJobs())
	ctx := context.Background()
	events := store.NewEventService(pool)
	queries := store.New(pool)

	runID := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()

	if _, err := events.RecordEvent(ctx, finishInput(runID, now, 1, 1000)); err != nil {
		t.Fatalf("record finish: %v", err)
	}
	if _, err := events.RecordEvent(ctx, startInput(runID, now.Add(time.Minute))); err != nil {
		t.Fatalf("record late start: %v", err)
	}

	run, err := queries.PanelRun(ctx, runID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if run.StartReceivedAt == nil || run.FinishReceivedAt == nil {
		t.Fatal("run must assemble both events regardless of the order")
	}
	if !run.FirstSeenAt.Equal(*run.FinishReceivedAt) {
		t.Errorf("first_seen_at = %v, want the finish time %v", run.FirstSeenAt, *run.FinishReceivedAt)
	}
	if run.Late {
		t.Error("late must stay false: there was no start when the finish arrived")
	}
	if run.ExitCode == nil || *run.ExitCode != 1 {
		t.Errorf("exit code = %v, want 1", run.ExitCode)
	}
}

func TestEventIngestionMarksLateFinish(t *testing.T) {
	specs := []config.JobSpec{{
		ID:            testJobID,
		Name:          "Fast job",
		StartInterval: time.Hour,
		MaxDuration:   time.Second,
		StartGrace:    time.Minute,
	}}
	pool := openPool(t, specs)
	ctx := context.Background()
	events := store.NewEventService(pool)
	queries := store.New(pool)

	runID := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()

	if _, err := events.RecordEvent(ctx, startInput(runID, now)); err != nil {
		t.Fatalf("record start: %v", err)
	}

	time.Sleep(1100 * time.Millisecond)

	if _, err := events.RecordEvent(ctx, finishInput(runID, now.Add(2*time.Second), 0, 1100)); err != nil {
		t.Fatalf("record finish: %v", err)
	}

	run, err := queries.PanelRun(ctx, runID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	if !run.Late {
		t.Error("late = false, want true: the finish came after max_duration")
	}
}
