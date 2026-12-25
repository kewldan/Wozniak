package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrRunNotFound = errors.New("run not found")

type ResourceUsage struct {
	CPUTimeMs        int64
	PeakRSSBytes     int64
	SampleIntervalMs int32
	Samples          []ResourceSample
}

type ResourceSample struct {
	OffsetMs  int64
	CPUTimeMs int64
	RSSBytes  int64
}

type RunMetrics struct {
	Run       Run
	Resources *RunResource
	Samples   []RunSample
}

type BucketSize string

const (
	BucketHour BucketSize = "hour"
	BucketDay  BucketSize = "day"
)

func (b BucketSize) Duration() time.Duration {
	if b == BucketDay {
		return 24 * time.Hour
	}
	return time.Hour
}

type StatsBucket struct {
	Start         time.Time
	Runs          int
	Failed        int
	Late          int
	AvgDurationMs *int64
	MaxDurationMs *int64
	AvgCPUPercent *float64
	MaxRSSBytes   *int64
}

func saveResources(
	ctx context.Context, q *Queries, row Run, res *ResourceUsage,
) error {
	inserted, err := q.InsertRunResources(ctx, InsertRunResourcesParams{
		RunID:            row.RunID,
		JobID:            row.JobID,
		CpuTimeMs:        res.CPUTimeMs,
		PeakRssBytes:     res.PeakRSSBytes,
		SampleIntervalMs: res.SampleIntervalMs,
	})
	if err != nil {
		return fmt.Errorf("insert resources: %w", err)
	}
	if inserted == 0 || len(res.Samples) == 0 {
		return nil
	}

	if _, err := q.InsertRunSamples(ctx, samplesFor(row, res)); err != nil {
		return fmt.Errorf("insert samples: %w", err)
	}
	return nil
}

func samplesFor(row Run, res *ResourceUsage) []InsertRunSamplesParams {
	origin := sampleOrigin(row)
	out := make([]InsertRunSamplesParams, 0, len(res.Samples))
	var prev ResourceSample
	for _, s := range res.Samples {
		out = append(out, InsertRunSamplesParams{
			At:         origin.Add(milliseconds(s.OffsetMs)),
			RunID:      row.RunID,
			JobID:      row.JobID,
			OffsetMs:   s.OffsetMs,
			CpuTimeMs:  s.CPUTimeMs,
			CpuPercent: cpuPercent(prev, s),
			RssBytes:   s.RSSBytes,
		})
		prev = s
	}
	return out
}

func sampleOrigin(row Run) time.Time {
	if row.StartReceivedAt != nil {
		return *row.StartReceivedAt
	}
	var duration time.Duration
	if row.ReportedDurationMs != nil {
		duration = milliseconds(*row.ReportedDurationMs)
	}
	return row.FinishReceivedAt.Add(-duration)
}

// Reported values come from clients. Cap them instead of letting the
// conversion to nanoseconds overflow into a wrong sign.
const maxReportedSpan = 10 * 365 * 24 * time.Hour

func milliseconds(ms int64) time.Duration {
	if ms <= 0 {
		return 0
	}
	if ms > maxReportedSpan.Milliseconds() {
		return maxReportedSpan
	}
	return time.Duration(ms) * time.Millisecond
}

func cpuPercent(prev, cur ResourceSample) float64 {
	elapsed := cur.OffsetMs - prev.OffsetMs
	if elapsed <= 0 {
		return 0
	}
	return float64(cur.CPUTimeMs-prev.CPUTimeMs) / float64(elapsed) * 100
}

// RunMetrics returns ErrRunNotFound for unknown runs and runs of removed jobs.
func (q *Queries) RunMetrics(
	ctx context.Context, runID uuid.UUID,
) (RunMetrics, error) {
	run, err := q.GetActiveRun(ctx, runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return RunMetrics{}, ErrRunNotFound
	}
	if err != nil {
		return RunMetrics{}, fmt.Errorf("get run: %w", err)
	}
	out := RunMetrics{Run: run}

	res, err := q.GetRunResources(ctx, runID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return out, nil
	case err != nil:
		return RunMetrics{}, fmt.Errorf("get resources: %w", err)
	}
	out.Resources = &res

	out.Samples, err = q.ListRunSamples(ctx, runID)
	if err != nil {
		return RunMetrics{}, fmt.Errorf("list samples: %w", err)
	}
	return out, nil
}

func (q *Queries) JobTrend(
	ctx context.Context, jobID string, limit int,
) ([]ListJobTrendRow, error) {
	rows, err := q.ListJobTrend(ctx, ListJobTrendParams{
		JobID:    jobID,
		RowLimit: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list trend: %w", err)
	}
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	return rows, nil
}

func (q *Queries) JobStats(
	ctx context.Context, jobID string, size BucketSize, from, to time.Time,
) ([]StatsBucket, error) {
	runs, err := q.ListRunBuckets(ctx, ListRunBucketsParams{
		Step: pgtype.Interval{
			Microseconds: size.Duration().Microseconds(),
			Valid:        true,
		},
		JobID:     jobID,
		RangeFrom: from,
		RangeTo:   to,
	})
	if err != nil {
		return nil, fmt.Errorf("list run buckets: %w", err)
	}

	samples, err := q.sampleBuckets(ctx, jobID, size, from, to)
	if err != nil {
		return nil, err
	}

	byStart := make(map[int64]*StatsBucket, len(runs)+len(samples))
	order := make([]int64, 0, len(runs)+len(samples))
	bucket := func(t time.Time) *StatsBucket {
		key := t.UnixMicro()
		b, ok := byStart[key]
		if !ok {
			b = &StatsBucket{Start: t.UTC()}
			byStart[key] = b
			order = append(order, key)
		}
		return b
	}
	for _, r := range runs {
		b := bucket(r.Bucket)
		b.Runs, b.Failed, b.Late = int(r.Runs), int(r.Failed), int(r.Late)
		b.AvgDurationMs, b.MaxDurationMs = &r.AvgDurationMs, &r.MaxDurationMs
	}
	for _, s := range samples {
		b := bucket(s.Bucket)
		b.AvgCPUPercent, b.MaxRSSBytes = &s.AvgCpuPercent, &s.MaxRssBytes
	}

	slices.Sort(order)
	out := make([]StatsBucket, 0, len(order))
	for _, key := range order {
		out = append(out, *byStart[key])
	}
	return out, nil
}

func (q *Queries) sampleBuckets(
	ctx context.Context, jobID string, size BucketSize, from, to time.Time,
) ([]ListHourlySampleBucketsRow, error) {
	if size == BucketHour {
		rows, err := q.ListHourlySampleBuckets(ctx,
			ListHourlySampleBucketsParams{
				JobID: jobID, RangeFrom: from, RangeTo: to,
			})
		if err != nil {
			return nil, fmt.Errorf("list hourly samples: %w", err)
		}
		return rows, nil
	}

	rows, err := q.ListDailySampleBuckets(ctx, ListDailySampleBucketsParams{
		JobID: jobID, RangeFrom: from, RangeTo: to,
	})
	if err != nil {
		return nil, fmt.Errorf("list daily samples: %w", err)
	}
	out := make([]ListHourlySampleBucketsRow, len(rows))
	for i, r := range rows {
		out[i] = ListHourlySampleBucketsRow(r)
	}
	return out, nil
}
