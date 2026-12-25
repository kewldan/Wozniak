package hostcheck

import (
	"time"

	"github.com/kewldan/Wozniak/internal/agentapi"
	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/hostmetrics"
)

const FailuresToChange = 2

type Result struct {
	State   apigen.HostState
	Error   string
	Health  agentapi.AgentHealth
	Samples []hostmetrics.Sample
}

func (r Result) OK() bool {
	return r.State == apigen.Online
}

type Status struct {
	State        apigen.HostState
	Since        time.Time
	Failures     int
	FailingSince time.Time
	// The current run of failures of one kind.
	Kind         apigen.HostState
	KindFailures int
	KindSince    time.Time
}

func failed(state apigen.HostState) bool {
	return state == apigen.AgentDown || state == apigen.Unreachable
}

// Next applies one poll. A machine goes down after FailuresToChange failures
// in a row of any kind and takes the latest kind; once down, it changes the
// kind only after as many failures of the other kind in a row.
func Next(prev Status, result Result, at time.Time) Status {
	if result.OK() {
		if prev.State == apigen.Online {
			return Status{State: apigen.Online, Since: prev.Since}
		}
		return Status{State: apigen.Online, Since: at}
	}

	next := prev
	next.Failures++
	if prev.Failures == 0 {
		next.FailingSince = at
	}
	if prev.Kind != result.State {
		next.Kind, next.KindFailures, next.KindSince = result.State, 0, at
	}
	next.KindFailures++

	if prev.State == result.State {
		return next
	}
	if failed(prev.State) {
		if next.KindFailures >= FailuresToChange {
			next.State, next.Since = result.State, next.KindSince
		}
		return next
	}
	if next.Failures >= FailuresToChange {
		next.State, next.Since = result.State, next.FailingSince
	}
	return next
}
