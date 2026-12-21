package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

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
	GetJob(ctx context.Context, id string) (store.Job, error)
	RunMetrics(ctx context.Context, runID uuid.UUID) (store.RunMetrics, error)
	JobTrend(ctx context.Context, jobID string, limit int) ([]store.ListJobTrendRow, error)
	JobStats(ctx context.Context, jobID string, size store.BucketSize, from, to time.Time) ([]store.StatsBucket, error)
}

// Generated numeric fields cannot distinguish omitted or null values from zero.
func validateResourceFields(raw json.RawMessage) error {
	var fields struct {
		CPUTimeMs        *int64 `json:"cpu_time_ms"`
		PeakRSSBytes     *int64 `json:"peak_rss_bytes"`
		SampleIntervalMs *int   `json:"sample_interval_ms"`
		Samples          []struct {
			OffsetMs  *int64 `json:"offset_ms"`
			CPUTimeMs *int64 `json:"cpu_time_ms"`
			RSSBytes  *int64 `json:"rss_bytes"`
		} `json:"samples"`
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return errors.New("resources are malformed")
	}
	if fields.CPUTimeMs == nil || fields.PeakRSSBytes == nil || fields.SampleIntervalMs == nil || fields.Samples == nil {
		return errors.New("resources require cpu_time_ms, peak_rss_bytes, sample_interval_ms and samples")
	}
	for i, s := range fields.Samples {
		if s.OffsetMs == nil || s.CPUTimeMs == nil || s.RSSBytes == nil {
			return fmt.Errorf("resources.samples[%d] requires offset_ms, cpu_time_ms and rss_bytes", i)
		}
	}
	return nil
}

func resourceUsage(in apigen.ResourceUsage) (*store.ResourceUsage, error) {
	if in.CpuTimeMs < 0 || in.PeakRssBytes < 0 {
		return nil, errors.New("resources totals must not be negative")
	}
	if in.SampleIntervalMs < minSampleIntervalMs || in.SampleIntervalMs > maxSampleIntervalMs {
		return nil, fmt.Errorf("resources.sample_interval_ms must be between %d and %d", minSampleIntervalMs, maxSampleIntervalMs)
	}
	if len(in.Samples) > maxResourceSamples {
		return nil, fmt.Errorf("resources.samples must have at most %d items", maxResourceSamples)
	}

	out := &store.ResourceUsage{
		CPUTimeMs:        in.CpuTimeMs,
		PeakRSSBytes:     in.PeakRssBytes,
		SampleIntervalMs: int32(in.SampleIntervalMs),
		Samples:          make([]store.ResourceSample, 0, len(in.Samples)),
	}
	for i, s := range in.Samples {
		if s.OffsetMs < 0 || s.CpuTimeMs < 0 || s.RssBytes < 0 {
			return nil, fmt.Errorf("resources.samples[%d] must not be negative", i)
		}
		if i > 0 {
			prev := in.Samples[i-1]
			if s.OffsetMs <= prev.OffsetMs {
				return nil, fmt.Errorf("resources.samples[%d].offset_ms must increase", i)
			}
			if s.CpuTimeMs < prev.CpuTimeMs {
				return nil, fmt.Errorf("resources.samples[%d].cpu_time_ms must not decrease", i)
			}
		}
		out.Samples = append(out.Samples, store.ResourceSample{
			OffsetMs:  s.OffsetMs,
			CPUTimeMs: s.CpuTimeMs,
			RSSBytes:  s.RssBytes,
		})
	}
	return out, nil
}

func (s *Server) handleRunMetrics(w http.ResponseWriter, r *http.Request) {
	runID, err := uuid.Parse(r.PathValue("run_id"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, newProblem("Not found", http.StatusNotFound, apigen.ErrorCodeNotFound, "run not found"))
		return
	}

	m, err := s.metrics.RunMetrics(r.Context(), runID)
	if errors.Is(err, store.ErrRunNotFound) {
		writeProblem(w, http.StatusNotFound, newProblem("Not found", http.StatusNotFound, apigen.ErrorCodeNotFound, "run "+runID.String()+" not found"))
		return
	}
	if err != nil {
		internalError(w, "run metrics", err)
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
	limit := defaultTrendLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxTrendLimit {
			badQuery(w, fmt.Sprintf("limit must be an integer between 1 and %d", maxTrendLimit))
			return
		}
		limit = n
	}

	jobID, ok := s.findJob(w, r)
	if !ok {
		return
	}

	rows, err := s.metrics.JobTrend(r.Context(), jobID, limit)
	if err != nil {
		internalError(w, "job trend", err)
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
		badQuery(w, err.Error())
		return
	}

	jobID, ok := s.findJob(w, r)
	if !ok {
		return
	}

	buckets, err := s.metrics.JobStats(r.Context(), jobID, size, from, to)
	if err != nil {
		internalError(w, "job stats", err)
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

func metricsRange(r *http.Request, now time.Time, defaultHourSpan time.Duration) (store.BucketSize, time.Time, time.Time, error) {
	query := r.URL.Query()

	size := store.BucketHour
	span, maxSpan := defaultHourSpan, maxHourStatsSpan
	switch query.Get("bucket") {
	case "", "hour":
	case "day":
		size = store.BucketDay
		span, maxSpan = defaultDayStatsSpan, maxDayStatsSpan
	default:
		return "", time.Time{}, time.Time{}, errors.New("bucket must be hour or day")
	}

	to := now
	if raw := query.Get("to"); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return "", time.Time{}, time.Time{}, errors.New("to must be an RFC 3339 time")
		}
		to = t.UTC()
	}
	from := to.Add(-span)
	if raw := query.Get("from"); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return "", time.Time{}, time.Time{}, errors.New("from must be an RFC 3339 time")
		}
		from = t.UTC()
	}

	step := size.Duration()
	from = from.Truncate(step)
	if aligned := to.Truncate(step); !aligned.Equal(to) {
		to = aligned.Add(step)
	}
	if !from.Before(to) {
		return "", time.Time{}, time.Time{}, errors.New("from must be before to")
	}
	if to.Sub(from) > maxSpan {
		return "", time.Time{}, time.Time{}, fmt.Errorf("range must not exceed %d days for %s buckets", int(maxSpan.Hours()/24), size)
	}
	return size, from, to, nil
}

func (s *Server) findJob(w http.ResponseWriter, r *http.Request) (string, bool) {
	jobID := r.PathValue("job_id")
	if !jobIDPattern.MatchString(jobID) {
		writeProblem(w, http.StatusNotFound, newProblem("Not found", http.StatusNotFound, apigen.ErrorCodeNotFound, "job not found"))
		return "", false
	}
	if _, err := s.metrics.GetJob(r.Context(), jobID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeProblem(w, http.StatusNotFound, newProblem("Not found", http.StatusNotFound, apigen.ErrorCodeNotFound, "job "+jobID+" not found"))
			return "", false
		}
		internalError(w, "get job", err)
		return "", false
	}
	return jobID, true
}

func badQuery(w http.ResponseWriter, detail string) {
	writeProblem(w, http.StatusBadRequest, newProblem("Validation failed", http.StatusBadRequest, apigen.ErrorCodeValidationFailed, detail))
}

func internalError(w http.ResponseWriter, what string, err error) {
	log.Printf("%s: %v", what, err)
	writeProblem(w, http.StatusInternalServerError, newProblem("Internal server error", http.StatusInternalServerError, apigen.ErrorCodeInternal, ""))
}
