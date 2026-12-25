package monitor

import "time"

type Job struct {
	Settings        Settings
	MonitoringSince time.Time
}

type JobState struct {
	State          Status
	Since          time.Time
	NextStartDueAt time.Time
	LastRun        *Run
	LastRunState   RunState
}

func Evaluate(job Job, runs []Run, now time.Time) JobState {
	var last *Run
	activity := job.MonitoringSince
	for i := range runs {
		r := &runs[i]
		if last == nil || r.seenAfter(last) {
			last = r
		}
		if a := r.activity(); a.After(activity) {
			activity = a
		}
	}

	s := job.Settings
	st := JobState{
		NextStartDueAt: activity.Add(s.StartInterval + s.StartGrace),
	}
	if last != nil {
		lastCopy := *last
		st.LastRun = &lastCopy
		st.LastRunState = EvaluateRun(lastCopy, s, now)
		// A run may be allowed to last longer than the interval. It held back
		// the next start until it finished, so count from its finish.
		if last.Started() && last.Finished() && !last.Late && last.FinishedAt.After(st.NextStartDueAt) {
			st.NextStartDueAt = last.FinishedAt.Add(s.StartInterval + s.StartGrace)
		}
	}

	status := st.LastRunState.Status
	// The finish of a run from before monitoring started over may have been
	// rejected while the job was removed.
	abandoned := status == FinishOverdue && last.FirstSeenAt.Before(job.MonitoringSince)

	switch {
	case status == FinishOverdue && !abandoned:
		st.State, st.Since = FinishOverdue, st.LastRunState.FinishDueAt
	case status != Running && now.After(st.NextStartDueAt):
		st.State, st.Since = StartOverdue, st.NextStartDueAt
	case last == nil:
		st.State, st.Since = Pending, job.MonitoringSince
	case abandoned:
		st.State, st.Since = Pending, job.MonitoringSince
		if due := st.LastRunState.FinishDueAt; due.After(st.Since) {
			st.Since = due
		}
	default:
		st.State = status
		if last.Finished() {
			st.Since = last.FinishedAt
		} else {
			st.Since = last.StartedAt
		}
	}
	return st
}
