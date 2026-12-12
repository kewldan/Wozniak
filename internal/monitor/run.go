package monitor

import (
	"bytes"
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	Pending       Status = "pending"
	Running       Status = "running"
	Succeeded     Status = "succeeded"
	Failed        Status = "failed"
	FinishOverdue Status = "finish_overdue"
	StartOverdue  Status = "start_overdue"
)

type Settings struct {
	StartInterval time.Duration
	MaxDuration   time.Duration
	StartGrace    time.Duration
	FinishGrace   time.Duration
}

func (s Settings) finishDueAt(startedAt time.Time) time.Time {
	return startedAt.Add(s.MaxDuration + s.FinishGrace)
}

type Run struct {
	ID          uuid.UUID
	FirstSeenAt time.Time
	StartedAt   time.Time
	FinishedAt  time.Time
	ExitCode    int
	Late        bool
}

func (r *Run) Started() bool  { return !r.StartedAt.IsZero() }
func (r *Run) Finished() bool { return !r.FinishedAt.IsZero() }

func (r *Run) ApplyStart(t time.Time) bool {
	if r.Started() {
		return false
	}
	r.StartedAt = t
	r.markSeen(t)
	return true
}

func (r *Run) ApplyFinish(s Settings, t time.Time, exitCode int) bool {
	if r.Finished() {
		return false
	}
	r.FinishedAt = t
	r.ExitCode = exitCode
	r.Late = r.Started() && t.After(s.finishDueAt(r.StartedAt))
	r.markSeen(t)
	return true
}

func (r *Run) markSeen(t time.Time) {
	if r.FirstSeenAt.IsZero() {
		r.FirstSeenAt = t
	}
}

func (r *Run) activity() time.Time {
	if r.Started() {
		return r.StartedAt
	}
	return r.FinishedAt
}

func (r *Run) seenAfter(o *Run) bool {
	if !r.FirstSeenAt.Equal(o.FirstSeenAt) {
		return r.FirstSeenAt.After(o.FirstSeenAt)
	}
	return bytes.Compare(r.ID[:], o.ID[:]) > 0
}

type RunState struct {
	Status      Status
	Late        bool
	FinishDueAt time.Time
}

func EvaluateRun(r Run, s Settings, now time.Time) RunState {
	var st RunState
	if r.Started() {
		st.FinishDueAt = s.finishDueAt(r.StartedAt)
	}

	switch {
	case r.Finished() && r.ExitCode == 0:
		st.Status, st.Late = Succeeded, r.Late
	case r.Finished():
		st.Status, st.Late = Failed, r.Late
	case now.After(st.FinishDueAt):
		st.Status, st.Late = FinishOverdue, true
	default:
		st.Status = Running
	}
	return st
}
