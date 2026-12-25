package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/monitor"
	"github.com/kewldan/Wozniak/internal/store"
)

const (
	defaultRunPageSize = 20
	maxRunPageSize     = 100
	maxCursorLength    = 256
)

type PanelReader interface {
	JobViews(ctx context.Context, now time.Time) ([]store.JobView, error)
	JobView(ctx context.Context, id string, now time.Time) (store.JobView, error)
	PanelJob(ctx context.Context, id string) (store.Job, error)
	PanelRun(ctx context.Context, id uuid.UUID) (store.Run, error)
	MedianDuration(ctx context.Context, jobID string) (*float64, error)
	ListRunsByJob(ctx context.Context, arg store.ListRunsByJobParams) ([]store.Run, error)
}

// runCursor is the last run of a page. Order is empty for newest first, as in
// cursors issued before the order parameter existed.
type runCursor struct {
	FirstSeenAt time.Time `json:"t"`
	RunID       uuid.UUID `json:"id"`
	Order       string    `json:"o,omitempty"`
}

func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()

	views, err := s.panel.JobViews(r.Context(), now)
	if err != nil {
		storeError(w, r, "list jobs", err)
		return
	}

	items := make([]apigen.Job, 0, len(views))
	for _, view := range views {
		items = append(items, jobToAPI(view, now))
	}

	writeJSON(w, http.StatusOK, apigen.JobList{Items: items, ServerTime: now})
}

func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	id, ok := jobIDParam(w, r)
	if !ok {
		return
	}
	now := time.Now().UTC()

	view, err := s.panel.JobView(r.Context(), id, now)
	if errors.Is(err, store.ErrJobNotFound) {
		notFound(w, "job "+id+" not found")
		return
	}
	if err != nil {
		storeError(w, r, "get job", err)
		return
	}

	writeJSON(w, http.StatusOK, jobToAPI(view, now))
}

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	query, err := parseRunsQuery(r)
	if err != nil {
		badQuery(w, err)
		return
	}

	params := store.ListRunsByJobParams{
		RowLimit:    int32(query.limit + 1),
		Status:      query.status,
		Late:        query.late,
		OldestFirst: query.oldestFirst,
	}
	order := ""
	if query.oldestFirst {
		order = string(apigen.Oldest)
	}
	if raw := query.cursor; raw != "" {
		if len(raw) > maxCursorLength {
			invalidCursor(w, "cursor is too long")
			return
		}
		cursor, err := decodeRunCursor(raw)
		if err != nil {
			invalidCursor(w, "cursor is not valid")
			return
		}
		if cursor.Order != order {
			invalidCursor(w, "cursor belongs to a request with another order")
			return
		}
		params.BeforeSeenAt = &cursor.FirstSeenAt
		params.BeforeRunID = &cursor.RunID
	}

	job, ok := s.findJob(w, r)
	if !ok {
		return
	}
	params.JobID = job.ID

	now := time.Now().UTC()
	params.Now = now
	runs, err := s.panel.ListRunsByJob(r.Context(), params)
	if err != nil {
		storeError(w, r, "list runs", err)
		return
	}

	page := apigen.RunPage{Items: make([]apigen.Run, 0, len(runs))}
	if len(runs) > query.limit {
		runs = runs[:query.limit]
		last := runs[len(runs)-1]
		cursor := encodeRunCursor(runCursor{FirstSeenAt: last.FirstSeenAt, RunID: last.RunID, Order: order})
		page.NextCursor = &cursor
	}
	settings := job.Settings()
	for _, run := range runs {
		page.Items = append(page.Items, runToAPI(run, settings, now))
	}

	if query.includeMedian {
		page.MedianDurationMs, err = s.panel.MedianDuration(r.Context(), job.ID)
		if err != nil {
			storeError(w, r, "get median duration", err)
			return
		}
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	runID, ok := runIDParam(w, r)
	if !ok {
		return
	}

	run, err := s.panel.PanelRun(r.Context(), runID)
	if errors.Is(err, store.ErrRunNotFound) {
		notFound(w, "run "+runID.String()+" not found")
		return
	}
	if err != nil {
		storeError(w, r, "get run", err)
		return
	}

	job, ok := s.loadJob(w, r, run.JobID)
	if !ok {
		return
	}

	writeJSON(w, http.StatusOK, runDetailToAPI(run, job.Settings(), time.Now().UTC()))
}

func jobToAPI(view store.JobView, now time.Time) apigen.Job {
	job := view.Status.Job
	state := view.Status.State

	out := apigen.Job{
		WeeklySuccessPercent: view.WeeklySuccessPercent,
		Id:                   job.ID,
		Name:                 job.Name,
		State:                apigen.JobState(state.State),
		StateSince:           state.Since.UTC(),
		MonitoringSince:      job.MonitoringSince.UTC(),
		NextStartDueAt:       state.NextStartDueAt.UTC(),
		Settings: apigen.JobSettings{
			StartIntervalSeconds: int(job.StartIntervalSeconds),
			MaxDurationSeconds:   int(job.MaxDurationSeconds),
			StartGraceSeconds:    int(job.StartGraceSeconds),
			FinishGraceSeconds:   int(job.FinishGraceSeconds),
		},
	}

	if view.LastRun != nil {
		last := runToAPI(*view.LastRun, job.Settings(), now)
		out.LastRun = &last
	}

	return out
}

func runToAPI(run store.Run, settings monitor.Settings, now time.Time) apigen.Run {
	run.StartHost, run.FinishHost = nonBlankHost(run.StartHost), nonBlankHost(run.FinishHost)
	state := monitor.EvaluateRun(run.Monitor(), settings, now)

	out := apigen.Run{
		RunId:      apigen.RunId(run.RunID),
		JobId:      run.JobID,
		Status:     apigen.RunStatus(state.Status),
		Late:       state.Late,
		StartedAt:  utcPtr(run.StartReceivedAt),
		FinishedAt: utcPtr(run.FinishReceivedAt),
		ExitCode:   exitCodePtr(run.ExitCode),
		Message:    runMessage(run),
		Host:       runHost(run),
		StartHost:  run.StartHost,
		FinishHost: run.FinishHost,
	}

	if state.FinishDueAt != (time.Time{}) {
		due := state.FinishDueAt.UTC()
		out.FinishDueAt = &due
	}

	if run.StartReceivedAt != nil && run.FinishReceivedAt != nil {
		out.DurationMs = run.ReportedDurationMs
	}

	return out
}

func runDetailToAPI(run store.Run, settings monitor.Settings, now time.Time) apigen.RunDetail {
	base := runToAPI(run, settings, now)

	out := apigen.RunDetail{
		RunId:       base.RunId,
		JobId:       base.JobId,
		Status:      base.Status,
		Late:        base.Late,
		StartedAt:   base.StartedAt,
		FinishedAt:  base.FinishedAt,
		FinishDueAt: base.FinishDueAt,
		DurationMs:  base.DurationMs,
		ExitCode:    base.ExitCode,
		Message:     base.Message,
		Host:        base.Host,
		StartHost:   base.StartHost,
		FinishHost:  base.FinishHost,
	}

	if run.StartReceivedAt != nil && run.StartOccurredAt != nil {
		out.Start = &apigen.EventInfo{
			OccurredAt: run.StartOccurredAt.UTC(),
			ReceivedAt: run.StartReceivedAt.UTC(),
			Host:       base.StartHost,
			Message:    run.StartMessage,
		}
	}

	if run.FinishReceivedAt != nil && run.FinishOccurredAt != nil {
		finish := &apigen.FinishEventInfo{
			OccurredAt: run.FinishOccurredAt.UTC(),
			ReceivedAt: run.FinishReceivedAt.UTC(),
			Host:       base.FinishHost,
			Message:    run.FinishMessage,
		}
		if run.ReportedDurationMs != nil {
			finish.ReportedDurationMs = *run.ReportedDurationMs
		}
		out.Finish = finish
	}

	return out
}

func encodeRunCursor(cursor runCursor) string {
	payload, _ := json.Marshal(cursor)
	return base64.RawURLEncoding.EncodeToString(payload)
}

func decodeRunCursor(raw string) (runCursor, error) {
	payload, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return runCursor{}, err
	}

	var cursor runCursor
	if err := json.Unmarshal(payload, &cursor); err != nil {
		return runCursor{}, err
	}
	if cursor.FirstSeenAt.IsZero() || cursor.RunID == uuid.Nil {
		return runCursor{}, errors.New("cursor is empty")
	}

	return cursor, nil
}

func utcPtr(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	utc := value.UTC()
	return &utc
}

func exitCodePtr(code *int16) *int {
	if code == nil {
		return nil
	}
	value := int(*code)
	return &value
}

func runMessage(run store.Run) *string {
	if run.FinishMessage != nil {
		return run.FinishMessage
	}
	return run.StartMessage
}

func runHost(run store.Run) *string {
	if run.StartHost != nil {
		return run.StartHost
	}
	return run.FinishHost
}
