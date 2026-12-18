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
}

func failed(state apigen.HostState) bool {
	return state == apigen.AgentDown || state == apigen.Unreachable
}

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
	if next.Failures < FailuresToChange || prev.State == result.State {
		return next
	}

	next.State = result.State
	if failed(prev.State) {
		next.Since = at
	} else {
		next.Since = next.FailingSince
	}
	return next
}
