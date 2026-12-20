package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type JobView struct {
	Status               JobStatus
	LastRun              *Run
	WeeklySuccessPercent *float64
}

func (q *Queries) JobViews(ctx context.Context, now time.Time) ([]JobView, error) {
	statuses, err := q.JobStatuses(ctx, now)
	if err != nil {
		return nil, err
	}

	latest, err := q.ListLatestRuns(ctx)
	if err != nil {
		return nil, fmt.Errorf("list latest runs: %w", err)
	}

	byJob := make(map[string]Run, len(latest))
	for _, run := range latest {
		byJob[run.JobID] = run
	}

	rates, err := q.WeeklySuccessRates(ctx, WeeklySuccessRatesParams{
		RangeFrom: now.Add(-7 * 24 * time.Hour), RangeTo: now,
	})
	if err != nil {
		return nil, fmt.Errorf("weekly success rates: %w", err)
	}
	weekly := make(map[string]*float64, len(rates))
	for _, rate := range rates {
		weekly[rate.JobID] = &rate.Percent
	}

	views := make([]JobView, 0, len(statuses))
	for _, status := range statuses {
		view := JobView{Status: status, WeeklySuccessPercent: weekly[status.Job.ID]}
		if run, ok := byJob[status.Job.ID]; ok {
			last := run
			view.LastRun = &last
		}
		views = append(views, view)
	}

	return views, nil
}

func (q *Queries) PanelJob(ctx context.Context, id string) (Job, error) {
	job, err := q.GetJob(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, ErrJobNotFound
	}
	return job, err
}

func (q *Queries) PanelRun(ctx context.Context, id uuid.UUID) (Run, error) {
	run, err := q.GetRun(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Run{}, ErrRunNotFound
	}
	return run, err
}

// MedianDuration uses the same complete runs that expose duration_ms in the panel.
func (q *Queries) MedianDuration(ctx context.Context, jobID string) (*float64, error) {
	var median *float64
	err := q.db.QueryRow(ctx, `
SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY reported_duration_ms)
FROM runs
WHERE job_id = $1 AND start_received_at IS NOT NULL AND finish_received_at IS NOT NULL`, jobID).Scan(&median)
	return median, err
}
