package checker

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kewldan/Wozniak/internal/monitor"
	"github.com/kewldan/Wozniak/internal/store"
)

func status(id string, state monitor.Status, since time.Time) store.JobStatus {
	return store.JobStatus{
		Job:   store.Job{ID: id},
		State: monitor.JobState{State: state, Since: since},
	}
}

type recorder struct {
	mu      sync.Mutex
	changes []Change
}

func (r *recorder) add(ch Change) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.changes = append(r.changes, ch)
}

func (r *recorder) take() []Change {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.changes
	r.changes = nil
	return out
}

func TestCheckReportsOnlyTransitions(t *testing.T) {
	t0 := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	t1 := t0.Add(6 * time.Minute)

	rounds := [][]store.JobStatus{
		{status("a", monitor.Pending, t0), status("b", monitor.Running, t0)},
		{status("a", monitor.Pending, t0), status("b", monitor.Running, t0)},
		{status("a", monitor.StartOverdue, t1), status("b", monitor.Running, t0)},
		{status("a", monitor.StartOverdue, t1)},
		{status("a", monitor.StartOverdue, t1), status("b", monitor.Running, t0)},
	}
	want := [][]Change{
		{
			{JobID: "a", To: monitor.Pending, Since: t0},
			{JobID: "b", To: monitor.Running, Since: t0},
		},
		nil,
		{{JobID: "a", From: monitor.Pending, To: monitor.StartOverdue, Since: t1}},
		nil,
		{{JobID: "b", To: monitor.Running, Since: t0}},
	}

	round := 0
	var rec recorder
	c := New(func(context.Context, time.Time) ([]store.JobStatus, error) {
		return rounds[round], nil
	}, nil, time.Minute, rec.add)

	for round = range rounds {
		if err := c.Check(context.Background()); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if got := rec.take(); !reflect.DeepEqual(got, want[round]) {
			t.Errorf("round %d: got %+v, want %+v", round, got, want[round])
		}
	}
}

func TestCheckPassesNowAndErrors(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.FixedZone("MSK", 3*3600))
	boom := errors.New("boom")

	var gotNow time.Time
	c := New(func(_ context.Context, n time.Time) ([]store.JobStatus, error) {
		gotNow = n
		return nil, boom
	}, nil, time.Minute, func(Change) { t.Error("unexpected change") })
	c.now = func() time.Time { return now }

	if err := c.Check(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
	if !gotNow.Equal(now) || gotNow.Location() != time.UTC {
		t.Errorf("got now %v, want %v in UTC", gotNow, now)
	}
}

func TestRunChecksImmediatelyAndOnEveryTick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var mu sync.Mutex
		var calls []time.Duration
		c := New(func(context.Context, time.Time) ([]store.JobStatus, error) {
			mu.Lock()
			defer mu.Unlock()
			calls = append(calls, time.Since(start))
			if len(calls) == 2 {
				return nil, errors.New("database is down")
			}
			return nil, nil
		}, nil, 15*time.Second, func(Change) {})

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			c.Run(ctx)
			close(done)
		}()

		time.Sleep(46 * time.Second)
		cancel()
		synctest.Wait()

		select {
		case <-done:
		default:
			t.Fatal("Run did not return after cancel")
		}

		want := []time.Duration{0, 15 * time.Second, 30 * time.Second, 45 * time.Second}
		mu.Lock()
		defer mu.Unlock()
		if !reflect.DeepEqual(calls, want) {
			t.Errorf("got checks at %v, want %v", calls, want)
		}
	})
}

func TestLogChange(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(os.Stderr)
		log.SetFlags(log.LstdFlags)
	})

	since := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	LogChange(Change{JobID: "a", To: monitor.Pending, Since: since})
	LogChange(Change{
		JobID: "a", From: monitor.Pending, To: monitor.StartOverdue, Since: since,
	})

	want := "job a: pending since 2026-12-02T10:00:00Z\n" +
		"job a: pending -> start_overdue since 2026-12-02T10:00:00Z\n"
	if got := buf.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCheckObservesAfterReporting(t *testing.T) {
	want := []store.JobStatus{status("a", monitor.Failed, time.Now())}
	boom := errors.New("boom")
	var observed []store.JobStatus
	var rec recorder
	c := New(func(context.Context, time.Time) ([]store.JobStatus, error) { return want, nil },
		func(_ context.Context, statuses []store.JobStatus) error {
			observed = statuses
			return boom
		}, time.Minute, rec.add)

	if err := c.Check(t.Context()); !errors.Is(err, boom) {
		t.Fatalf("Check() = %v, want the observer error", err)
	}
	if !reflect.DeepEqual(observed, want) || len(rec.take()) != 1 {
		t.Errorf("observed = %+v; want the states observed and the change reported", observed)
	}
}

func TestRunSurvivesAStuckQuery(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		c := New(func(ctx context.Context, _ time.Time) ([]store.JobStatus, error) {
			if calls++; calls == 2 {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return nil, nil
		}, nil, 15*time.Second, func(Change) {})
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			c.Run(ctx)
		}()
		time.Sleep(time.Minute + time.Second)
		cancel()
		<-done
		if calls < 4 {
			t.Errorf("checks in a minute = %d, want them to go on after the stuck one", calls)
		}
	})
	if !strings.Contains(logs.String(), "gave up after 15s") {
		t.Errorf("log = %q, want the timeout reported", logs.String())
	}
}
