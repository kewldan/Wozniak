package monitor

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNextProblem(t *testing.T) {
	job := Job{Settings: docSettings, MonitoringSince: docMonitoringSince}
	state := func(status Status, since string) JobState {
		st := JobState{State: status, Since: at(since)}
		if status == Failed || status == Succeeded {
			st.LastRun = &Run{FinishedAt: at(since)}
		}
		return st
	}
	problem := func(status Status, since string) Problem { return Problem{status, at(since)} }
	none := Problem{}

	for _, tc := range []struct {
		name     string
		prev     Problem
		state    JobState
		want     Problem
		announce Status
	}{
		{"healthy job stays quiet", none, state(Succeeded, "10:05:00"), none, ""},
		{"first failure", none, state(Failed, "10:05:00"), problem(Failed, "10:05:00"), Failed},
		{"repeated failure", problem(Failed, "10:05:00"), state(Failed, "10:10:00"), problem(Failed, "10:05:00"), ""},
		{"missed start", none, state(StartOverdue, "10:06:00"), problem(StartOverdue, "10:06:00"), StartOverdue},
		{"same missed start", problem(StartOverdue, "10:06:00"), state(StartOverdue, "10:06:00"), problem(StartOverdue, "10:06:00"), ""},
		{"another problem", problem(Failed, "10:05:00"), state(StartOverdue, "10:11:00"), problem(StartOverdue, "10:11:00"), StartOverdue},
		{"missing finish", none, state(FinishOverdue, "10:06:00"), problem(FinishOverdue, "10:06:00"), FinishOverdue},
		{"running is not a recovery", problem(Failed, "10:05:00"), state(Running, "10:10:00"), problem(Failed, "10:05:00"), ""},
		{"pending is not a recovery", problem(StartOverdue, "10:06:00"), state(Pending, "10:00:00"), problem(StartOverdue, "10:06:00"), ""},
		{"recovery", problem(FinishOverdue, "10:06:00"), state(Succeeded, "10:07:00"), none, Succeeded},
		{"failure after a missed start", problem(StartOverdue, "10:06:00"), state(Failed, "10:07:00"), problem(Failed, "10:07:00"), Failed},
		{"longer interval brings an old success back", problem(StartOverdue, "10:11:00"), state(Succeeded, "10:05:00"), none, ""},
		{"longer interval brings an old failure back", problem(StartOverdue, "10:11:00"), state(Failed, "10:05:00"), problem(Failed, "10:05:00"), ""},
		{"problem of an older version without a time", Problem{Status: Failed}, state(Succeeded, "10:05:00"), none, Succeeded},
		{"failure from before monitoring started over", none, state(Failed, "09:00:00"), none, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, announce := NextProblem(tc.prev, job, tc.state)
			if got != tc.want || announce != tc.announce {
				t.Errorf("NextProblem() = %+v, %q; want %+v, %q", got, announce, tc.want, tc.announce)
			}
		})
	}
}

func TestNextProblemOnFinish(t *testing.T) {
	job := Job{Settings: docSettings, MonitoringSince: docMonitoringSince}
	id := uuid.UUID{15: 9}
	other := &Run{ID: uuid.UUID{15: 1}, StartedAt: at("10:04:00")}
	failed := Run{ID: id, FinishedAt: at("10:05:00"), ExitCode: 1}
	fine := Run{ID: id, FinishedAt: at("10:05:00")}
	news := Problem{Failed, at("10:05:00")}
	overdue := Problem{FinishOverdue, at("10:02:00")}

	for _, tc := range []struct {
		name     string
		prev     Problem
		state    JobState
		finished Run
		want     Problem
		announce Status
	}{
		{"older run fails while the latest runs", Problem{}, JobState{State: Running, LastRun: other}, failed, news, Failed},
		{"older run succeeds", Problem{}, JobState{State: Running, LastRun: other}, fine, Problem{}, ""},
		{"job already has a problem", overdue, JobState{State: FinishOverdue, LastRun: other}, failed, overdue, ""},
		{"latest run fails", Problem{}, JobState{State: Failed, LastRun: &failed}, failed, news, Failed},
		{"latest run fails after the next start was due", overdue, JobState{State: StartOverdue, LastRun: &failed}, failed, news, Failed},
		{"latest run succeeds after the next start was due", overdue, JobState{State: StartOverdue, Since: at("10:04:00"), LastRun: &fine}, fine, Problem{StartOverdue, at("10:04:00")}, StartOverdue},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, announce := NextProblemOnFinish(tc.prev, job, tc.state, tc.finished)
			if got != tc.want || announce != tc.announce {
				t.Errorf("NextProblemOnFinish() = %+v, %q; want %+v, %q", got, announce, tc.want, tc.announce)
			}
		})
	}
}

// max_duration + finish_grace may exceed start_interval + start_grace.
func TestEvaluateRunLongerThanTheInterval(t *testing.T) {
	s := docSettings
	s.MaxDuration = 10 * time.Minute
	job := Job{Settings: s, MonitoringSince: docMonitoringSince}
	started := event{run: 0, kind: start, at: "10:00:00"}
	done := event{run: 0, kind: finish, at: "10:09:00"}

	for _, tc := range []struct {
		name    string
		events  []event
		now     string
		state   Status
		since   string
		nextDue string
	}{
		{"running past the next start", []event{started}, "10:06:01", Running, "10:00:00", "10:06:00"},
		{"running up to its deadline", []event{started}, "10:10:00", Running, "10:00:00", "10:06:00"},
		{"overdue after its deadline", []event{started}, "10:10:01", FinishOverdue, "10:10:00", "10:06:00"},
		{"finished in time", []event{started, done}, "10:09:00", Succeeded, "10:09:00", "10:15:00"},
		{"next start missed after it", []event{started, done}, "10:15:01", StartOverdue, "10:15:00", "10:15:00"},
		{"finished late", []event{started, {run: 0, kind: finish, at: "10:11:00"}}, "10:11:00", StartOverdue, "10:06:00", "10:06:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Evaluate(job, replay(t, s, tc.events), at(tc.now))
			if got.State != tc.state || !got.Since.Equal(at(tc.since)) || !got.NextStartDueAt.Equal(at(tc.nextDue)) {
				t.Errorf("got %s since %s, next start %s; want %s since %s, next start %s", got.State,
					got.Since.Format(time.TimeOnly), got.NextStartDueAt.Format(time.TimeOnly), tc.state, tc.since, tc.nextDue)
			}
		})
	}
}

func TestEvaluateReaddedJobIgnoresItsAbandonedRun(t *testing.T) {
	job := Job{Settings: docSettings, MonitoringSince: docMonitoringSince}
	for _, tc := range []struct {
		name, start, now string
		state            Status
		since            string
	}{
		{"deadline passed before the return", "09:00:00", "10:00:01", Pending, "10:00:00"},
		{"deadline passes after the return", "09:59:30", "10:00:20", Running, "09:59:30"},
		{"and then it is ignored", "09:59:30", "10:00:31", Pending, "10:00:30"},
		{"missed start still counts", "09:00:00", "10:06:01", StartOverdue, "10:06:00"},
		{"run seen after the return", "10:00:00", "10:01:01", FinishOverdue, "10:01:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Evaluate(job, replay(t, docSettings, []event{{run: 0, kind: start, at: tc.start}}), at(tc.now))
			if got.State != tc.state || !got.Since.Equal(at(tc.since)) {
				t.Errorf("got %s since %s, want %s since %s", got.State, got.Since.Format(time.TimeOnly), tc.state, tc.since)
			}
		})
	}
}
