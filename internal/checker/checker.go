package checker

import (
	"context"
	"log"
	"time"

	"github.com/kewldan/Wozniak/internal/monitor"
	"github.com/kewldan/Wozniak/internal/store"
)

type Source func(ctx context.Context, now time.Time) ([]store.JobStatus, error)

type Change struct {
	JobID string
	From  monitor.Status
	To    monitor.Status
	Since time.Time
}

type Checker struct {
	source   Source
	interval time.Duration
	onChange func(Change)
	now      func() time.Time
	last     map[string]monitor.Status
}

func New(source Source, interval time.Duration, onChange func(Change)) *Checker {
	return &Checker{
		source:   source,
		interval: interval,
		onChange: onChange,
		now:      time.Now,
		last:     make(map[string]monitor.Status),
	}
}

func (c *Checker) Check(ctx context.Context) error {
	statuses, err := c.source(ctx, c.now().UTC())
	if err != nil {
		return err
	}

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
	return nil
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
