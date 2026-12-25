package api

import (
	"context"
	"net/http"
	"time"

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
		badQuery(w, err)
		return
	}
	machine, ok := s.findHost(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	host := machine.Name
	latest, err := s.hostMetrics.LatestHostMetrics(ctx, host)
	if err != nil {
		storeError(w, r, "latest host metrics", err)
		return
	}
	points, err := s.hostMetrics.HostMetricHistory(ctx, host, size, from, to)
	if err != nil {
		storeError(w, r, "host metrics history", err)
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
