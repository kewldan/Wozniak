package integration

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kewldan/Wozniak/internal/api"
	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/store"
)

func handlerOf(pool *pgxpool.Pool) http.Handler {
	return api.New(pool, store.NewEventService(pool), testToken).Handler()
}

func request(t *testing.T, handler http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()

	var payload io.Reader
	if body != "" {
		payload = strings.NewReader(body)
	}

	req := httptest.NewRequest(method, target, payload)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if method == http.MethodPost {
		req.Header.Set("Authorization", "Bearer "+testToken)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	return rec
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()

	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}

	return out
}

func eventBody(kind string, runID uuid.UUID, occurredAt time.Time, exitCode, durationMs int) string {
	if kind == "start" {
		return fmt.Sprintf(
			`{"type":"start","job_id":%q,"run_id":%q,"occurred_at":%q,"host":"vm-01"}`,
			testJobID, runID, occurredAt.Format(time.RFC3339Nano),
		)
	}

	return fmt.Sprintf(
		`{"type":"finish","job_id":%q,"run_id":%q,"occurred_at":%q,"host":"vm-01","exit_code":%d,"duration_ms":%d}`,
		testJobID, runID, occurredAt.Format(time.RFC3339Nano), exitCode, durationMs,
	)
}

func TestEventsAndReadAPI(t *testing.T) {
	pool := openPool(t, testJobs())
	handler := handlerOf(pool)

	runID := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()

	startBody := eventBody("start", runID, now.Add(-30*time.Second), 0, 0)
	finishBody := eventBody("finish", runID, now, 0, 30000)

	if rec := request(t, handler, http.MethodPost, "/api/v1/events", startBody); rec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, body = %s", rec.Code, rec.Body)
	}
	if rec := request(t, handler, http.MethodPost, "/api/v1/events", finishBody); rec.Code != http.StatusCreated {
		t.Fatalf("finish status = %d, body = %s", rec.Code, rec.Body)
	}

	rec := request(t, handler, http.MethodPost, "/api/v1/events", finishBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("repeated finish status = %d, want 200", rec.Code)
	}
	receipt := decodeBody[apigen.EventReceipt](t, rec)
	if !receipt.Duplicate {
		t.Error("repeated finish must be a duplicate")
	}

	rec = request(t, handler, http.MethodGet, "/api/v1/jobs", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("jobs status = %d, body = %s", rec.Code, rec.Body)
	}
	list := decodeBody[apigen.JobList](t, rec)
	if len(list.Items) != 1 {
		t.Fatalf("jobs = %d, want 1", len(list.Items))
	}

	item := list.Items[0]
	if item.Id != testJobID {
		t.Errorf("job id = %q", item.Id)
	}
	if item.State != apigen.JobStateSucceeded {
		t.Errorf("state = %q, want succeeded", item.State)
	}
	if item.LastRun == nil {
		t.Fatal("last_run = nil")
	}
	if item.LastRun.DurationMs == nil || *item.LastRun.DurationMs != 30000 {
		t.Errorf("last_run.duration_ms = %v, want 30000", item.LastRun.DurationMs)
	}
	if item.LastRun.RunId != apigen.RunId(runID) {
		t.Errorf("last_run.run_id = %v, want %v", item.LastRun.RunId, runID)
	}

	rec = request(t, handler, http.MethodGet, "/api/v1/jobs/"+testJobID, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("job status = %d, body = %s", rec.Code, rec.Body)
	}

	rec = request(t, handler, http.MethodGet, "/api/v1/jobs/"+testJobID+"/runs?limit=10", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("runs status = %d, body = %s", rec.Code, rec.Body)
	}
	page := decodeBody[apigen.RunPage](t, rec)
	if len(page.Items) != 1 {
		t.Fatalf("runs = %d, want 1", len(page.Items))
	}
	if page.NextCursor != nil {
		t.Errorf("next_cursor = %v on the only page, want null", page.NextCursor)
	}

	rec = request(t, handler, http.MethodGet, "/api/v1/runs/"+runID.String(), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("run status = %d, body = %s", rec.Code, rec.Body)
	}
	detail := decodeBody[apigen.RunDetail](t, rec)
	if detail.DurationMs == nil || *detail.DurationMs != 30000 {
		t.Errorf("duration_ms = %v, want 30000", detail.DurationMs)
	}
	if detail.Start == nil || detail.Finish == nil {
		t.Fatal("run detail must include both events")
	}
	if detail.Finish.ReportedDurationMs != 30000 {
		t.Errorf("reported_duration_ms = %d", detail.Finish.ReportedDurationMs)
	}
	if detail.Status != apigen.RunStatusSucceeded {
		t.Errorf("status = %q, want succeeded", detail.Status)
	}
}

func TestReadAPIPagination(t *testing.T) {
	pool := openPool(t, testJobs())
	handler := handlerOf(pool)

	for i := 0; i < 3; i++ {
		runID := uuid.Must(uuid.NewV7())
		now := time.Now().UTC()

		if rec := request(t, handler, http.MethodPost, "/api/v1/events", eventBody("start", runID, now.Add(-time.Minute), 0, 0)); rec.Code != http.StatusCreated {
			t.Fatalf("start status = %d, body = %s", rec.Code, rec.Body)
		}
		if rec := request(t, handler, http.MethodPost, "/api/v1/events", eventBody("finish", runID, now, 0, 1000+i)); rec.Code != http.StatusCreated {
			t.Fatalf("finish status = %d, body = %s", rec.Code, rec.Body)
		}
	}

	rec := request(t, handler, http.MethodGet, "/api/v1/jobs/"+testJobID+"/runs?limit=2", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("first page status = %d, body = %s", rec.Code, rec.Body)
	}
	first := decodeBody[apigen.RunPage](t, rec)
	if len(first.Items) != 2 {
		t.Fatalf("first page items = %d, want 2", len(first.Items))
	}
	if first.NextCursor == nil {
		t.Fatal("next_cursor = nil, want a cursor")
	}

	rec = request(t, handler, http.MethodGet, "/api/v1/jobs/"+testJobID+"/runs?limit=2&cursor="+*first.NextCursor, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("second page status = %d, body = %s", rec.Code, rec.Body)
	}
	second := decodeBody[apigen.RunPage](t, rec)
	for _, page := range []apigen.RunPage{first, second} {
		if page.MedianDurationMs == nil || *page.MedianDurationMs != 1001 {
			t.Errorf("expected full-history median of 1001 ms, got %+v", page)
		}
	}
	if len(second.Items) != 1 {
		t.Fatalf("second page items = %d, want 1", len(second.Items))
	}
	if second.NextCursor != nil {
		t.Errorf("next_cursor = %v on the last page, want null", second.NextCursor)
	}
	if second.Items[0].RunId == first.Items[0].RunId || second.Items[0].RunId == first.Items[1].RunId {
		t.Error("pages overlap")
	}
}

func TestReadAPIDurationNeedsBothEvents(t *testing.T) {
	pool := openPool(t, testJobs())
	handler := handlerOf(pool)

	runID := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()

	if rec := request(t, handler, http.MethodPost, "/api/v1/events", eventBody("start", runID, now, 0, 0)); rec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, body = %s", rec.Code, rec.Body)
	}

	rec := request(t, handler, http.MethodGet, "/api/v1/jobs", "")
	list := decodeBody[apigen.JobList](t, rec)
	if len(list.Items) != 1 || list.Items[0].LastRun == nil {
		t.Fatalf("jobs = %s", rec.Body)
	}
	if duration := list.Items[0].LastRun.DurationMs; duration != nil {
		t.Errorf("duration_ms = %v for a run without a finish, want null", *duration)
	}

	rec = request(t, handler, http.MethodGet, "/api/v1/runs/"+runID.String(), "")
	detail := decodeBody[apigen.RunDetail](t, rec)
	if detail.DurationMs != nil {
		t.Errorf("run detail duration_ms = %v, want null", *detail.DurationMs)
	}
	if detail.Finish != nil {
		t.Error("finish must be null without a finish event")
	}
}

func TestReadAPINotFound(t *testing.T) {
	pool := openPool(t, nil)
	handler := handlerOf(pool)

	if rec := request(t, handler, http.MethodGet, "/api/v1/jobs/missing", ""); rec.Code != http.StatusNotFound {
		t.Errorf("unknown job status = %d, want 404", rec.Code)
	}
	if rec := request(t, handler, http.MethodGet, "/api/v1/jobs/missing/runs", ""); rec.Code != http.StatusNotFound {
		t.Errorf("unknown job runs status = %d, want 404", rec.Code)
	}
	if rec := request(t, handler, http.MethodGet, "/api/v1/runs/"+uuid.Must(uuid.NewV7()).String(), ""); rec.Code != http.StatusNotFound {
		t.Errorf("unknown run status = %d, want 404", rec.Code)
	}
	if rec := request(t, handler, http.MethodGet, "/api/v1/jobs", ""); rec.Code != http.StatusOK {
		t.Errorf("empty jobs status = %d, want 200", rec.Code)
	}
}

func eventBodyWithHost(kind string, runID uuid.UUID, host string, occurredAt time.Time, exitCode, durationMs int) string {
	if kind == "start" {
		return fmt.Sprintf(
			`{"type":"start","job_id":%q,"run_id":%q,"occurred_at":%q,"host":%q}`,
			testJobID, runID, occurredAt.Format(time.RFC3339Nano), host,
		)
	}

	return fmt.Sprintf(
		`{"type":"finish","job_id":%q,"run_id":%q,"occurred_at":%q,"host":%q,"exit_code":%d,"duration_ms":%d}`,
		testJobID, runID, occurredAt.Format(time.RFC3339Nano), host, exitCode, durationMs,
	)
}

func eventBodyNoHost(kind string, runID uuid.UUID, occurredAt time.Time, exitCode, durationMs int) string {
	if kind == "start" {
		return fmt.Sprintf(
			`{"type":"start","job_id":%q,"run_id":%q,"occurred_at":%q}`,
			testJobID, runID, occurredAt.Format(time.RFC3339Nano),
		)
	}

	return fmt.Sprintf(
		`{"type":"finish","job_id":%q,"run_id":%q,"occurred_at":%q,"exit_code":%d,"duration_ms":%d}`,
		testJobID, runID, occurredAt.Format(time.RFC3339Nano), exitCode, durationMs,
	)
}

func TestReadAPIHost(t *testing.T) {
	pool := openPool(t, testJobs())
	handler := handlerOf(pool)

	runID := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()

	if rec := request(t, handler, http.MethodPost, "/api/v1/events", eventBodyWithHost("start", runID, "vm-01", now.Add(-time.Minute), 0, 0)); rec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, body = %s", rec.Code, rec.Body)
	}
	if rec := request(t, handler, http.MethodPost, "/api/v1/events", eventBodyWithHost("finish", runID, "vm-02", now, 0, 1000)); rec.Code != http.StatusCreated {
		t.Fatalf("finish status = %d, body = %s", rec.Code, rec.Body)
	}

	rec := request(t, handler, http.MethodGet, "/api/v1/jobs", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("jobs status = %d, body = %s", rec.Code, rec.Body)
	}
	var list apigen.JobList
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode jobs: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].LastRun == nil {
		t.Fatalf("jobs = %s", rec.Body)
	}
	if h := list.Items[0].LastRun.Host; h == nil || *h != "vm-01" {
		t.Errorf("last_run.host = %v, want vm-01", h)
	}
	if h := list.Items[0].LastRun.FinishHost; h == nil || *h != "vm-02" {
		t.Errorf("last_run.finish_host = %v, want vm-02", h)
	}

	rec = request(t, handler, http.MethodGet, "/api/v1/jobs/"+testJobID+"/runs?limit=10", "")
	var page apigen.RunPage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode runs: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Host == nil || *page.Items[0].Host != "vm-01" {
		t.Errorf("runs host = %+v, want vm-01", page.Items)
	}

	rec = request(t, handler, http.MethodGet, "/api/v1/runs/"+runID.String(), "")
	var detail apigen.RunDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatalf("decode run: %v", err)
	}
	if detail.Host == nil || *detail.Host != "vm-01" {
		t.Errorf("host = %v, want vm-01", detail.Host)
	}
	if detail.StartHost == nil || *detail.StartHost != "vm-01" {
		t.Errorf("start_host = %v, want vm-01", detail.StartHost)
	}

	finishOnly := uuid.Must(uuid.NewV7())
	if rec := request(t, handler, http.MethodPost, "/api/v1/events", eventBodyWithHost("finish", finishOnly, "vm-03", now, 0, 500)); rec.Code != http.StatusCreated {
		t.Fatalf("finish-only status = %d, body = %s", rec.Code, rec.Body)
	}

	rec = request(t, handler, http.MethodGet, "/api/v1/runs/"+finishOnly.String(), "")
	var orphan apigen.RunDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &orphan); err != nil {
		t.Fatalf("decode finish-only run: %v", err)
	}
	if orphan.Host == nil || *orphan.Host != "vm-03" {
		t.Errorf("host = %v, want vm-03", orphan.Host)
	}
	if orphan.StartHost != nil {
		t.Errorf("start_host = %v, want null", orphan.StartHost)
	}
	startWithoutHost := uuid.Must(uuid.NewV7())
	if rec := request(t, handler, http.MethodPost, "/api/v1/events", eventBodyNoHost("start", startWithoutHost, now.Add(-time.Minute), 0, 0)); rec.Code != http.StatusCreated {
		t.Fatalf("start-without-host status = %d, body = %s", rec.Code, rec.Body)
	}
	if rec := request(t, handler, http.MethodPost, "/api/v1/events", eventBodyWithHost("finish", startWithoutHost, "vm-04", now, 0, 1000)); rec.Code != http.StatusCreated {
		t.Fatalf("finish status = %d, body = %s", rec.Code, rec.Body)
	}

	rec = request(t, handler, http.MethodGet, "/api/v1/runs/"+startWithoutHost.String(), "")
	var fallback apigen.RunDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &fallback); err != nil {
		t.Fatalf("decode run without start host: %v", err)
	}
	if fallback.Host == nil || *fallback.Host != "vm-04" {
		t.Errorf("host = %v, want vm-04", fallback.Host)
	}
	if fallback.StartHost != nil {
		t.Errorf("start_host = %v, want null", fallback.StartHost)
	}
	if fallback.FinishHost == nil || *fallback.FinishHost != "vm-04" {
		t.Errorf("finish_host = %v, want vm-04", fallback.FinishHost)
	}
	if fallback.Start == nil {
		t.Error("start = nil, want the start event")
	} else if fallback.Start.Host != nil {
		t.Errorf("start.host = %v, want null", fallback.Start.Host)
	}
}

func TestWeeklySuccess(t *testing.T) {
	pool := openPool(t, testJobs())
	handler := handlerOf(pool)
	read := func() *float64 {
		rec := request(t, handler, http.MethodGet, "/api/v1/jobs/"+testJobID, "")
		if rec.Code != http.StatusOK {
			t.Fatal(rec.Body.String())
		}
		return decodeBody[apigen.Job](t, rec).WeeklySuccessPercent
	}
	if read() != nil {
		t.Fatal("expected no percentage without finishes")
	}
	for _, code := range []int{1, 0} {
		id := uuid.Must(uuid.NewV7())
		for _, kind := range []string{"start", "finish"} {
			rec := request(t, handler, http.MethodPost, "/api/v1/events", eventBody(kind, id, time.Now().UTC(), code, 1000))
			if rec.Code != http.StatusCreated {
				t.Fatal(rec.Body.String())
			}
		}
	}
	if rate := read(); rate == nil || *rate != 50 {
		t.Fatal("expected one success out of two finishes")
	}
	rates, err := store.New(pool).WeeklySuccessRates(t.Context(), store.WeeklySuccessRatesParams{RangeFrom: time.Now().Add(time.Hour), RangeTo: time.Now().Add(8 * 24 * time.Hour)})
	if err != nil || len(rates) != 0 {
		t.Fatalf("future window: %v, %v", rates, err)
	}
}

func TestEventMessageEscapes(t *testing.T) {
	handler := handlerOf(openPool(t, testJobs()))
	for _, message := range []string{`Processing C:\u0000\logs`, `\\u0000`, "\x00", "\\\x00"} {
		id := uuid.Must(uuid.NewV7())
		encoded, err := json.Marshal(message)
		if err != nil {
			t.Fatal(err)
		}
		body := strings.TrimSuffix(eventBody("start", id, time.Now(), 0, 0), "}") + `,"message":` + string(encoded) + "}"
		rec := request(t, handler, http.MethodPost, "/api/v1/events", body)
		if strings.ContainsRune(message, 0) {
			if rec.Code != http.StatusBadRequest || decodeBody[apigen.Problem](t, rec).Code != apigen.ErrorCodeValidationFailed {
				t.Errorf("NUL in %q: %d %s", message, rec.Code, rec.Body)
			}
			continue
		}
		if rec.Code != http.StatusCreated {
			t.Errorf("literal %q: %d %s", message, rec.Code, rec.Body)
			continue
		}
		detail := decodeBody[apigen.RunDetail](t, request(t, handler, http.MethodGet, "/api/v1/runs/"+id.String(), ""))
		if detail.Message == nil || *detail.Message != message {
			t.Errorf("message %q did not round-trip", message)
		}
	}
}
