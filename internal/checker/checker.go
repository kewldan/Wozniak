// Package checker evaluates all jobs on a timer: it queues alerts and logs
// state changes caused by time alone.
package checker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/kewldan/Wozniak/internal/monitor"
	"github.com/kewldan/Wozniak/internal/store"
)

// Source evaluates every job at now.
type Source func(ctx context.Context, now time.Time) ([]store.JobStatus, error)

// Observer queues alerts for the evaluated states.
type Observer func(ctx context.Context, statuses []store.JobStatus) error

type Change struct {
	JobID string
	From  monitor.Status
	To    monitor.Status
	Since time.Time
}

type Checker struct {
	source   Source
	observe  Observer
	interval time.Duration
	onChange func(Change)
	now      func() time.Time
	last     map[string]monitor.Status
}

// New returns a checker. observe is nil when alerts are off.
func New(source Source, observe Observer, interval time.Duration, onChange func(Change)) *Checker {
	return &Checker{
		source:   source,
		observe:  observe,
		interval: interval,
		onChange: onChange,
		now:      time.Now,
		last:     make(map[string]monitor.Status),
	}
}

// Check runs one iteration. It gives up after one interval so that a stuck
// query cannot stop the monitoring. Changes are reported even if alerts could
// not be queued: the next iteration queues them.
func (c *Checker) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeoutCause(ctx, c.interval, fmt.Errorf("gave up after %s", c.interval))
	defer cancel()

	statuses, err := c.source(ctx, c.now().UTC())
	if err != nil {
		return withCause(ctx, err)
	}
	c.report(statuses)

	if c.observe != nil {
		if err := c.observe(ctx, statuses); err != nil {
			return withCause(ctx, fmt.Errorf("queue notifications: %w", err))
		}
	}
	return nil
}

func withCause(ctx context.Context, err error) error {
	if cause := context.Cause(ctx); cause != nil && !errors.Is(err, cause) {
		return fmt.Errorf("%w: %w", cause, err)
	}
	return err
}

func (c *Checker) report(statuses []store.JobStatus) {
	seen := make(map[string]bool, len(statuses))
	for _, s := range statuses {
		seen[s.Job.ID] = true
		prev, known := c.last[s.Job.ID]
		if known && prev == s.State.State {
			continue
		}
		c.last[s.Job.ID] = s.State.State
		c.onChange(Change{
			JobID: s.Job.ID,
			From:  prev,
			To:    s.State.State,
			Since: s.State.Since,
		})
	}

	for id := range c.last {
		if !seen[id] {
			delete(c.last, id)
		}
	}
}

func (c *Checker) Run(ctx context.Context) {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()

	for {
		if err := c.Check(ctx); err != nil && ctx.Err() == nil {
			log.Printf("deadline check: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func LogChange(ch Change) {
	if ch.From == "" {
		log.Printf("job %s: %s since %s",
			ch.JobID, ch.To, ch.Since.UTC().Format(time.RFC3339))
		return
	}
	log.Printf("job %s: %s -> %s since %s",
		ch.JobID, ch.From, ch.To, ch.Since.UTC().Format(time.RFC3339))
}
