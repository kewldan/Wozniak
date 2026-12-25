package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kewldan/Wozniak/internal/monitor"
)

// ErrNoNotification means that no queued message is ready to be sent.
var ErrNoNotification = errors.New("no notification is ready")

// NotificationObserver turns evaluated job states into queued alerts.
type NotificationObserver struct {
	pool *pgxpool.Pool
}

func NewNotificationObserver(pool *pgxpool.Pool) *NotificationObserver {
	return &NotificationObserver{pool: pool}
}

// Observe queues alerts for jobs whose state calls for one. The given states
// only select the candidates: an event may have been committed since they were
// read, so every transition is computed again under the job's row lock, the
// lock event ingestion holds. One failing job does not stop the others.
func (o *NotificationObserver) Observe(ctx context.Context, statuses []JobStatus) error {
	rows, err := New(o.pool).ListNotificationStates(ctx)
	if err != nil {
		return fmt.Errorf("list notification states: %w", err)
	}
	known := make(map[string]monitor.Problem, len(rows))
	for _, row := range rows {
		known[row.JobID] = row.problem()
	}

	var problems []error
	for _, status := range statuses {
		prev := known[status.Job.ID]
		if next, _ := monitor.NextProblem(prev, status.Job.Monitor(), status.State); next == prev {
			continue
		}
		if err := o.observeJob(ctx, status.Job.ID); err != nil {
			problems = append(problems, fmt.Errorf("observe job %s: %w", status.Job.ID, err))
		}
	}
	return errors.Join(problems...)
}

func (o *NotificationObserver) observeJob(ctx context.Context, id string) error {
	return pgx.BeginFunc(ctx, o.pool, func(tx pgx.Tx) error {
		q := New(tx)
		job, err := q.GetJobForNotification(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return q.observe(ctx, job, nil)
	})
}

// observe evaluates a job and queues an alert when its problem changed. The
// caller holds the job's row lock. finished is the run whose finish has just
// been stored, if any.
func (q *Queries) observe(ctx context.Context, job Job, finished *monitor.Run) error {
	runs, err := q.ListStateRunsForJob(ctx, job.ID)
	if err != nil {
		return fmt.Errorf("list state runs: %w", err)
	}
	now := time.Now().UTC()
	status, _ := evaluate(job, runs, now)
	state := status.State

	prev, err := q.currentProblem(ctx, job.ID)
	if err != nil {
		return err
	}
	next, announce := monitor.NextProblem(prev, job.Monitor(), state)
	if finished != nil {
		next, announce = monitor.NextProblemOnFinish(prev, job.Monitor(), state, *finished)
	}
	message := QueueNotificationParams{JobID: job.ID, Status: string(announce), Since: &state.Since}
	run := state.LastRun
	if announce == monitor.Failed && finished != nil && finished.ExitCode != 0 {
		run, message.Since = finished, &finished.FinishedAt
	}

	if next != prev {
		params := SaveNotificationStateParams{JobID: job.ID, ObservedAt: now}
		if next.Status != "" {
			problem := string(next.Status)
			params.Problem, params.ProblemSince = &problem, &next.Since
		}
		if err := q.SaveNotificationState(ctx, params); err != nil {
			return fmt.Errorf("save notification state: %w", err)
		}
	}
	if announce == "" {
		return nil
	}
	// A missed start has no run of its own.
	if run != nil && announce != monitor.StartOverdue {
		message.RunID = &run.ID
		if run.Finished() {
			code := int16(run.ExitCode)
			message.ExitCode = &code
		}
	}
	if err := q.QueueNotification(ctx, message); err != nil {
		return fmt.Errorf("queue notification: %w", err)
	}
	return nil
}

func (q *Queries) currentProblem(ctx context.Context, jobID string) (monitor.Problem, error) {
	row, err := q.GetNotificationState(ctx, jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return monitor.Problem{}, nil
	}
	if err != nil {
		return monitor.Problem{}, fmt.Errorf("get notification state: %w", err)
	}
	return row.problem(), nil
}

func (s JobNotificationState) problem() monitor.Problem {
	var p monitor.Problem
	if s.Problem != nil {
		p.Status = monitor.Status(*s.Problem)
		if s.ProblemSince != nil {
			p.Since = *s.ProblemSince
		}
	}
	return p
}

// Notification is one queued message.
type Notification struct {
	ID      int64
	JobID   string
	JobName string
	Status  monitor.Status
	// Since is when the announced state began. Since, RunID and ExitCode are
	// nil when unknown or not applicable.
	Since    *time.Time
	RunID    *uuid.UUID
	ExitCode *int16
	Attempts NotificationAttempts
}

// NotificationAttempts counts failed deliveries of one message.
type NotificationAttempts struct {
	// Unsent attempts certainly did not reach Telegram.
	Unsent int
	// Unconfirmed attempts may have delivered the message.
	Unconfirmed int
}

// PeekNotification returns the next message without marking it, or
// ErrNoNotification.
func (q *Queries) PeekNotification(ctx context.Context) (Notification, error) {
	row, err := q.PeekOutbox(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return Notification{}, ErrNoNotification
	}
	if err != nil {
		return Notification{}, err
	}
	return Notification{
		ID: row.ID, JobID: row.JobID, JobName: row.JobName, Status: monitor.Status(row.Status),
		Since: row.Since, RunID: row.RunID, ExitCode: row.ExitCode,
		Attempts: NotificationAttempts{Unsent: int(row.UnsentAttempts), Unconfirmed: int(row.UnconfirmedAttempts)},
	}, nil
}

// BeginNotification records the dispatch boundary and lets only one worker
// send the request. A message interrupted by a crash after it stays marked and
// is not sent again.
func (q *Queries) BeginNotification(ctx context.Context, id int64) (bool, error) {
	started, err := q.BeginOutbox(ctx, id)
	return started == 1, err
}

// FinishNotification removes a delivered or rejected message.
func (q *Queries) FinishNotification(ctx context.Context, id int64) error {
	return q.FinishOutbox(ctx, id)
}

// RetryNotification returns a message to the queue for a later attempt.
func (q *Queries) RetryNotification(ctx context.Context, id int64, delay time.Duration, attempts NotificationAttempts) error {
	return q.RequeueOutbox(ctx, RequeueOutboxParams{
		ID: id, DelaySeconds: delay.Seconds(),
		UnsentAttempts: int32(attempts.Unsent), UnconfirmedAttempts: int32(attempts.Unconfirmed),
	})
}

// PruneNotifications removes old attempts, leaving waiting messages alone
// because they have no dispatch timestamp.
func (q *Queries) PruneNotifications(ctx context.Context, before time.Time) error {
	return q.PruneOutbox(ctx, before)
}
