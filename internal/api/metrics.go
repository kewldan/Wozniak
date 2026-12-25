package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/store"
)

const (
	maxResourceSamples   = 200
	minSampleIntervalMs  = 100
	maxSampleIntervalMs  = 3600000
	defaultTrendLimit    = 50
	maxTrendLimit        = 200
	defaultHourStatsSpan = 48 * time.Hour
	defaultDayStatsSpan  = 30 * 24 * time.Hour
	maxHourStatsSpan     = 31 * 24 * time.Hour
	maxDayStatsSpan      = 400 * 24 * time.Hour
)

type MetricsReader interface {
	RunMetrics(ctx context.Context, runID uuid.UUID) (store.RunMetrics, error)
	JobTrend(ctx context.Context, jobID string, limit int) ([]store.ListJobTrendRow, error)
	JobStats(ctx context.Context, jobID string, size store.BucketSize, from, to time.Time) ([]store.StatsBucket, error)
}

// resourceUsage uses pointers because the generated structs cannot tell a
// missing or null number from zero.
func resourceUsage(problems *validationError, raw json.RawMessage, durationMs *int64) *store.ResourceUsage {
	var fields *struct {
		CPUTimeMs        *int64 `json:"cpu_time_ms"`
		PeakRSSBytes     *int64 `json:"peak_rss_bytes"`
		SampleIntervalMs *int64 `json:"sample_interval_ms"`
		Samples          []struct {
			OffsetMs  *int64 `json:"offset_ms"`
			CPUTimeMs *int64 `json:"cpu_time_ms"`
			RSSBytes  *int64 `json:"rss_bytes"`
		} `json:"samples"`
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		problems.add("resources", "is malformed")
		return nil
	}
	if fields == nil {
		problems.add("resources", "must be an object")
		return nil
	}

	before := len(*problems)
	for _, total := range []struct {
		name  string
		value *int64
	}{{"cpu_time_ms", fields.CPUTimeMs}, {"peak_rss_bytes", fields.PeakRSSBytes}} {
		if total.value == nil {
			problems.add("resources."+total.name, "required")
		} else if *total.value < 0 {
			problems.add("resources."+total.name, "must not be negative")
		}
	}
	interval := fields.SampleIntervalMs
	if interval == nil {
		problems.add("resources.sample_interval_ms", "required")
	} else if *interval < minSampleIntervalMs || *interval > maxSampleIntervalMs {
		problems.add("resources.sample_interval_ms", fmt.Sprintf("must be between %d and %d", minSampleIntervalMs, maxSampleIntervalMs))
	}
	if fields.Samples == nil {
		problems.add("resources.samples", "required")
	} else if len(fields.Samples) > maxResourceSamples {
		problems.add("resources.samples", fmt.Sprintf("must have at most %d items", maxResourceSamples))
	}
	if len(*problems) > before {
		return nil
	}

	out := &store.ResourceUsage{
		CPUTimeMs:        *fields.CPUTimeMs,
		PeakRSSBytes:     *fields.PeakRSSBytes,
		SampleIntervalMs: int32(*interval),
		Samples:          make([]store.ResourceSample, 0, len(fields.Samples)),
	}
	// A sampler may record its last point just after the command exits.
	maxOffset := int64(maxRunMs)
	if durationMs != nil {
		maxOffset = min(maxOffset, *durationMs+*interval)
	}
	for i, s := range fields.Samples {
		// One bad sample is enough: the rest often repeats the same mistake.
		name := fmt.Sprintf("resources.samples[%d]", i)
		if s.OffsetMs == nil || s.CPUTimeMs == nil || s.RSSBytes == nil {
			problems.add(name, "requires offset_ms, cpu_time_ms and rss_bytes")
			return nil
		}
		sample := store.ResourceSample{OffsetMs: *s.OffsetMs, CPUTimeMs: *s.CPUTimeMs, RSSBytes: *s.RSSBytes}
		if sample.OffsetMs < 0 || sample.CPUTimeMs < 0 || sample.RSSBytes < 0 {
			problems.add(name, "must not have negative values")
			return nil
		}
		if sample.OffsetMs > maxOffset {
			problems.add(name+".offset_ms", "must not exceed duration_ms by more than sample_interval_ms")
			return nil
		}
		if i > 0 {
			prev := out.Samples[i-1]
			if sample.OffsetMs <= prev.OffsetMs {
				problems.add(name+".offset_ms", "must increase")
				return nil
			}
			if sample.CPUTimeMs < prev.CPUTimeMs {
				problems.add(name+".cpu_time_ms", "must not decrease")
				return nil
			}
		}
		out.Samples = append(out.Samples, sample)
	}
	return out
}

func (s *Server) handleRunMetrics(w http.ResponseWriter, r *http.Request) {
	runID, ok := runIDParam(w, r)
	if !ok {
		return
	}

	m, err := s.metrics.RunMetrics(r.Context(), runID)
	if errors.Is(err, store.ErrRunNotFound) {
		notFound(w, "run "+runID.String()+" not found")
		return
	}
	if err != nil {
		storeError(w, r, "run metrics", err)
		return
	}

	out := apigen.RunMetrics{
		RunId:   apigen.RunId(m.Run.RunID),
		JobId:   m.Run.JobID,
		Samples: make([]apigen.MetricSample, 0, len(m.Samples)),
	}
	if m.Resources != nil {
		interval := int(m.Resources.SampleIntervalMs)
		out.CpuTimeMs = &m.Resources.CpuTimeMs
		out.PeakRssBytes = &m.Resources.PeakRssBytes
		out.SampleIntervalMs = &interval
	}
	for _, sample := range m.Samples {
		out.Samples = append(out.Samples, apigen.MetricSample{
			At:         sample.At.UTC(),
			OffsetMs:   sample.OffsetMs,
			CpuPercent: sample.CpuPercent,
			RssBytes:   sample.RssBytes,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleJobTrend(w http.ResponseWriter, r *http.Request) {
	limit, err := limitParam(r, defaultTrendLimit, maxTrendLimit)
	if err != nil {
		badQuery(w, err)
		return
	}

	job, ok := s.findJob(w, r)
	if !ok {
		return
	}
	jobID := job.ID

	rows, err := s.metrics.JobTrend(r.Context(), jobID, limit)
	if err != nil {
		storeError(w, r, "job trend", err)
		return
	}

	out := apigen.JobTrend{JobId: jobID, Items: make([]apigen.TrendPoint, 0, len(rows))}
	for _, row := range rows {
		status := apigen.TrendPointStatusSucceeded
		if row.ExitCode != 0 {
			status = apigen.TrendPointStatusFailed
		}
		point := apigen.TrendPoint{
			RunId:        apigen.RunId(row.RunID),
			FinishedAt:   row.FinishedAt.UTC(),
			Status:       status,
			Late:         row.Late,
			ExitCode:     int(row.ExitCode),
			DurationMs:   row.DurationMs,
			CpuTimeMs:    row.CpuTimeMs,
			PeakRssBytes: row.PeakRssBytes,
		}
		if row.CpuTimeMs != nil && row.DurationMs > 0 {
			avg := float64(*row.CpuTimeMs) / float64(row.DurationMs) * 100
			point.AvgCpuPercent = &avg
		}
		out.Items = append(out.Items, point)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleJobStats(w http.ResponseWriter, r *http.Request) {
	size, from, to, err := statsRange(r, time.Now().UTC())
	if err != nil {
		badQuery(w, err)
		return
	}

	job, ok := s.findJob(w, r)
	if !ok {
		return
	}
	jobID := job.ID

	buckets, err := s.metrics.JobStats(r.Context(), jobID, size, from, to)
	if err != nil {
		storeError(w, r, "job stats", err)
		return
	}

	out := apigen.JobStats{
		JobId:  jobID,
		Bucket: apigen.StatsBucketSize(size),
		From:   from,
		To:     to,
		Items:  make([]apigen.StatsBucket, 0, len(buckets)),
	}
	for _, b := range buckets {
		out.Items = append(out.Items, apigen.StatsBucket{
			BucketStart:   b.Start,
			Runs:          b.Runs,
			Failed:        b.Failed,
			Late:          b.Late,
			AvgDurationMs: b.AvgDurationMs,
			MaxDurationMs: b.MaxDurationMs,
			AvgCpuPercent: b.AvgCPUPercent,
			MaxRssBytes:   b.MaxRSSBytes,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func statsRange(r *http.Request, now time.Time) (store.BucketSize, time.Time, time.Time, error) {
	return metricsRange(r, now, defaultHourStatsSpan)
}

// metricsRange widens the requested range to whole buckets. The length limit
// applies to the range as requested.
func metricsRange(r *http.Request, now time.Time, defaultHourSpan time.Duration) (store.BucketSize, time.Time, time.Time, error) {
	fail := func(field, message string) (store.BucketSize, time.Time, time.Time, error) {
		return "", time.Time{}, time.Time{}, invalidField(field, message)
	}
	query := r.URL.Query()

	size := store.BucketHour
	span, maxSpan := defaultHourSpan, maxHourStatsSpan
	switch query.Get("bucket") {
	case "", "hour":
	case "day":
		size = store.BucketDay
		span, maxSpan = defaultDayStatsSpan, maxDayStatsSpan
	default:
		return fail("bucket", "must be hour or day")
	}

	to := now
	if raw := query.Get("to"); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return fail("to", "must be an RFC 3339 time")
		}
		to = t.UTC()
	}
	from := to.Add(-span)
	if raw := query.Get("from"); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return fail("from", "must be an RFC 3339 time")
		}
		from = t.UTC()
	}
	if !from.Before(to) {
		return fail("from", "must be before to")
	}
	if to.Sub(from) > maxSpan {
		return fail("from", fmt.Sprintf("range must not exceed %d days for %s buckets", int(maxSpan.Hours()/24), size))
	}

	step := size.Duration()
	from = from.Truncate(step)
	if aligned := to.Truncate(step); !aligned.Equal(to) {
		to = aligned.Add(step)
	}
	if !encodableYear(from) {
		return fail("from", "is out of range")
	}
	if !encodableYear(to) {
		return fail("to", "is out of range")
	}
	return size, from, to, nil
}
