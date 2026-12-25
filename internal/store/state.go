package store

import (
	"context"
	"fmt"
	"time"

	"github.com/kewldan/Wozniak/internal/monitor"
)

type JobStatus struct {
	Job   Job
	State monitor.JobState
}

func (j Job) Settings() monitor.Settings {
	return monitor.Settings{
		StartInterval: time.Duration(j.StartIntervalSeconds) * time.Second,
		MaxDuration:   time.Duration(j.MaxDurationSeconds) * time.Second,
		StartGrace:    time.Duration(j.StartGraceSeconds) * time.Second,
		FinishGrace:   time.Duration(j.FinishGraceSeconds) * time.Second,
	}
}

func (j Job) Monitor() monitor.Job {
	return monitor.Job{Settings: j.Settings(), MonitoringSince: j.MonitoringSince}
}

func (r Run) Monitor() monitor.Run {
	m := monitor.Run{ID: r.RunID, FirstSeenAt: r.FirstSeenAt, Late: r.Late}
	if r.StartReceivedAt != nil {
		m.StartedAt = *r.StartReceivedAt
	}
	if r.FinishReceivedAt != nil {
		m.FinishedAt = *r.FinishReceivedAt
	}
	if r.ExitCode != nil {
		m.ExitCode = int(*r.ExitCode)
	}
	return m
}

// JobStatuses evaluates every job against one database snapshot.
func (q *Queries) JobStatuses(ctx context.Context, now time.Time) ([]JobStatus, error) {
	var statuses []JobStatus
	err := q.snapshot(ctx, func(q *Queries) error {
		jobs, runs, err := q.stateInputs(ctx)
		if err != nil {
			return err
		}
		statuses = make([]JobStatus, 0, len(jobs))
		for _, job := range jobs {
			status, _ := evaluate(job, runs[job.ID], now)
			statuses = append(statuses, status)
		}
		return nil
	})
	return statuses, err
}

func (q *Queries) stateInputs(ctx context.Context) ([]Job, map[string][]Run, error) {
	jobs, err := q.ListJobs(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("list jobs: %w", err)
	}
	runs, err := q.ListStateRuns(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("list state runs: %w", err)
	}
	byJob := make(map[string][]Run, len(jobs))
	for _, r := range runs {
		byJob[r.JobID] = append(byJob[r.JobID], r)
	}
	return jobs, byJob, nil
}

// evaluate also returns the stored row of the latest run.
func evaluate(job Job, runs []Run, now time.Time) (JobStatus, *Run) {
	recent := make([]monitor.Run, 0, len(runs))
	for _, run := range runs {
		recent = append(recent, run.Monitor())
	}
	status := JobStatus{Job: job, State: monitor.Evaluate(job.Monitor(), recent, now)}
	if status.State.LastRun != nil {
		for i := range runs {
			if runs[i].RunID == status.State.LastRun.ID {
				last := runs[i]
				return status, &last
			}
		}
	}
	return status, nil
}
