package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrHostNotFound = errors.New("host not found")

// ListRunsByJobParams selects one page of a job's runs. BeforeSeenAt and
// BeforeRunID are the last row of the previous page in either direction.
type ListRunsByJobParams struct {
	JobID        string
	BeforeSeenAt *time.Time
	BeforeRunID  *uuid.UUID
	RowLimit     int32
	// Status and Late match the values monitor.EvaluateRun gives at Now.
	Status      *string
	Late        *bool
	OldestFirst bool
	Now         time.Time
}

// ListRunsByJob returns runs by the time they were first seen, newest first
// unless OldestFirst is set.
func (q *Queries) ListRunsByJob(ctx context.Context, arg ListRunsByJobParams) ([]Run, error) {
	params := ListRunsNewestFirstParams{
		Now:          ceilMicrosecond(arg.Now),
		JobID:        arg.JobID,
		BeforeSeenAt: arg.BeforeSeenAt,
		BeforeRunID:  arg.BeforeRunID,
		Status:       arg.Status,
		Late:         arg.Late,
		RowLimit:     arg.RowLimit,
	}
	if arg.OldestFirst {
		return q.ListRunsOldestFirst(ctx, ListRunsOldestFirstParams(params))
	}
	return q.ListRunsNewestFirst(ctx, params)
}

// PostgreSQL drops nanoseconds. Deadlines are whole microseconds, so rounding
// up keeps "now is after the deadline" the same as in Go.
func ceilMicrosecond(t time.Time) time.Time {
	floor := t.Truncate(time.Microsecond)
	if floor.Equal(t) {
		return floor
	}
	return floor.Add(time.Microsecond)
}

// GetHost returns a monitored host or ErrHostNotFound.
func (q *Queries) GetHost(ctx context.Context, name string) (Host, error) {
	host, err := q.GetActiveHost(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return Host{}, ErrHostNotFound
	}
	return host, err
}
