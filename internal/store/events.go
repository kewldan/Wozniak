package store

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kewldan/Wozniak/internal/monitor"
)

var (
	ErrJobNotFound    = errors.New("job not found")
	ErrRunJobMismatch = errors.New("run belongs to another job")
)

type EventInput struct {
	RunID      uuid.UUID
	JobID      string
	Type       string
	OccurredAt time.Time
	Host       *string
	Message    *string
	ExitCode   *int16
	DurationMs *int64
	Resources  *ResourceUsage
	Payload    []byte
}

type EventReceipt struct {
	RunID      uuid.UUID
	Type       string
	ReceivedAt time.Time
	Duplicate  bool
}

type EventService struct {
	pool          *pgxpool.Pool
	notifications bool
}

func NewEventService(pool *pgxpool.Pool) *EventService {
	return &EventService{pool: pool}
}

func (s *EventService) WithNotifications() *EventService {
	return &EventService{pool: s.pool, notifications: true}
}

func (s *EventService) RecordEvent(ctx context.Context, in EventInput) (EventReceipt, error) {
	receivedAt := time.Now().UTC().Truncate(time.Microsecond)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return EventReceipt{}, fmt.Errorf("begin event transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	queries := New(tx)

	getJob := queries.GetJob
	if s.notifications {
		// Serialize observations of fast successive runs for the same job.
		getJob = queries.GetJobForNotification
	}
	job, err := getJob(ctx, in.JobID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return EventReceipt{}, ErrJobNotFound
		}
		return EventReceipt{}, fmt.Errorf("get job %q: %w", in.JobID, err)
	}

	if err := queries.LockRun(ctx, in.RunID); err != nil {
		return EventReceipt{}, fmt.Errorf("lock run %s: %w", in.RunID, err)
	}

	var existing Run
	found := true

	stored, err := queries.GetRunForUpdate(ctx, in.RunID)
	switch {
	case err == nil:
		if stored.JobID != in.JobID {
			return EventReceipt{}, ErrRunJobMismatch
		}
		existing = stored
	case errors.Is(err, pgx.ErrNoRows):
		found = false
	default:
		return EventReceipt{}, fmt.Errorf("lock run %s: %w", in.RunID, err)
	}

	row, applied, err := applyEvent(existing, in, settingsFromJob(job), receivedAt)
	if err != nil {
		return EventReceipt{}, err
	}

	if applied {
		if found {
			_, err = queries.UpdateRun(ctx, UpdateRunParams{
				RunID:              row.RunID,
				StartReceivedAt:    row.StartReceivedAt,
				StartOccurredAt:    row.StartOccurredAt,
				StartHost:          row.StartHost,
				StartMessage:       row.StartMessage,
				FinishReceivedAt:   row.FinishReceivedAt,
				FinishOccurredAt:   row.FinishOccurredAt,
				FinishHost:         row.FinishHost,
				FinishMessage:      row.FinishMessage,
				ExitCode:           row.ExitCode,
				ReportedDurationMs: row.ReportedDurationMs,
				Late:               row.Late,
			})
		} else {
			_, err = queries.InsertRun(ctx, InsertRunParams(row))
		}
		if err != nil {
			return EventReceipt{}, fmt.Errorf("save run %s: %w", in.RunID, err)
		}
		if in.Type == "finish" && in.Resources != nil {
			if err := saveResources(ctx, queries, row, in.Resources); err != nil {
				return EventReceipt{}, fmt.Errorf("save resources of run %s: %w", in.RunID, err)
			}
		}
	}

	if applied && s.notifications {
		if err := observeEventNotification(ctx, tx, job); err != nil {
			log.Printf("queue telegram notification for %s: %v", job.ID, err)
		}
	}

	if _, err := queries.InsertEvent(ctx, InsertEventParams{
		ReceivedAt: receivedAt,
		RunID:      in.RunID,
		JobID:      in.JobID,
		Type:       in.Type,
		Duplicate:  !applied,
		Payload:    in.Payload,
	}); err != nil {
		return EventReceipt{}, fmt.Errorf("insert event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return EventReceipt{}, fmt.Errorf("commit event: %w", err)
	}

	if !applied {
		receivedAt = firstReceivedAt(row, in.Type, receivedAt)
	}

	return EventReceipt{
		RunID:      in.RunID,
		Type:       in.Type,
		ReceivedAt: receivedAt,
		Duplicate:  !applied,
	}, nil
}

// A PostgreSQL statement error aborts its transaction. Use a savepoint so
// accepting the run and its event does not depend on the Telegram outbox.
func observeEventNotification(ctx context.Context, tx pgx.Tx, job Job) error {
	savepoint, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = savepoint.Rollback(ctx) }()

	at := time.Now().UTC()
	q := New(savepoint)
	runs, err := q.ListStateRunsForJob(ctx, job.ID)
	if err != nil {
		return err
	}
	recent := make([]monitor.Run, 0, len(runs))
	for _, run := range runs {
		recent = append(recent, run.Monitor())
	}
	status := JobStatus{Job: job, State: monitor.Evaluate(job.Monitor(), recent, at)}
	if err := q.ObserveNotifications(ctx, at, []JobStatus{status}); err != nil {
		return err
	}
	return savepoint.Commit(ctx)
}

func firstReceivedAt(row Run, eventType string, fallback time.Time) time.Time {
	switch {
	case eventType == "start" && row.StartReceivedAt != nil:
		return row.StartReceivedAt.UTC()
	case eventType == "finish" && row.FinishReceivedAt != nil:
		return row.FinishReceivedAt.UTC()
	}
	return fallback
}

func applyEvent(existing Run, in EventInput, settings monitor.Settings, receivedAt time.Time) (Run, bool, error) {
	row := existing
	if row.RunID == uuid.Nil {
		row = Run{RunID: in.RunID, JobID: in.JobID}
	}

	run := monitor.Run{
		ID:          in.RunID,
		FirstSeenAt: row.FirstSeenAt,
		Late:        row.Late,
	}
	if row.StartReceivedAt != nil {
		run.StartedAt = *row.StartReceivedAt
	}
	if row.FinishReceivedAt != nil {
		run.FinishedAt = *row.FinishReceivedAt
	}
	if row.ExitCode != nil {
		run.ExitCode = int(*row.ExitCode)
	}

	var applied bool

	switch in.Type {
	case "start":
		applied = run.ApplyStart(receivedAt)
	case "finish":
		if in.ExitCode == nil || in.DurationMs == nil {
			return Run{}, false, errors.New("finish event without exit code or duration")
		}
		applied = run.ApplyFinish(settings, receivedAt, int(*in.ExitCode))
	default:
		return Run{}, false, fmt.Errorf("unknown event type %q", in.Type)
	}

	if !applied {
		return row, false, nil
	}

	row.FirstSeenAt = run.FirstSeenAt
	row.Late = run.Late

	switch in.Type {
	case "start":
		row.StartReceivedAt = &receivedAt
		row.StartOccurredAt = &in.OccurredAt
		row.StartHost = in.Host
		row.StartMessage = in.Message
	case "finish":
		row.FinishReceivedAt = &receivedAt
		row.FinishOccurredAt = &in.OccurredAt
		row.FinishHost = in.Host
		row.FinishMessage = in.Message
		row.ExitCode = in.ExitCode
		row.ReportedDurationMs = in.DurationMs
	}

	return row, true, nil
}

func settingsFromJob(job Job) monitor.Settings {
	return monitor.Settings{
		StartInterval: time.Duration(job.StartIntervalSeconds) * time.Second,
		MaxDuration:   time.Duration(job.MaxDurationSeconds) * time.Second,
		StartGrace:    time.Duration(job.StartGraceSeconds) * time.Second,
		FinishGrace:   time.Duration(job.FinishGraceSeconds) * time.Second,
	}
}
