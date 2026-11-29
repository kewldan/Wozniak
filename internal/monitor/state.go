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
	}

	switch {
	case last != nil && st.LastRunState.Status == FinishOverdue:
		st.State, st.Since = FinishOverdue, st.LastRunState.FinishDueAt
	case now.After(st.NextStartDueAt):
		st.State, st.Since = StartOverdue, st.NextStartDueAt
	case last == nil:
		st.State, st.Since = Pending, job.MonitoringSince
	default:
		st.State = st.LastRunState.Status
		if last.Finished() {
			st.Since = last.FinishedAt
		} else {
			st.Since = last.StartedAt
		}
	}
	return st
}
