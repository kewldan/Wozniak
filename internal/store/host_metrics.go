package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/kewldan/Wozniak/internal/hostmetrics"
)

type HostMetricPoint struct {
	At time.Time
	hostmetrics.Sample
}

func (q *Queries) RecordHostSamples(ctx context.Context, host string, at time.Time, samples []hostmetrics.Sample) error {
	names := make([]string, 0, len(samples))
	mounts := make([]string, 0, len(samples))
	values := make([]float64, 0, len(samples))
	for _, sample := range samples {
		names = append(names, sample.Metric)
		mounts = append(mounts, sample.Mount)
		values = append(values, sample.Value)
	}
	_, err := q.db.Exec(ctx, `
INSERT INTO host_samples (host_name, at, metric, mount, value)
SELECT $1, $2, metric, mount, value
FROM unnest($3::text[], $4::text[], $5::double precision[]) AS s(metric, mount, value)
ON CONFLICT DO NOTHING`, host, at, names, mounts, values)
	return err
}

func (q *Queries) LatestHostMetrics(ctx context.Context, host string) ([]HostMetricPoint, error) {
	return q.readHostMetricPoints(ctx, `
SELECT at, metric, mount, value
FROM host_samples
WHERE host_name = $1 AND at = (SELECT max(at) FROM host_samples WHERE host_name = $1)
ORDER BY metric, mount`, host)
}

func (q *Queries) HostMetricHistory(ctx context.Context, host string, size BucketSize, from, to time.Time) ([]HostMetricPoint, error) {
	var view string
	switch size {
	case BucketHour:
		view = "host_samples_hourly"
	case BucketDay:
		view = "host_samples_daily"
	default:
		return nil, fmt.Errorf("unsupported host metric bucket %q", size)
	}
	return q.readHostMetricPoints(ctx, `
SELECT bucket, metric, mount, value FROM `+view+`
WHERE host_name = $1 AND bucket >= $2 AND bucket < $3
ORDER BY bucket, metric, mount`, host, from, to)
}

func (q *Queries) readHostMetricPoints(ctx context.Context, sql string, args ...any) ([]HostMetricPoint, error) {
	rows, err := q.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (HostMetricPoint, error) {
		var point HostMetricPoint
		err := row.Scan(&point.At, &point.Metric, &point.Mount, &point.Value)
		return point, err
	})
}
