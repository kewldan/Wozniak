package store_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/monitor"
	"github.com/kewldan/Wozniak/internal/store"
)

// The SQL filters must select exactly what monitor.EvaluateRun reports.
func TestListRunsByJobFiltersMatchEvaluateRun(t *testing.T) {
	ctx := t.Context()
	// max_duration + finish_grace is 90 s.
	spec := config.JobSpec{ID: "a", Name: "a", StartInterval: time.Hour, MaxDuration: time.Minute, FinishGrace: 30 * time.Second}
	other := spec
	other.ID = "b"
	pool := startServer(t, testDatabase(t), []config.JobSpec{spec, other})
	defer pool.Close()
	q := store.New(pool)

	now := time.Now().UTC().Truncate(time.Microsecond)
	due := now.Add(-90 * time.Second)
	for i, start := range []time.Time{due.Add(-time.Hour), due.Add(-time.Microsecond), due, due.Add(time.Microsecond), now} {
		insertRun(t, pool, "a", start, &start, nil, 0, false)
		for code, late := range []bool{false, true} {
			end := start.Add(time.Second)
			insertRun(t, pool, "a", start, &start, &end, code*(i%2), late)
			insertRun(t, pool, "a", end, nil, &end, code, false)
		}
		insertRun(t, pool, "b", start, &start, nil, 0, false)
	}
	job, err := q.GetJob(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}

	yes, no := true, false
	statuses := []*string{nil}
	for _, s := range []monitor.Status{monitor.Running, monitor.Succeeded, monitor.Failed, monitor.FinishOverdue} {
		value := string(s)
		statuses = append(statuses, &value)
	}
	// Half a microsecond past a deadline already counts as past it.
	for _, at := range []time.Time{now, now.Add(500 * time.Nanosecond), now.Add(time.Microsecond)} {
		all, err := q.ListRunsByJob(ctx, store.ListRunsByJobParams{JobID: "a", RowLimit: 100, Now: at})
		if err != nil || len(all) != 25 {
			t.Fatalf("all runs = %d, %v; want 25", len(all), err)
		}
		for _, status := range statuses {
			for _, late := range []*bool{nil, &yes, &no} {
				for _, oldest := range []bool{false, true} {
					var want []uuid.UUID
					for _, run := range all {
						state := monitor.EvaluateRun(run.Monitor(), job.Settings(), at)
						if (status == nil || string(state.Status) == *status) && (late == nil || state.Late == *late) {
							want = append(want, run.RunID)
						}
					}
					if oldest {
						slices.Reverse(want)
					}
					got := pageThrough(t, q, store.ListRunsByJobParams{
						JobID: "a", RowLimit: 2, Status: status, Late: late, OldestFirst: oldest, Now: at,
					})
					if !slices.Equal(got, want) {
						t.Errorf("%s: got %d runs, want %d in order", describe(status, late, oldest), len(got), len(want))
					}
				}
			}
		}
	}
}

func pageThrough(t *testing.T, q *store.Queries, params store.ListRunsByJobParams) []uuid.UUID {
	t.Helper()
	var ids []uuid.UUID
	for {
		runs, err := q.ListRunsByJob(context.Background(), params)
		if err != nil {
			t.Fatal(err)
		}
		for _, run := range runs {
			ids = append(ids, run.RunID)
		}
		if len(runs) < int(params.RowLimit) {
			return ids
		}
		last := runs[len(runs)-1]
		params.BeforeSeenAt, params.BeforeRunID = &last.FirstSeenAt, &last.RunID
	}
}

func describe(status *string, late *bool, oldest bool) string {
	s, l := "any", "any"
	if status != nil {
		s = *status
	}
	if late != nil {
		l = fmt.Sprint(*late)
	}
	return fmt.Sprintf("status=%s late=%s oldest=%v", s, l, oldest)
}

func TestJobViewMatchesJobViews(t *testing.T) {
	ctx := t.Context()
	spec := func(id string) config.JobSpec {
		return config.JobSpec{ID: id, Name: id, StartInterval: time.Hour, MaxDuration: time.Minute}
	}
	pool := startServer(t, testDatabase(t), []config.JobSpec{spec("empty"), spec("gone"), spec("mixed")})
	defer pool.Close()
	q := store.New(pool)

	now := time.Now().UTC().Truncate(time.Microsecond)
	for i, code := range []int{1, 0, 0, 0} {
		seen := now.Add(time.Duration(i-10) * time.Second)
		insertRun(t, pool, "mixed", seen, &seen, &seen, code, false)
	}
	// Outside both the weekly and the median window.
	old := now.Add(-91 * 24 * time.Hour)
	insertRun(t, pool, "mixed", old, &old, &old, 1, false)
	if _, err := pool.Exec(ctx, "UPDATE runs SET reported_duration_ms = CASE WHEN first_seen_at = $1 THEN 900000 ELSE 7 END", old); err != nil {
		t.Fatal(err)
	}
	insertRun(t, pool, "gone", now, &now, &now, 0, false)
	var goneRun uuid.UUID
	if err := pool.QueryRow(ctx, "SELECT run_id FROM runs WHERE job_id = 'gone'").Scan(&goneRun); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SyncJobs(ctx, pool, []config.JobSpec{spec("empty"), spec("mixed")}); err != nil {
		t.Fatal(err)
	}

	views, err := q.JobViews(ctx, now)
	if err != nil || len(views) != 2 {
		t.Fatalf("views = %+v, %v; want 2", views, err)
	}
	for _, want := range views {
		got, err := q.JobView(ctx, want.Status.Job.ID, now)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status.State.State != want.Status.State.State || (got.LastRun == nil) != (want.LastRun == nil) ||
			(got.WeeklySuccessPercent == nil) != (want.WeeklySuccessPercent == nil) {
			t.Errorf("JobView = %+v, JobViews = %+v", got, want)
		}
	}
	mixed := views[1]
	if mixed.LastRun == nil || mixed.LastRun.RunID != mixed.Status.State.LastRun.ID || *mixed.WeeklySuccessPercent != 75 {
		t.Errorf("mixed = %+v, want the evaluated run and 75%%", mixed)
	}
	if median, err := q.MedianDuration(ctx, "mixed"); err != nil || median == nil || *median != 7 {
		t.Errorf("median = %v, %v; want 7 from the last 90 days", median, err)
	}
	for _, id := range []string{"gone", "unknown"} {
		if _, err := q.JobView(ctx, id, now); !errors.Is(err, store.ErrJobNotFound) {
			t.Errorf("JobView(%s) error = %v, want ErrJobNotFound", id, err)
		}
	}
	if _, err := q.RunMetrics(ctx, goneRun); !errors.Is(err, store.ErrRunNotFound) {
		t.Errorf("metrics of a removed job's run: %v, want ErrRunNotFound", err)
	}
}
