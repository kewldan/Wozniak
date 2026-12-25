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

const (
	weeklyWindow = 7 * 24 * time.Hour
	medianWindow = 90 * 24 * time.Hour
)

// JobViews reads states, latest runs and rates from one database snapshot.
func (q *Queries) JobViews(ctx context.Context, now time.Time) ([]JobView, error) {
	var views []JobView
	err := q.snapshot(ctx, func(q *Queries) error {
		jobs, runs, err := q.stateInputs(ctx)
		if err != nil {
			return err
		}
		rates, err := q.WeeklySuccessRates(ctx, WeeklySuccessRatesParams{RangeFrom: now.Add(-weeklyWindow), RangeTo: now})
		if err != nil {
			return fmt.Errorf("weekly success rates: %w", err)
		}
		weekly := make(map[string]*float64, len(rates))
		for _, rate := range rates {
			weekly[rate.JobID] = &rate.Percent
		}
		views = make([]JobView, 0, len(jobs))
		for _, job := range jobs {
			status, last := evaluate(job, runs[job.ID], now)
			views = append(views, JobView{Status: status, LastRun: last, WeeklySuccessPercent: weekly[job.ID]})
		}
		return nil
	})
	return views, err
}

// JobView is JobViews for one job. It returns ErrJobNotFound for a job that
// is unknown or removed.
func (q *Queries) JobView(ctx context.Context, id string, now time.Time) (JobView, error) {
	var view JobView
	err := q.snapshot(ctx, func(q *Queries) error {
		job, err := q.PanelJob(ctx, id)
		if err != nil {
			return err
		}
		runs, err := q.ListStateRunsForJob(ctx, id)
		if err != nil {
			return fmt.Errorf("list state runs: %w", err)
		}
		rates, err := q.JobWeeklySuccessRate(ctx, JobWeeklySuccessRateParams{JobID: id, RangeFrom: now.Add(-weeklyWindow), RangeTo: now})
		if err != nil {
			return fmt.Errorf("weekly success rate: %w", err)
		}
		view.Status, view.LastRun = evaluate(job, runs, now)
		if len(rates) > 0 {
			view.WeeklySuccessPercent = &rates[0]
		}
		return nil
	})
	return view, err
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

// MedianDuration covers runs of the last 90 days that expose duration_ms in the panel.
func (q *Queries) MedianDuration(ctx context.Context, jobID string) (*float64, error) {
	var median *float64
	err := q.db.QueryRow(ctx, `
SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY reported_duration_ms)
FROM runs
WHERE job_id = $1 AND start_received_at IS NOT NULL AND finish_received_at >= $2`,
		jobID, time.Now().Add(-medianWindow)).Scan(&median)
	return median, err
}
