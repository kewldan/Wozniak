package hostcheck

import (
	"testing"
	"time"

	"github.com/kewldan/Wozniak/internal/apigen"
)

func TestNext(t *testing.T) {
	t0 := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	at := func(seconds int) time.Time { return t0.Add(time.Duration(seconds) * time.Second) }
	ok := Result{State: apigen.Online}
	refused := Result{State: apigen.AgentDown, Error: "connection refused"}
	timeout := Result{State: apigen.Unreachable, Error: "no answer within 3 s"}

	type step struct {
		result Result
		at     int
		state  apigen.HostState
		since  int
	}
	for _, tc := range []struct {
		name  string
		start Status
		steps []step
	}{
		{
			name:  "first answer",
			start: Status{State: apigen.Unknown, Since: t0},
			steps: []step{{ok, 15, apigen.Online, 15}, {ok, 30, apigen.Online, 15}},
		},
		{
			name:  "one failure does not change the state",
			start: Status{State: apigen.Online, Since: t0},
			steps: []step{{refused, 15, apigen.Online, 0}, {ok, 30, apigen.Online, 0}, {refused, 45, apigen.Online, 0}},
		},
		{
			name:  "two failures in a row date back to the first",
			start: Status{State: apigen.Online, Since: t0},
			steps: []step{{refused, 15, apigen.Online, 0}, {refused, 30, apigen.AgentDown, 15}, {refused, 45, apigen.AgentDown, 15}},
		},
		{
			name:  "latest failure kind wins",
			start: Status{State: apigen.Online, Since: t0},
			steps: []step{{refused, 15, apigen.Online, 0}, {timeout, 30, apigen.Unreachable, 15}},
		},
		{
			name:  "failure kind changes while down",
			start: Status{State: apigen.Online, Since: t0},
			steps: []step{{timeout, 15, apigen.Online, 0}, {timeout, 30, apigen.Unreachable, 15}, {refused, 45, apigen.Unreachable, 15}, {refused, 60, apigen.AgentDown, 45}},
		},
		{
			name:  "alternating failure kinds do not flap",
			start: Status{State: apigen.Online, Since: t0},
			steps: []step{{refused, 15, apigen.Online, 0}, {timeout, 30, apigen.Unreachable, 15}, {refused, 45, apigen.Unreachable, 15}, {timeout, 60, apigen.Unreachable, 15}, {refused, 75, apigen.Unreachable, 15}},
		},
		{
			name:  "never answered",
			start: Status{State: apigen.Unknown, Since: t0},
			steps: []step{{timeout, 15, apigen.Unknown, 0}, {timeout, 30, apigen.Unreachable, 15}},
		},
		{
			name:  "recovery resets the streak",
			start: Status{State: apigen.AgentDown, Since: t0},
			steps: []step{{ok, 15, apigen.Online, 15}, {refused, 30, apigen.Online, 15}, {ok, 45, apigen.Online, 15}, {refused, 60, apigen.Online, 15}, {refused, 75, apigen.AgentDown, 60}},
		},
		{
			name:  "state loaded after a restart",
			start: Status{State: apigen.AgentDown, Since: t0},
			steps: []step{{refused, 15, apigen.AgentDown, 0}, {refused, 30, apigen.AgentDown, 0}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status := tc.start
			for i, s := range tc.steps {
				status = Next(status, s.result, at(s.at))
				if status.State != s.state || !status.Since.Equal(at(s.since)) {
					t.Fatalf("step %d: %s since +%s, want %s since +%ds",
						i+1, status.State, status.Since.Sub(t0), s.state, s.since)
				}
			}
		})
	}
}
