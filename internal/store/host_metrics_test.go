package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/hostmetrics"
	"github.com/kewldan/Wozniak/internal/store"
)

func TestHostMetricsLatestAndAggregates(t *testing.T) {
	pool := startServer(t, testDatabase(t), []config.JobSpec{{ID: "test-job", Name: "Test", StartInterval: time.Hour, MaxDuration: time.Minute}})
	defer pool.Close()
	ctx := context.Background()
	if _, err := store.SyncHosts(ctx, pool, []config.HostSpec{{Name: "vm-01", Address: "localhost:9105"}}); err != nil {
		t.Fatal(err)
	}
	q := store.New(pool)
	day := time.Now().UTC().Truncate(24 * time.Hour).Add(-48 * time.Hour)
	for i, load := range []float64{2, 4} {
		at := day.Add(time.Duration(i+1) * time.Minute)
		samples := []hostmetrics.Sample{{Metric: hostmetrics.Load1, Value: load}, {Metric: hostmetrics.DiskAvailable, Mount: "/", Value: load * 100}}
		for range 2 {
			if err := q.RecordHostSamples(ctx, "vm-01", at, samples); err != nil {
				t.Fatal(err)
			}
		}
	}
	latest, err := q.LatestHostMetrics(ctx, "vm-01")
	if err != nil || len(latest) != 2 || latest[1].Value != 4 {
		t.Fatalf("latest = %+v, %v", latest, err)
	}

	for _, tc := range []struct {
		view   string
		bucket store.BucketSize
	}{
		{"host_samples_hourly", store.BucketHour},
		{"host_samples_daily", store.BucketDay},
	} {
		refreshAggregate(t, pool, tc.view)
		points, err := q.HostMetricHistory(ctx, "vm-01", tc.bucket, day, day.Add(24*time.Hour))
		if err != nil || len(points) != 2 || points[0].Mount != "/" || points[0].Value != 300 || points[1].Value != 3 {
			t.Fatalf("%s points = %+v, %v", tc.bucket, points, err)
		}
	}
}
