package main

import (
	"fmt"
	"io"
	"math/rand/v2"
	"time"
)

const (
	maxStartBudget  = time.Minute
	maxFinishBudget = 10 * time.Minute
)

func (d eventDelivery) withEnv(getenv func(string) string, stderr io.Writer) eventDelivery {
	d.startBudget = envDuration(getenv, stderr, "WOZNIAK_START_BUDGET", d.startBudget, maxStartBudget)
	d.finishBudget = envDuration(getenv, stderr, "WOZNIAK_FINISH_BUDGET", d.finishBudget, maxFinishBudget)

	// A backoff longer than the largest delivery budget can never be used.
	backoff := envDuration(getenv, stderr, "WOZNIAK_RETRY_BACKOFF", d.backoff, maxFinishBudget)
	maxBackoff := envDuration(getenv, stderr, "WOZNIAK_RETRY_MAX_BACKOFF", d.maxBackoff, maxFinishBudget)
	if backoff > maxBackoff {
		_, _ = fmt.Fprintf(stderr, "jobrun: WOZNIAK_RETRY_BACKOFF exceeds WOZNIAK_RETRY_MAX_BACKOFF; using %s and %s\n",
			d.backoff, d.maxBackoff)
		return d
	}
	d.backoff, d.maxBackoff = backoff, maxBackoff
	return d
}

func envDuration(getenv func(string) string, stderr io.Writer, name string, fallback, maximum time.Duration) time.Duration {
	raw := getenv(name)
	if raw == "" {
		return fallback
	}
	duration, err := time.ParseDuration(raw)
	if err != nil || duration <= 0 || duration > maximum {
		_, _ = fmt.Fprintf(stderr, "jobrun: %s must be a positive duration up to %s; using %s\n", name, maximum, fallback)
		return fallback
	}
	return duration
}

func retryPause(backoff time.Duration) time.Duration {
	spread := backoff / 5
	return backoff - spread + time.Duration(rand.Int64N(2*int64(spread)+1))
}
