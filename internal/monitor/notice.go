package monitor

import "time"

// Problem is what the last alert of a job was about. A zero Status means the
// job has no active problem.
type Problem struct {
	Status Status
	Since  time.Time
}

// NextProblem decides what a newly observed state means for alerts: the
// problem to remember and the status to announce, empty when there is nothing
// new to say.
//
// Pending and running prove neither a problem nor a recovery. A failed or
// succeeded state counts as news only when its run finished after the
// remembered problem began: a changed interval can bring back the state of an
// old run without any new run.
func NextProblem(prev Problem, job Job, state JobState) (Problem, Status) {
	switch state.State {
	case StartOverdue, FinishOverdue:
		if prev.Status == state.State {
			return prev, ""
		}
		return Problem{Status: state.State, Since: state.Since}, state.State

	case Failed, Succeeded:
		finished := state.LastRun.FinishedAt
		if finished.Before(job.MonitoringSince) {
			return prev, ""
		}
		fresh := prev.Status == "" || finished.After(prev.Since)
		var next Problem
		if state.State == Failed {
			if prev.Status == Failed {
				return prev, ""
			}
			next = Problem{Status: Failed, Since: finished}
		} else if prev.Status == "" {
			return prev, ""
		}
		if !fresh {
			return next, ""
		}
		return next, state.State
	}
	return prev, ""
}

// NextProblemOnFinish is NextProblem at the moment the finish of a run is
// stored. It also announces failures the job state does not show: of a run that
// is not the latest one, and of a run that ended after the next start was due.
func NextProblemOnFinish(prev Problem, job Job, state JobState, finished Run) (Problem, Status) {
	if finished.ExitCode != 0 && state.LastRun.ID == finished.ID {
		return NextProblem(prev, job, JobState{State: Failed, LastRun: &finished})
	}
	next, announce := NextProblem(prev, job, state)
	if finished.ExitCode == 0 || announce != "" || next.Status != "" {
		return next, announce
	}
	return Problem{Status: Failed, Since: finished.FinishedAt}, Failed
}
