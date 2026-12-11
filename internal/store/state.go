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

func (q *Queries) JobStatuses(
	ctx context.Context, now time.Time,
) ([]JobStatus, error) {
	jobs, err := q.ListJobs(ctx)
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}

	runs, err := q.ListStateRuns(ctx)
	if err != nil {
		return nil, fmt.Errorf("list state runs: %w", err)
	}

	byJob := make(map[string][]monitor.Run, len(jobs))
	for _, r := range runs {
		byJob[r.JobID] = append(byJob[r.JobID], r.Monitor())
	}

	statuses := make([]JobStatus, 0, len(jobs))
	for _, j := range jobs {
		statuses = append(statuses, JobStatus{
			Job:   j,
			State: monitor.Evaluate(j.Monitor(), byJob[j.ID], now),
		})
	}
	return statuses, nil
}
