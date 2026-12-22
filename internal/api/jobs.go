package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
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
	PanelJob(ctx context.Context, id string) (store.Job, error)
	PanelRun(ctx context.Context, id uuid.UUID) (store.Run, error)
	MedianDuration(ctx context.Context, jobID string) (*float64, error)
	ListRunsByJob(ctx context.Context, arg store.ListRunsByJobParams) ([]store.Run, error)
}

type runCursor struct {
	FirstSeenAt time.Time `json:"t"`
	RunID       uuid.UUID `json:"id"`
}

func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()

	views, err := s.panel.JobViews(r.Context(), now)
	if err != nil {
		internalError(w, "list jobs", err)
		return
	}

	items := make([]apigen.Job, 0, len(views))
	for _, view := range views {
		items = append(items, jobToAPI(view, now))
	}

	writeJSON(w, http.StatusOK, apigen.JobList{Items: items, ServerTime: now})
}

func (s *Server) handleGetJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("job_id")
	now := time.Now().UTC()

	views, err := s.panel.JobViews(r.Context(), now)
	if err != nil {
		internalError(w, "get job", err)
		return
	}

	for _, view := range views {
		if view.Status.Job.ID == id {
			writeJSON(w, http.StatusOK, jobToAPI(view, now))
			return
		}
	}

	writeProblem(w, http.StatusNotFound, newProblem("Not found", http.StatusNotFound, apigen.ErrorCodeNotFound, "job "+id+" not found"))
}

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("job_id")

	job, err := s.panel.PanelJob(r.Context(), id)
	if errors.Is(err, store.ErrJobNotFound) {
		writeProblem(w, http.StatusNotFound, newProblem("Not found", http.StatusNotFound, apigen.ErrorCodeNotFound, "job "+id+" not found"))
		return
	}
	if err != nil {
		internalError(w, "list runs", err)
		return
	}

	limit, err := runPageSize(r)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, newProblem("Validation failed", http.StatusBadRequest, apigen.ErrorCodeValidationFailed, err.Error()))
		return
	}

	params := store.ListRunsByJobParams{JobID: id, RowLimit: int32(limit + 1)}

	if raw := r.URL.Query().Get("cursor"); raw != "" {
		if len(raw) > maxCursorLength {
			writeProblem(w, http.StatusBadRequest, newProblem("Invalid cursor", http.StatusBadRequest, apigen.ErrorCodeInvalidCursor, "cursor is too long"))
			return
		}

		cursor, err := decodeRunCursor(raw)
		if err != nil {
			writeProblem(w, http.StatusBadRequest, newProblem("Invalid cursor", http.StatusBadRequest, apigen.ErrorCodeInvalidCursor, "cursor is not valid"))
			return
		}

		params.BeforeSeenAt = &cursor.FirstSeenAt
		params.BeforeRunID = &cursor.RunID
	}

	runs, err := s.panel.ListRunsByJob(r.Context(), params)
	if err != nil {
		internalError(w, "list runs", err)
		return
	}

	now := time.Now().UTC()
	settings := job.Settings()

	var next *string
	if len(runs) > limit {
		runs = runs[:limit]
		cursor := encodeRunCursor(runCursor{FirstSeenAt: runs[len(runs)-1].FirstSeenAt, RunID: runs[len(runs)-1].RunID})
		next = &cursor
	}

	items := make([]apigen.Run, 0, len(runs))
	for _, run := range runs {
		items = append(items, runToAPI(run, settings, now))
	}

	page := apigen.RunPage{Items: items, NextCursor: next}
	switch r.URL.Query().Get("include_median") {
	case "", "true":
		median, err := s.panel.MedianDuration(r.Context(), id)
		if err != nil {
			internalError(w, "get median duration", err)
			return
		}
		page.MedianDurationMs = median
	case "false":
	default:
		writeProblem(w, http.StatusBadRequest, newProblem("Validation failed", http.StatusBadRequest, apigen.ErrorCodeValidationFailed, "include_median must be true or false"))
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	runID, err := uuid.Parse(r.PathValue("run_id"))
	if err != nil {
		writeProblem(w, http.StatusNotFound, newProblem("Not found", http.StatusNotFound, apigen.ErrorCodeNotFound, "run not found"))
		return
	}

	run, err := s.panel.PanelRun(r.Context(), runID)
	if errors.Is(err, store.ErrRunNotFound) {
		writeProblem(w, http.StatusNotFound, newProblem("Not found", http.StatusNotFound, apigen.ErrorCodeNotFound, "run "+runID.String()+" not found"))
		return
	}
	if err != nil {
		internalError(w, "get run", err)
		return
	}

	job, err := s.panel.PanelJob(r.Context(), run.JobID)
	if errors.Is(err, store.ErrJobNotFound) {
		writeProblem(w, http.StatusNotFound, newProblem("Not found", http.StatusNotFound, apigen.ErrorCodeNotFound, "job "+run.JobID+" not found"))
		return
	}
	if err != nil {
		internalError(w, "get run job", err)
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
	run.StartHost, run.FinishHost = nonBlankHost(run.StartHost), nonBlankHost(run.FinishHost)
	state := monitor.EvaluateRun(run.Monitor(), settings, now)

	out := apigen.RunDetail{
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

	if run.StartReceivedAt != nil && run.StartOccurredAt != nil {
		out.Start = &apigen.EventInfo{
			OccurredAt: run.StartOccurredAt.UTC(),
			ReceivedAt: run.StartReceivedAt.UTC(),
			Host:       run.StartHost,
			Message:    run.StartMessage,
		}
	}

	if run.FinishReceivedAt != nil && run.FinishOccurredAt != nil {
		finish := &apigen.FinishEventInfo{
			OccurredAt: run.FinishOccurredAt.UTC(),
			ReceivedAt: run.FinishReceivedAt.UTC(),
			Host:       run.FinishHost,
			Message:    run.FinishMessage,
		}
		if run.ReportedDurationMs != nil {
			finish.ReportedDurationMs = *run.ReportedDurationMs
		}
		out.Finish = finish
	}

	if run.StartReceivedAt != nil && run.FinishReceivedAt != nil {
		out.DurationMs = run.ReportedDurationMs
	}

	return out
}

func runPageSize(r *http.Request) (int, error) {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return defaultRunPageSize, nil
	}

	limit, err := strconv.Atoi(raw)
	if err != nil || limit < 1 || limit > maxRunPageSize {
		return 0, errors.New("limit must be between 1 and 100")
	}

	return limit, nil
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
