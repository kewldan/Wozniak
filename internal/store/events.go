package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrJobNotFound = errors.New("job not found")

type EventInput struct {
	RunID      uuid.UUID
	JobID      string
	Type       string
	OccurredAt time.Time
	Host       *string
	Message    *string
	ExitCode   *int16
	DurationMs *int64
	Payload    []byte
}

type EventReceipt struct {
	RunID      uuid.UUID
	Type       string
	ReceivedAt time.Time
}

type EventService struct {
	pool *pgxpool.Pool
}

func NewEventService(pool *pgxpool.Pool) *EventService {
	return &EventService{pool: pool}
}

func (s *EventService) GetJob(ctx context.Context, id string) (Job, error) {
	job, err := New(s.pool).GetJob(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Job{}, ErrJobNotFound
		}
		return Job{}, err
	}

	return job, nil
}

func (s *EventService) RecordEvent(ctx context.Context, in EventInput) (EventReceipt, error) {
	receivedAt := time.Now().UTC()

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return EventReceipt{}, fmt.Errorf("begin event transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	queries := New(tx)

	switch in.Type {
	case "start":
		_, err = queries.UpsertRunStart(ctx, UpsertRunStartParams{
			RunID:           in.RunID,
			JobID:           in.JobID,
			FirstSeenAt:     receivedAt,
			StartReceivedAt: &receivedAt,
			StartOccurredAt: &in.OccurredAt,
			StartHost:       in.Host,
			StartMessage:    in.Message,
		})
	case "finish":
		_, err = queries.UpsertRunFinish(ctx, UpsertRunFinishParams{
			RunID:              in.RunID,
			JobID:              in.JobID,
			FirstSeenAt:        receivedAt,
			FinishReceivedAt:   &receivedAt,
			FinishOccurredAt:   &in.OccurredAt,
			FinishHost:         in.Host,
			FinishMessage:      in.Message,
			ExitCode:           in.ExitCode,
			ReportedDurationMs: in.DurationMs,
		})
	default:
		return EventReceipt{}, fmt.Errorf("unknown event type %q", in.Type)
	}
	if err != nil {
		return EventReceipt{}, fmt.Errorf("upsert run: %w", err)
	}

	if _, err := queries.InsertEvent(ctx, InsertEventParams{
		ReceivedAt: receivedAt,
		RunID:      in.RunID,
		JobID:      in.JobID,
		Type:       in.Type,
		Duplicate:  false,
		Payload:    in.Payload,
	}); err != nil {
		return EventReceipt{}, fmt.Errorf("insert event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return EventReceipt{}, fmt.Errorf("commit event: %w", err)
	}

	return EventReceipt{RunID: in.RunID, Type: in.Type, ReceivedAt: receivedAt}, nil
}