package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/store"
)

type HostMetricsReader interface {
	LatestHostMetrics(context.Context, string) ([]store.HostMetricPoint, error)
	HostMetricHistory(context.Context, string, store.BucketSize, time.Time, time.Time) ([]store.HostMetricPoint, error)
}

func (s *Server) handleHostMetrics(w http.ResponseWriter, r *http.Request) {
	size, from, to, err := metricsRange(r, time.Now().UTC(), 24*time.Hour)
	if err != nil {
		badQuery(w, err.Error())
		return
	}
	ctx := r.Context()
	host := r.PathValue("host")
	machine, err := s.hosts.GetHost(ctx, host)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeProblem(w, http.StatusNotFound, newProblem("Not found", http.StatusNotFound, apigen.ErrorCodeNotFound, "host "+host+" not found"))
		} else {
			internalError(w, "get host", err)
		}
		return
	}
	latest, err := s.hostMetrics.LatestHostMetrics(ctx, host)
	if err != nil {
		internalError(w, "latest host metrics", err)
		return
	}
	points, err := s.hostMetrics.HostMetricHistory(ctx, host, size, from, to)
	if err != nil {
		internalError(w, "host metrics history", err)
		return
	}
	stale := len(latest) > 0 && (machine.State != string(apigen.Online) ||
		machine.LastCheckedAt != nil && machine.LastCheckedAt.After(latest[0].At))
	writeJSON(w, http.StatusOK, apigen.HostMetrics{
		Host: host, Bucket: apigen.StatsBucketSize(size), From: from, To: to,
		Latest: hostMetricPoints(latest), Items: hostMetricPoints(points), Stale: stale,
	})
}

func hostMetricPoints(rows []store.HostMetricPoint) []apigen.HostMetricPoint {
	points := make([]apigen.HostMetricPoint, 0, len(rows))
	for _, row := range rows {
		point := apigen.HostMetricPoint{
			At: row.At.UTC(), Metric: apigen.HostMetricPointMetric(row.Metric), Value: row.Value,
		}
		if row.Mount != "" {
			point.Mount = &row.Mount
		}
		points = append(points, point)
	}
	return points
}
