package store

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/monitor"
)

func TestApplyEventMarksLateFinish(t *testing.T) {
	runID := uuid.MustParse("019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61")
	startedAt := time.Date(2026, 11, 20, 3, 0, 0, 0, time.UTC)
	settings := monitor.Settings{MaxDuration: time.Second}
	host := "vm-01"
	exitCode := int16(0)
	durationMs := int64(161495)

	row, applied, err := applyEvent(Run{}, EventInput{
		RunID:      runID,
		JobID:      "nightly-backup",
		Type:       "start",
		OccurredAt: startedAt,
		Host:       &host,
	}, settings, startedAt)
	if err != nil {
		t.Fatalf("applyEvent(start) error = %v", err)
	}
	if !applied {
		t.Fatal("start was not applied")
	}
	if row.Late {
		t.Error("late = true right after the start")
	}
	if !row.FirstSeenAt.Equal(startedAt) {
		t.Errorf("first_seen_at = %v, want %v", row.FirstSeenAt, startedAt)
	}

	finishedAt := startedAt.Add(2 * time.Second)

	row, applied, err = applyEvent(row, EventInput{
		RunID:      runID,
		JobID:      "nightly-backup",
		Type:       "finish",
		OccurredAt: finishedAt,
		ExitCode:   &exitCode,
		DurationMs: &durationMs,
	}, settings, finishedAt)
	if err != nil {
		t.Fatalf("applyEvent(finish) error = %v", err)
	}
	if !applied {
		t.Fatal("finish was not applied")
	}
	if !row.Late {
		t.Error("late = false, want true: finish came 2s after the start with max_duration 1s")
	}
	if row.ExitCode == nil || *row.ExitCode != exitCode {
		t.Errorf("exit code = %v, want %d", row.ExitCode, exitCode)
	}
	if row.ReportedDurationMs == nil || *row.ReportedDurationMs != durationMs {
		t.Errorf("duration = %v, want %d", row.ReportedDurationMs, durationMs)
	}

	repeated, applied, err := applyEvent(row, EventInput{
		RunID:      runID,
		JobID:      "nightly-backup",
		Type:       "finish",
		OccurredAt: finishedAt.Add(time.Second),
		ExitCode:   &exitCode,
		DurationMs: &durationMs,
	}, settings, finishedAt.Add(time.Second))
	if err != nil {
		t.Fatalf("applyEvent(repeated finish) error = %v", err)
	}
	if applied {
		t.Error("repeated finish was applied, want no change")
	}
	if repeated.Late != row.Late {
		t.Errorf("late changed on a repeated finish: %v -> %v", row.Late, repeated.Late)
	}
}

func TestApplyEventFinishWithoutStartIsNotLate(t *testing.T) {
	runID := uuid.MustParse("019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61")
	finishedAt := time.Date(2026, 11, 20, 3, 8, 0, 0, time.UTC)
	settings := monitor.Settings{MaxDuration: time.Second}
	exitCode := int16(0)
	durationMs := int64(161495)

	row, applied, err := applyEvent(Run{}, EventInput{
		RunID:      runID,
		JobID:      "nightly-backup",
		Type:       "finish",
		OccurredAt: finishedAt,
		ExitCode:   &exitCode,
		DurationMs: &durationMs,
	}, settings, finishedAt)
	if err != nil {
		t.Fatalf("applyEvent(finish) error = %v", err)
	}
	if !applied {
		t.Fatal("finish was not applied")
	}
	if row.Late {
		t.Error("late = true without a start")
	}
	if row.StartReceivedAt != nil {
		t.Error("finish-only run must not have a start")
	}
}

func TestApplyEventStartAfterFinishKeepsLate(t *testing.T) {
	runID := uuid.MustParse("019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61")
	finishedAt := time.Date(2026, 11, 20, 3, 3, 5, 0, time.UTC)
	startedAt := finishedAt.Add(time.Second)
	settings := monitor.Settings{MaxDuration: time.Second}
	exitCode := int16(0)
	durationMs := int64(161495)

	row, applied, err := applyEvent(Run{}, EventInput{
		RunID:      runID,
		JobID:      "nightly-backup",
		Type:       "finish",
		OccurredAt: finishedAt,
		ExitCode:   &exitCode,
		DurationMs: &durationMs,
	}, settings, finishedAt)
	if err != nil {
		t.Fatalf("applyEvent(finish) error = %v", err)
	}
	if !applied {
		t.Fatal("finish was not applied")
	}

	row, applied, err = applyEvent(row, EventInput{
		RunID:      runID,
		JobID:      "nightly-backup",
		Type:       "start",
		OccurredAt: startedAt,
	}, settings, startedAt)
	if err != nil {
		t.Fatalf("applyEvent(start) error = %v", err)
	}
	if !applied {
		t.Fatal("late start was not applied")
	}
	if row.Late {
		t.Error("late = true after a late start; the flag is fixed when the finish arrives")
	}
	if row.StartReceivedAt == nil {
		t.Error("start was not stored")
	}
}
