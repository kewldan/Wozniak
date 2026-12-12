package monitor

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

var docSettings = Settings{
	StartInterval: 5 * time.Minute,
	MaxDuration:   time.Minute,
	StartGrace:    time.Minute,
}

var docMonitoringSince = at("10:00:00")

func at(hms string) time.Time {
	t, err := time.Parse(time.DateTime, "2026-11-20 "+hms)
	if err != nil {
		panic(err)
	}
	return t
}

type eventKind int

const (
	start eventKind = iota
	finish
)

type event struct {
	run  int
	kind eventKind
	at   string
	exit int
	dup  bool
}

func replay(t *testing.T, s Settings, events []event) []Run {
	t.Helper()
	var runs []Run
	for _, e := range events {
		for len(runs) <= e.run {
			runs = append(runs, Run{ID: uuid.UUID{15: byte(len(runs) + 1)}})
		}
		r := &runs[e.run]
		var applied bool
		if e.kind == start {
			applied = r.ApplyStart(at(e.at))
		} else {
			applied = r.ApplyFinish(s, at(e.at), e.exit)
		}
		if applied == e.dup {
			t.Fatalf("event %+v: applied = %v, want %v", e, applied, !e.dup)
		}
	}
	return runs
}

func TestEvaluateDocExamples(t *testing.T) {
	startAt3 := event{run: 0, kind: start, at: "10:03:00"}
	finishOK := event{run: 0, kind: finish, at: "10:03:40"}

	tests := []struct {
		name      string
		events    []event
		now       string
		runStatus Status
		late      bool
		state     Status
		since     string
		nextDue   string
		grace     time.Duration
	}{
		{
			name:    "1 no runs, start due exactly now",
			now:     "10:06:00",
			state:   Pending,
			since:   "10:00:00",
			nextDue: "10:06:00",
		},
		{
			name:    "2 no runs, one second after the start deadline",
			now:     "10:06:01",
			state:   StartOverdue,
			since:   "10:06:00",
			nextDue: "10:06:00",
		},
		{
			name:      "3 started",
			events:    []event{startAt3},
			now:       "10:03:30",
			runStatus: Running,
			state:     Running,
			since:     "10:03:00",
			nextDue:   "10:09:00",
		},
		{
			name:      "4 finished with exit 0",
			events:    []event{startAt3, finishOK},
			now:       "10:04:00",
			runStatus: Succeeded,
			state:     Succeeded,
			since:     "10:03:40",
			nextDue:   "10:09:00",
		},
		{
			name: "5 finished with a non-zero exit",
			events: []event{
				startAt3, {run: 0, kind: finish, at: "10:03:40", exit: 2},
			},
			now:       "10:04:00",
			runStatus: Failed,
			state:     Failed,
			since:     "10:03:40",
			nextDue:   "10:09:00",
		},
		{
			name:      "6 finish due exactly now",
			events:    []event{startAt3},
			now:       "10:04:00",
			runStatus: Running,
			state:     Running,
			since:     "10:03:00",
			nextDue:   "10:09:00",
		},
		{
			name:      "7 one second after the finish deadline",
			events:    []event{startAt3},
			now:       "10:04:01",
			runStatus: FinishOverdue,
			late:      true,
			state:     FinishOverdue,
			since:     "10:04:00",
			nextDue:   "10:09:00",
		},
		{
			name: "8 late finish keeps the result and the late mark",
			events: []event{
				startAt3, {run: 0, kind: finish, at: "10:05:00"},
			},
			now:       "10:05:00",
			runStatus: Succeeded,
			late:      true,
			state:     Succeeded,
			since:     "10:05:00",
			nextDue:   "10:09:00",
		},
		{
			name:      "9 hung run beats the missed start",
			events:    []event{startAt3},
			now:       "10:09:01",
			runStatus: FinishOverdue,
			late:      true,
			state:     FinishOverdue,
			since:     "10:04:00",
			nextDue:   "10:09:00",
		},
		{
			name:      "10 missed start after a successful run",
			events:    []event{startAt3, finishOK},
			now:       "10:09:01",
			runStatus: Succeeded,
			state:     StartOverdue,
			since:     "10:09:00",
			nextDue:   "10:09:00",
		},
		{
			name: "11 new run after a missed start",
			events: []event{
				startAt3, finishOK, {run: 1, kind: start, at: "10:10:00"},
			},
			now:       "10:10:00",
			runStatus: Running,
			state:     Running,
			since:     "10:10:00",
			nextDue:   "10:16:00",
		},
		{
			name:      "12 finish without a start counts as activity",
			events:    []event{{run: 0, kind: finish, at: "10:08:00"}},
			now:       "10:08:00",
			runStatus: Succeeded,
			state:     Succeeded,
			since:     "10:08:00",
			nextDue:   "10:14:00",
		},
		{
			name: "13 finish arrives before the start",
			events: []event{
				{run: 0, kind: finish, at: "10:03:05"},
				{run: 0, kind: start, at: "10:03:06"},
			},
			now:       "10:04:00",
			runStatus: Succeeded,
			state:     Succeeded,
			since:     "10:03:05",
			nextDue:   "10:09:06",
		},
		{
			name: "14 repeated finish changes nothing",
			events: []event{
				startAt3, finishOK,
				{run: 0, kind: finish, at: "10:03:45", exit: 1, dup: true},
			},
			now:       "10:04:00",
			runStatus: Succeeded,
			state:     Succeeded,
			since:     "10:03:40",
			nextDue:   "10:09:00",
		},
		{
			name:      "15 state_since survives a server outage",
			events:    []event{startAt3},
			now:       "10:05:00",
			runStatus: FinishOverdue,
			late:      true,
			state:     FinishOverdue,
			since:     "10:04:00",
			nextDue:   "10:09:00",
		},
		{
			name:      "16 finish grace extends the finish deadline",
			events:    []event{startAt3},
			now:       "10:04:30",
			runStatus: Running,
			state:     Running,
			since:     "10:03:00",
			nextDue:   "10:09:00",
			grace:     30 * time.Second,
		},
		{
			name:      "17 one second after the extended finish deadline",
			events:    []event{startAt3},
			now:       "10:04:31",
			runStatus: FinishOverdue,
			late:      true,
			state:     FinishOverdue,
			since:     "10:04:30",
			nextDue:   "10:09:00",
			grace:     30 * time.Second,
		},
		{
			name: "18 finish within the grace is not late",
			events: []event{
				startAt3,
				{run: 0, kind: finish, at: "10:04:20"},
			},
			now:       "10:05:00",
			runStatus: Succeeded,
			state:     Succeeded,
			since:     "10:04:20",
			nextDue:   "10:09:00",
			grace:     30 * time.Second,
		},
		{
			name: "19 finish after the grace is late",
			events: []event{
				startAt3,
				{run: 0, kind: finish, at: "10:04:40"},
			},
			now:       "10:05:00",
			runStatus: Succeeded,
			late:      true,
			state:     Succeeded,
			since:     "10:04:40",
			nextDue:   "10:09:00",
			grace:     30 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := docSettings
			settings.FinishGrace = tt.grace
			runs := replay(t, settings, tt.events)
			job := Job{Settings: settings, MonitoringSince: docMonitoringSince}
			got := Evaluate(job, runs, at(tt.now))

			if got.State != tt.state {
				t.Errorf("State = %q, want %q", got.State, tt.state)
			}
			if want := at(tt.since); !got.Since.Equal(want) {
				t.Errorf("Since = %v, want %v", got.Since, want)
			}
			if want := at(tt.nextDue); !got.NextStartDueAt.Equal(want) {
				t.Errorf("NextStartDueAt = %v, want %v", got.NextStartDueAt, want)
			}
			if tt.runStatus == "" {
				if got.LastRun != nil {
					t.Errorf("LastRun = %+v, want nil", got.LastRun)
				}
				return
			}
			if got.LastRun == nil {
				t.Fatalf("LastRun = nil, want a run")
			}
			if got.LastRunState.Status != tt.runStatus {
				t.Errorf("LastRunState.Status = %q, want %q",
					got.LastRunState.Status, tt.runStatus)
			}
			if got.LastRunState.Late != tt.late {
				t.Errorf("LastRunState.Late = %v, want %v",
					got.LastRunState.Late, tt.late)
			}
		})
	}
}

func TestEvaluateRunLateBoundary(t *testing.T) {
	tests := []struct {
		name     string
		finish   string
		exit     int
		wantStat Status
		wantLate bool
	}{
		{"finish exactly at the deadline", "10:04:00", 0, Succeeded, false},
		{"finish one second late", "10:04:01", 0, Succeeded, true},
		{"failed exactly at the deadline", "10:04:00", 3, Failed, false},
		{"failed one second late", "10:04:01", 3, Failed, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r Run
			r.ApplyStart(at("10:03:00"))
			r.ApplyFinish(docSettings, at(tt.finish), tt.exit)

			got := EvaluateRun(r, docSettings, at("10:30:00"))
			if got.Status != tt.wantStat || got.Late != tt.wantLate {
				t.Errorf("got %q late=%v, want %q late=%v",
					got.Status, got.Late, tt.wantStat, tt.wantLate)
			}
			if want := at("10:04:00"); !got.FinishDueAt.Equal(want) {
				t.Errorf("FinishDueAt = %v, want %v", got.FinishDueAt, want)
			}
		})
	}
}

func TestEvaluateRunWithoutStartHasNoDeadline(t *testing.T) {
	var r Run
	r.ApplyFinish(docSettings, at("10:08:00"), 0)

	got := EvaluateRun(r, docSettings, at("23:00:00"))
	if got.Status != Succeeded || got.Late {
		t.Errorf("got %q late=%v, want succeeded on time", got.Status, got.Late)
	}
	if !got.FinishDueAt.IsZero() {
		t.Errorf("FinishDueAt = %v, want zero", got.FinishDueAt)
	}
}

func TestApplyStartIgnoresRepeat(t *testing.T) {
	var r Run
	if !r.ApplyStart(at("10:03:00")) {
		t.Fatal("first start not applied")
	}
	if r.ApplyStart(at("10:03:05")) {
		t.Error("repeated start applied")
	}
	if want := at("10:03:00"); !r.StartedAt.Equal(want) ||
		!r.FirstSeenAt.Equal(want) {
		t.Errorf("StartedAt = %v, FirstSeenAt = %v, want both %v",
			r.StartedAt, r.FirstSeenAt, want)
	}
}

func TestSettingsChange(t *testing.T) {
	var done, open Run
	done.ApplyStart(at("10:00:00"))
	done.ApplyFinish(docSettings, at("10:00:50"), 0)
	open.ApplyStart(at("10:03:00"))

	shorter := docSettings
	shorter.MaxDuration = 30 * time.Second

	if got := EvaluateRun(done, shorter, at("10:04:00")); got.Late {
		t.Error("finished run became late after the settings change")
	}
	got := EvaluateRun(open, shorter, at("10:03:31"))
	if got.Status != FinishOverdue {
		t.Errorf("open run: Status = %q, want %q", got.Status, FinishOverdue)
	}
}

func TestEvaluateLatestRunIsFirstSeenLast(t *testing.T) {
	runs := replay(t, docSettings, []event{
		{run: 0, kind: finish, at: "10:02:00"},
		{run: 1, kind: start, at: "10:05:00"},
		{run: 0, kind: start, at: "10:07:00"},
	})
	job := Job{Settings: docSettings, MonitoringSince: docMonitoringSince}

	got := Evaluate(job, runs, at("10:05:30"))
	if got.LastRun == nil || got.LastRun.ID != runs[1].ID {
		t.Fatalf("LastRun = %+v, want run 1", got.LastRun)
	}
	if got.State != Running {
		t.Errorf("State = %q, want %q", got.State, Running)
	}
	if want := at("10:13:00"); !got.NextStartDueAt.Equal(want) {
		t.Errorf("NextStartDueAt = %v, want %v", got.NextStartDueAt, want)
	}
}

func TestEvaluateTieBreaksByRunID(t *testing.T) {
	low := Run{ID: uuid.UUID{15: 1}}
	high := Run{ID: uuid.UUID{15: 2}}
	low.ApplyFinish(docSettings, at("10:03:00"), 1)
	high.ApplyFinish(docSettings, at("10:03:00"), 0)
	job := Job{Settings: docSettings, MonitoringSince: docMonitoringSince}

	for _, runs := range [][]Run{{low, high}, {high, low}} {
		got := Evaluate(job, runs, at("10:04:00"))
		if got.LastRun.ID != high.ID || got.State != Succeeded {
			t.Errorf("order %v: LastRun = %v, State = %q, want run %v succeeded",
				runs, got.LastRun.ID, got.State, high.ID)
		}
	}
}

func TestEvaluateReaddedJobCountsFromMonitoringSince(t *testing.T) {
	runs := replay(t, docSettings, []event{
		{run: 0, kind: start, at: "09:00:00"},
		{run: 0, kind: finish, at: "09:00:30"},
	})
	job := Job{Settings: docSettings, MonitoringSince: docMonitoringSince}

	got := Evaluate(job, runs, at("10:05:00"))
	if want := at("10:06:00"); !got.NextStartDueAt.Equal(want) {
		t.Errorf("NextStartDueAt = %v, want %v", got.NextStartDueAt, want)
	}
	if got.State != Succeeded {
		t.Errorf("State = %q, want %q", got.State, Succeeded)
	}
}

func TestEvaluateDoesNotModifyRuns(t *testing.T) {
	runs := replay(t, docSettings, []event{{run: 0, kind: start, at: "10:03:00"}})
	job := Job{Settings: docSettings, MonitoringSince: docMonitoringSince}

	got := Evaluate(job, runs, at("10:03:30"))
	got.LastRun.ExitCode = 9
	if runs[0].ExitCode != 0 {
		t.Error("Evaluate returned a pointer into the caller's slice")
	}
}
