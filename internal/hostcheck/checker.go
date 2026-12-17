package hostcheck

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/hostmetrics"
	"github.com/kewldan/Wozniak/internal/store"
)

type Store interface {
	ListHosts(ctx context.Context) ([]store.Host, error)
	RecordHostCheck(ctx context.Context, arg store.RecordHostCheckParams) error
	RecordHostSamples(ctx context.Context, host string, at time.Time, samples []hostmetrics.Sample) error
}

type ProbeFunc func(ctx context.Context, address string) Result

type Change struct {
	Host  string
	From  apigen.HostState
	To    apigen.HostState
	Since time.Time
	Error string
}

type Checker struct {
	hosts    []config.HostSpec
	store    Store
	probe    ProbeFunc
	interval time.Duration
	onChange func(Change)
	now      func() time.Time
	status   map[string]Status
}

func New(hosts []config.HostSpec, s Store, probe ProbeFunc, interval time.Duration, onChange func(Change)) *Checker {
	return &Checker{
		hosts:    hosts,
		store:    s,
		probe:    probe,
		interval: interval,
		onChange: onChange,
		now:      time.Now,
	}
}

type observation struct {
	result Result
	at     time.Time
}

func (c *Checker) Check(ctx context.Context) error {
	if c.status == nil {
		if err := c.load(ctx); err != nil {
			return err
		}
	}

	observed := make([]observation, len(c.hosts))
	var wg sync.WaitGroup
	for i, host := range c.hosts {
		wg.Go(func() {
			result := c.probe(ctx, host.Address)
			observed[i] = observation{result: result, at: c.now().UTC()}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}

	var problems []error
	for i, host := range c.hosts {
		prev := c.status[host.Name]
		obs := observed[i]
		next := Next(prev, obs.result, obs.at)
		// Commit samples before publishing the poll timestamp. Otherwise a
		// reader can briefly see the new poll with the previous scrape.
		if len(obs.result.Samples) > 0 {
			if err := c.store.RecordHostSamples(ctx, host.Name, obs.at, obs.result.Samples); err != nil {
				problems = append(problems, fmt.Errorf("record metrics of host %s: %w", host.Name, err))
			}
		}
		if err := c.store.RecordHostCheck(ctx, record(host.Name, next, obs)); err != nil {
			problems = append(problems, fmt.Errorf("record check of host %s: %w", host.Name, err))
			continue
		}
		c.status[host.Name] = next
		if next.State != prev.State {
			c.onChange(Change{Host: host.Name, From: prev.State, To: next.State, Since: next.Since, Error: obs.result.Error})
		}
	}
	return errors.Join(problems...)
}

func (c *Checker) load(ctx context.Context) error {
	rows, err := c.store.ListHosts(ctx)
	if err != nil {
		return fmt.Errorf("load hosts: %w", err)
	}
	status := make(map[string]Status, len(rows))
	for _, row := range rows {
		status[row.Name] = Status{State: apigen.HostState(row.State), Since: row.StateSince}
	}
	c.status = status
	return nil
}

func record(name string, next Status, obs observation) store.RecordHostCheckParams {
	params := store.RecordHostCheckParams{
		Name:       name,
		State:      string(next.State),
		StateSince: next.Since,
		CheckedAt:  &obs.at,
	}
	if obs.result.OK() {
		health := obs.result.Health
		started := health.StartedAt.UTC()
		params.SeenAt = &obs.at
		params.AgentVersion = &health.Version
		params.AgentStartedAt = &started
		return params
	}
	params.LastError = &obs.result.Error
	return params
}

func (c *Checker) Run(ctx context.Context) {
	if len(c.hosts) == 0 {
		return
	}
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()

	for {
		if err := c.Check(ctx); err != nil && ctx.Err() == nil {
			log.Printf("host check: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func LogChange(ch Change) {
	reason := ""
	if ch.Error != "" {
		reason = " (" + ch.Error + ")"
	}
	log.Printf("host %s: %s -> %s since %s%s",
		ch.Host, ch.From, ch.To, ch.Since.UTC().Format(time.RFC3339), reason)
}
