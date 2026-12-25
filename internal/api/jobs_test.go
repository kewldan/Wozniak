package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/monitor"
	"github.com/kewldan/Wozniak/internal/store"
)

type fakePanel struct {
	views       []store.JobView
	viewsErr    error
	job         store.Job
	jobErr      error
	run         store.Run
	runErr      error
	runs        []store.Run
	runsErr     error
	runsArg     store.ListRunsByJobParams
	medianCalls int
}

func (f *fakePanel) JobViews(ctx context.Context, now time.Time) ([]store.JobView, error) {
	return f.views, f.viewsErr
}

func (f *fakePanel) JobView(_ context.Context, id string, _ time.Time) (store.JobView, error) {
	if f.viewsErr != nil {
		return store.JobView{}, f.viewsErr
	}
	for _, view := range f.views {
		if view.Status.Job.ID == id {
			return view, nil
		}
	}
	return store.JobView{}, store.ErrJobNotFound
}

func (f *fakePanel) PanelJob(ctx context.Context, id string) (store.Job, error) {
	if f.jobErr != nil {
		return store.Job{}, f.jobErr
	}
	return f.job, nil
}

func (f *fakePanel) PanelRun(ctx context.Context, id uuid.UUID) (store.Run, error) {
	if f.runErr != nil {
		return store.Run{}, f.runErr
	}
	return f.run, nil
}

func (f *fakePanel) ListRunsByJob(ctx context.Context, arg store.ListRunsByJobParams) ([]store.Run, error) {
	f.runsArg = arg
	return f.runs, f.runsErr
}

func (f *fakePanel) MedianDuration(context.Context, string) (*float64, error) {
	f.medianCalls++
	return nil, nil
}

func servePanel(t *testing.T, panel PanelReader, target string) *httptest.ResponseRecorder {
	t.Helper()

	server := &Server{panel: panel}
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))

	return rec
}

func testJob() store.Job {
	return store.Job{
		ID:                   "nightly-backup",
		Name:                 "Nightly database backup",
		StartIntervalSeconds: 300,
		MaxDurationSeconds:   60,
		StartGraceSeconds:    60,
		FinishGraceSeconds:   30,
		MonitoringSince:      time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC),
	}
}

func ptr[T any](value T) *T {
	return &value
}

func TestListJobs(t *testing.T) {
	startedAt := time.Date(2026, 11, 20, 10, 3, 0, 0, time.UTC)
	job := testJob()

	panel := &fakePanel{views: []store.JobView{
		{
			Status: store.JobStatus{
				Job: job,
				State: monitor.JobState{
					State:          monitor.Running,
					Since:          startedAt,
					NextStartDueAt: startedAt.Add(360 * time.Second),
				},
			},
			LastRun: &store.Run{
				RunID:           uuid.MustParse("019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61"),
				JobID:           job.ID,
				FirstSeenAt:     startedAt,
				StartReceivedAt: &startedAt,
				StartOccurredAt: &startedAt,
				ExitCode:        nil,
			},
		},
		{
			Status: store.JobStatus{
				Job:   store.Job{ID: "idle", Name: "Idle", StartIntervalSeconds: 60, MaxDurationSeconds: 30, StartGraceSeconds: 10},
				State: monitor.JobState{State: monitor.Pending, Since: startedAt, NextStartDueAt: startedAt.Add(70 * time.Second)},
			},
		},
	}}

	rec := servePanel(t, panel, "/api/v1/jobs")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	var list apigen.JobList
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(list.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(list.Items))
	}
	if list.Items[0].State != apigen.JobStateRunning {
		t.Errorf("state = %q, want running", list.Items[0].State)
	}
	if list.Items[0].LastRun == nil {
		t.Fatal("last_run = nil, want the running run")
	}
	if list.Items[0].LastRun.DurationMs != nil {
		t.Error("duration_ms is set for a run without a finish")
	}
	if list.Items[0].LastRun.FinishDueAt == nil || !list.Items[0].LastRun.FinishDueAt.Equal(startedAt.Add(90*time.Second)) {
		t.Errorf("finish_due_at = %v, want start + max_duration + finish_grace", list.Items[0].LastRun.FinishDueAt)
	}
	if got := list.Items[0].Settings.FinishGraceSeconds; got != 30 {
		t.Errorf("finish_grace_seconds = %d, want 30", got)
	}
	if list.Items[1].LastRun != nil {
		t.Error("last_run of a job without runs must be null")
	}
}

func TestGetJobNotFound(t *testing.T) {
	rec := servePanel(t, &fakePanel{}, "/api/v1/jobs/missing")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}

	var problem apigen.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if problem.Code != apigen.ErrorCodeNotFound {
		t.Errorf("code = %q, want not_found", problem.Code)
	}
}

func TestListRunsPagination(t *testing.T) {
	job := testJob()
	base := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)

	runs := make([]store.Run, 0, 3)
	for i := 0; i < 3; i++ {
		seen := base.Add(-time.Duration(i) * time.Minute)
		finished := seen.Add(30 * time.Second)
		runs = append(runs, store.Run{
			RunID:              uuid.MustParse("019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e6" + string(rune('1'+i))),
			JobID:              job.ID,
			FirstSeenAt:        seen,
			StartReceivedAt:    &seen,
			StartOccurredAt:    &seen,
			FinishReceivedAt:   &finished,
			FinishOccurredAt:   &finished,
			ExitCode:           ptr(int16(0)),
			ReportedDurationMs: ptr(int64(30000)),
		})
	}

	panel := &fakePanel{job: job, runs: runs}
	rec := servePanel(t, panel, "/api/v1/jobs/nightly-backup/runs?limit=2")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	var page apigen.RunPage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(page.Items))
	}
	if page.NextCursor == nil {
		t.Fatal("next_cursor = nil, want a cursor for the second page")
	}
	if page.Items[0].DurationMs == nil || *page.Items[0].DurationMs != 30000 {
		t.Errorf("duration_ms = %v, want 30000", page.Items[0].DurationMs)
	}
	if panel.runsArg.RowLimit != 3 {
		t.Errorf("row limit = %d, want limit+1", panel.runsArg.RowLimit)
	}

	rec = servePanel(t, panel, "/api/v1/jobs/nightly-backup/runs?limit=2&cursor="+*page.NextCursor)
	if rec.Code != http.StatusOK {
		t.Fatalf("second page status = %d, body = %s", rec.Code, rec.Body)
	}
	if panel.runsArg.BeforeSeenAt == nil || !panel.runsArg.BeforeSeenAt.Equal(runs[1].FirstSeenAt) {
		t.Errorf("before_seen_at = %v, want %v", panel.runsArg.BeforeSeenAt, runs[1].FirstSeenAt)
	}
	if panel.runsArg.BeforeRunID == nil || *panel.runsArg.BeforeRunID != runs[1].RunID {
		t.Errorf("before_run_id = %v, want %v", panel.runsArg.BeforeRunID, runs[1].RunID)
	}

	panel.runs = runs[:2]
	rec = servePanel(t, panel, "/api/v1/jobs/nightly-backup/runs?limit=2")
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode last page: %v", err)
	}
	if page.NextCursor != nil {
		t.Errorf("next_cursor = %v on the last page, want null", page.NextCursor)
	}
}

func TestListRunsCanSkipMedian(t *testing.T) {
	panel := &fakePanel{job: testJob()}
	if rec := servePanel(t, panel, "/api/v1/jobs/nightly-backup/runs?include_median=false"); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if panel.medianCalls != 0 {
		t.Fatal("export calculated the median")
	}
	if rec := servePanel(t, panel, "/api/v1/jobs/nightly-backup/runs"); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if panel.medianCalls != 1 {
		t.Fatalf("median calls = %d, want 1", panel.medianCalls)
	}
}

func TestListRunsValidation(t *testing.T) {
	panel := &fakePanel{job: testJob()}

	if rec := servePanel(t, panel, "/api/v1/jobs/nightly-backup/runs?limit=0"); rec.Code != http.StatusBadRequest {
		t.Errorf("limit=0 status = %d, want 400", rec.Code)
	}
	if rec := servePanel(t, panel, "/api/v1/jobs/nightly-backup/runs?cursor=!!!"); rec.Code != http.StatusBadRequest {
		t.Errorf("bad cursor status = %d, want 400", rec.Code)
	}

	unknown := &fakePanel{jobErr: store.ErrJobNotFound}
	if rec := servePanel(t, unknown, "/api/v1/jobs/missing/runs"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown job status = %d, want 404", rec.Code)
	}
}

func TestGetRunDetails(t *testing.T) {
	startedAt := time.Date(2026, 11, 20, 10, 3, 0, 0, time.UTC)
	finishedAt := startedAt.Add(41 * time.Second)
	message := "pg_dump: done"

	run := store.Run{
		RunID:              uuid.MustParse("019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61"),
		JobID:              "nightly-backup",
		FirstSeenAt:        startedAt,
		StartReceivedAt:    &startedAt,
		StartOccurredAt:    &startedAt,
		FinishReceivedAt:   &finishedAt,
		FinishOccurredAt:   &finishedAt,
		FinishMessage:      &message,
		ExitCode:           ptr(int16(0)),
		ReportedDurationMs: ptr(int64(41000)),
	}

	rec := servePanel(t, &fakePanel{run: run, job: testJob()}, "/api/v1/runs/019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	var detail apigen.RunDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if detail.DurationMs == nil || *detail.DurationMs != 41000 {
		t.Errorf("duration_ms = %v, want 41000", detail.DurationMs)
	}
	if detail.Start == nil || detail.Finish == nil {
		t.Fatal("start and finish must be present")
	}
	if detail.Finish.ReportedDurationMs != 41000 {
		t.Errorf("reported_duration_ms = %d", detail.Finish.ReportedDurationMs)
	}
	if detail.Message == nil || *detail.Message != message {
		t.Errorf("message = %v, want the finish message", detail.Message)
	}
	if detail.Status != apigen.RunStatusSucceeded {
		t.Errorf("status = %q, want succeeded", detail.Status)
	}

	missing := &fakePanel{runErr: store.ErrRunNotFound}
	if rec := servePanel(t, missing, "/api/v1/runs/019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown run status = %d, want 404", rec.Code)
	}
	if rec := servePanel(t, missing, "/api/v1/runs/not-a-uuid"); rec.Code != http.StatusNotFound {
		t.Errorf("bad uuid status = %d, want 404", rec.Code)
	}
}

func TestListJobsLastRunHost(t *testing.T) {
	startedAt := time.Date(2026, 11, 20, 10, 3, 0, 0, time.UTC)
	finishedAt := startedAt.Add(41 * time.Second)
	startHost := "vm-01"
	finishHost := "vm-02"
	job := testJob()

	panel := &fakePanel{views: []store.JobView{{
		Status: store.JobStatus{
			Job:   job,
			State: monitor.JobState{State: monitor.Succeeded, Since: finishedAt, NextStartDueAt: finishedAt.Add(time.Minute)},
		},
		LastRun: &store.Run{
			RunID:              uuid.MustParse("019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61"),
			JobID:              job.ID,
			FirstSeenAt:        startedAt,
			StartReceivedAt:    &startedAt,
			StartOccurredAt:    &startedAt,
			StartHost:          &startHost,
			FinishReceivedAt:   &finishedAt,
			FinishOccurredAt:   &finishedAt,
			FinishHost:         &finishHost,
			ExitCode:           ptr(int16(0)),
			ReportedDurationMs: ptr(int64(41000)),
		},
	}}}

	rec := servePanel(t, panel, "/api/v1/jobs")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	var list apigen.JobList
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	run := list.Items[0].LastRun
	if run == nil {
		t.Fatal("last_run = nil")
	}
	if run.Host == nil || *run.Host != startHost {
		t.Errorf("host = %v, want %q", run.Host, startHost)
	}
	if run.StartHost == nil || *run.StartHost != startHost {
		t.Errorf("start_host = %v, want %q", run.StartHost, startHost)
	}
	if run.FinishHost == nil || *run.FinishHost != finishHost {
		t.Errorf("finish_host = %v, want %q", run.FinishHost, finishHost)
	}
}

func TestRunHostWithoutStart(t *testing.T) {
	finishedAt := time.Date(2026, 11, 20, 10, 8, 0, 0, time.UTC)
	finishHost := "vm-02"
	job := testJob()

	run := store.Run{
		RunID:              uuid.MustParse("019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61"),
		JobID:              job.ID,
		FirstSeenAt:        finishedAt,
		FinishReceivedAt:   &finishedAt,
		FinishOccurredAt:   &finishedAt,
		FinishHost:         &finishHost,
		ExitCode:           ptr(int16(0)),
		ReportedDurationMs: ptr(int64(1000)),
	}

	rec := servePanel(t, &fakePanel{run: run, job: job}, "/api/v1/runs/019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	var detail apigen.RunDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if detail.Host == nil || *detail.Host != finishHost {
		t.Errorf("host = %v, want the finish host %q", detail.Host, finishHost)
	}
	if detail.StartHost != nil {
		t.Errorf("start_host = %v, want null", detail.StartHost)
	}
	if detail.FinishHost == nil || *detail.FinishHost != finishHost {
		t.Errorf("finish_host = %v, want %q", detail.FinishHost, finishHost)
	}
	if detail.Start != nil {
		t.Error("start must be null without a start event")
	}
}

func TestListRunsHost(t *testing.T) {
	startedAt := time.Date(2026, 11, 20, 10, 3, 0, 0, time.UTC)
	startHost := "vm-01"

	panel := &fakePanel{job: testJob(), runs: []store.Run{
		{
			RunID:           uuid.MustParse("019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61"),
			JobID:           "nightly-backup",
			FirstSeenAt:     startedAt,
			StartReceivedAt: &startedAt,
			StartOccurredAt: &startedAt,
			StartHost:       &startHost,
		},
		{
			RunID:       uuid.MustParse("019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e62"),
			JobID:       "nightly-backup",
			FirstSeenAt: startedAt.Add(-time.Minute),
		},
	}}

	rec := servePanel(t, panel, "/api/v1/jobs/nightly-backup/runs?limit=10")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	var page apigen.RunPage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("items = %d, want 2", len(page.Items))
	}
	if page.Items[0].Host == nil || *page.Items[0].Host != startHost {
		t.Errorf("items[0].host = %v, want %q", page.Items[0].Host, startHost)
	}
	if page.Items[1].Host != nil {
		t.Errorf("items[1].host = %v, want null", page.Items[1].Host)
	}
}

func TestRunHostFallbackWithoutStartHost(t *testing.T) {
	startedAt := time.Date(2026, 11, 20, 10, 3, 0, 0, time.UTC)
	finishedAt := startedAt.Add(time.Minute)
	finishHost := "vm-02"
	job := testJob()

	run := store.Run{
		RunID:              uuid.MustParse("019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61"),
		JobID:              job.ID,
		FirstSeenAt:        startedAt,
		StartReceivedAt:    &startedAt,
		StartOccurredAt:    &startedAt,
		FinishReceivedAt:   &finishedAt,
		FinishOccurredAt:   &finishedAt,
		FinishHost:         &finishHost,
		ExitCode:           ptr(int16(0)),
		ReportedDurationMs: ptr(int64(60000)),
	}

	rec := servePanel(t, &fakePanel{run: run, job: job}, "/api/v1/runs/019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}

	var detail apigen.RunDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if detail.Host == nil || *detail.Host != finishHost {
		t.Errorf("host = %v, want %q", detail.Host, finishHost)
	}
	if detail.StartHost != nil {
		t.Errorf("start_host = %v, want null", detail.StartHost)
	}
	if detail.FinishHost == nil || *detail.FinishHost != finishHost {
		t.Errorf("finish_host = %v, want %q", detail.FinishHost, finishHost)
	}
	if detail.Start == nil {
		t.Error("start = nil, want the start event without a host")
	} else if detail.Start.Host != nil {
		t.Errorf("start.host = %v, want null", detail.Start.Host)
	}
}

// Rows written before normalization may still contain blank host names.
func TestEmptyRunHosts(t *testing.T) {
	now := time.Now().UTC()
	for _, tc := range []struct {
		name                            string
		start, finish                   *string
		wantStart, wantFinish, wantHost string
	}{
		{"empty start", ptr(""), ptr("m3105"), "", "m3105", "m3105"},
		{"blank start", ptr("  "), ptr("m3105"), "", "m3105", "m3105"},
		{"empty finish", ptr("vm-01"), ptr(""), "vm-01", "", "vm-01"},
		{"no finish host", ptr(""), nil, "", "", ""},
		{"both empty", ptr(""), ptr(""), "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := store.Run{
				StartHost: tc.start, FinishHost: tc.finish,
				StartOccurredAt: &now, StartReceivedAt: &now,
				FinishOccurredAt: &now, FinishReceivedAt: &now,
				ExitCode: ptr(int16(0)),
			}
			settings := testJob().Settings()
			item := runToAPI(run, settings, now)
			detail := runDetailToAPI(run, settings, now)
			check := func(field string, got *string, want string) {
				t.Helper()
				if got == nil {
					if want != "" {
						t.Errorf("%s = null, want %q", field, want)
					}
				} else if want == "" {
					t.Errorf("%s = %q, want null", field, *got)
				} else if *got != want {
					t.Errorf("%s = %q, want %q", field, *got, want)
				}
			}
			check("run.host", item.Host, tc.wantHost)
			check("run.start_host", item.StartHost, tc.wantStart)
			check("run.finish_host", item.FinishHost, tc.wantFinish)
			check("detail.host", detail.Host, tc.wantHost)
			check("detail.start_host", detail.StartHost, tc.wantStart)
			check("detail.finish_host", detail.FinishHost, tc.wantFinish)
			check("start.host", detail.Start.Host, tc.wantStart)
			check("finish.host", detail.Finish.Host, tc.wantFinish)
		})
	}
}
