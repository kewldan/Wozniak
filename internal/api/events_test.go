package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/store"
)

type fakeRecorder struct {
	jobErr    error
	recordErr error
	duplicate bool
	inputs    []store.EventInput
}

func (f *fakeRecorder) RecordEvent(ctx context.Context, in store.EventInput) (store.EventReceipt, error) {
	if f.jobErr != nil {
		return store.EventReceipt{}, f.jobErr
	}
	if f.recordErr != nil {
		return store.EventReceipt{}, f.recordErr
	}

	f.inputs = append(f.inputs, in)

	return store.EventReceipt{
		RunID:      in.RunID,
		Type:       in.Type,
		ReceivedAt: time.Now().UTC(),
		Duplicate:  f.duplicate,
	}, nil
}

const (
	testRunID = "019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61"

	startBody = `{
		"type": "start",
		"job_id": "nightly-backup",
		"run_id": "019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61",
		"occurred_at": "2026-11-20T03:00:00.412Z",
		"host": "vm-01"
	}`

	finishBody = `{
		"type": "finish",
		"job_id": "nightly-backup",
		"run_id": "019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61",
		"occurred_at": "2026-11-20T03:02:41.907Z",
		"host": "vm-01",
		"exit_code": 2,
		"duration_ms": 161495,
		"message": "pg_dump: connection to server failed"
	}`
)

func TestEventStart(t *testing.T) {
	recorder := &fakeRecorder{}

	rec := postEvent(t, recorder, startBody)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body)
	}

	var receipt apigen.EventReceipt
	if err := json.Unmarshal(rec.Body.Bytes(), &receipt); err != nil {
		t.Fatalf("decode receipt: %v", err)
	}
	if uuid.UUID(receipt.RunId).String() != testRunID {
		t.Errorf("receipt.run_id = %s, want %s", uuid.UUID(receipt.RunId), testRunID)
	}
	if string(receipt.Type) != "start" {
		t.Errorf("receipt.type = %q, want %q", receipt.Type, "start")
	}
	if receipt.Duplicate {
		t.Error("receipt.duplicate = true, want false")
	}

	if len(recorder.inputs) != 1 {
		t.Fatalf("recorded %d events, want 1", len(recorder.inputs))
	}

	input := recorder.inputs[0]
	if input.Type != "start" {
		t.Errorf("event type = %q, want start", input.Type)
	}
	if input.JobID != "nightly-backup" {
		t.Errorf("job id = %q", input.JobID)
	}
	if input.OccurredAt != time.Date(2026, 11, 20, 3, 0, 0, 412000000, time.UTC) {
		t.Errorf("occurred_at = %v", input.OccurredAt)
	}
	if input.Host == nil || *input.Host != "vm-01" {
		t.Errorf("host = %v", input.Host)
	}
	if input.ExitCode != nil || input.DurationMs != nil {
		t.Error("start event must not carry finish fields")
	}
	if strings.TrimSpace(string(input.Payload)) != strings.TrimSpace(startBody) {
		t.Errorf("payload = %q, want the raw request body", input.Payload)
	}
}

func TestEventFinish(t *testing.T) {
	recorder := &fakeRecorder{}

	rec := postEvent(t, recorder, finishBody)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body)
	}
	if len(recorder.inputs) != 1 {
		t.Fatalf("recorded %d events, want 1", len(recorder.inputs))
	}

	input := recorder.inputs[0]
	if input.Type != "finish" {
		t.Errorf("event type = %q, want finish", input.Type)
	}
	if input.ExitCode == nil || *input.ExitCode != 2 {
		t.Errorf("exit code = %v, want 2", input.ExitCode)
	}
	if input.DurationMs == nil || *input.DurationMs != 161495 {
		t.Errorf("duration = %v, want 161495", input.DurationMs)
	}
	if input.Message == nil || *input.Message != "pg_dump: connection to server failed" {
		t.Errorf("message = %v", input.Message)
	}
}

func TestEventStartAndFinishShareRun(t *testing.T) {
	recorder := &fakeRecorder{}

	if rec := postEvent(t, recorder, startBody); rec.Code != http.StatusCreated {
		t.Fatalf("start status = %d, body = %s", rec.Code, rec.Body)
	}
	if rec := postEvent(t, recorder, finishBody); rec.Code != http.StatusCreated {
		t.Fatalf("finish status = %d, body = %s", rec.Code, rec.Body)
	}

	if len(recorder.inputs) != 2 {
		t.Fatalf("recorded %d events, want 2", len(recorder.inputs))
	}
	if recorder.inputs[0].RunID != recorder.inputs[1].RunID {
		t.Fatalf("runs differ: %s and %s", recorder.inputs[0].RunID, recorder.inputs[1].RunID)
	}
	if recorder.inputs[0].Type != "start" || recorder.inputs[1].Type != "finish" {
		t.Errorf("types = %q, %q", recorder.inputs[0].Type, recorder.inputs[1].Type)
	}
}

func TestEventUnknownJob(t *testing.T) {
	recorder := &fakeRecorder{jobErr: store.ErrJobNotFound}

	rec := postEvent(t, recorder, startBody)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnprocessableEntity)
	}

	var problem apigen.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if problem.Code != apigen.ErrorCodeUnknownJob {
		t.Errorf("code = %q, want %q", problem.Code, apigen.ErrorCodeUnknownJob)
	}
	if len(recorder.inputs) != 0 {
		t.Error("unknown job must not be stored")
	}
}

func TestEventInvalidJSON(t *testing.T) {
	rec := postEvent(t, &fakeRecorder{}, `{"type":`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}

	var problem apigen.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if problem.Code != apigen.ErrorCodeInvalidJson {
		t.Errorf("code = %q, want %q", problem.Code, apigen.ErrorCodeInvalidJson)
	}
}

func TestEventMissingRunID(t *testing.T) {
	body := `{"type":"start","job_id":"nightly-backup","occurred_at":"2026-11-20T03:00:00Z"}`

	rec := postEvent(t, &fakeRecorder{}, body)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}

	var problem apigen.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if problem.Code != apigen.ErrorCodeValidationFailed {
		t.Errorf("code = %q, want %q", problem.Code, apigen.ErrorCodeValidationFailed)
	}
}

func TestEventBodyTooLarge(t *testing.T) {
	body := `{"type":"start","job_id":"nightly-backup","message":"` + strings.Repeat("a", maxEventBodyBytes) + `"}`

	rec := postEvent(t, &fakeRecorder{}, body)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusRequestEntityTooLarge)
	}
}

const testToken = "test-token-0123456789abcdef0123456789ab"

func postEvent(t *testing.T, recorder EventRecorder, body string) *httptest.ResponseRecorder {
	t.Helper()

	return postEventWithHeader(t, recorder, "Bearer "+testToken, body)
}

func postEventWithHeader(t *testing.T, recorder EventRecorder, authorization string, body string) *httptest.ResponseRecorder {
	t.Helper()

	server := New(nil, recorder, testToken)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, request)

	return rec
}

func TestEventFinishWithoutExitCode(t *testing.T) {
	body := `{"type":"finish","job_id":"nightly-backup","run_id":"019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61","occurred_at":"2026-11-20T03:02:41.907Z","duration_ms":161495}`
	recorder := &fakeRecorder{}

	rec := postEvent(t, recorder, body)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusBadRequest, rec.Body)
	}

	var problem apigen.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if problem.Code != apigen.ErrorCodeValidationFailed {
		t.Errorf("code = %q, want %q", problem.Code, apigen.ErrorCodeValidationFailed)
	}
	if len(recorder.inputs) != 0 {
		t.Error("a finish without exit_code must not be stored")
	}
}

func TestEventFinishWithoutDuration(t *testing.T) {
	body := `{"type":"finish","job_id":"nightly-backup","run_id":"019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61","occurred_at":"2026-11-20T03:02:41.907Z","exit_code":0}`
	recorder := &fakeRecorder{}

	rec := postEvent(t, recorder, body)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusBadRequest, rec.Body)
	}
	if len(recorder.inputs) != 0 {
		t.Error("a finish without duration_ms must not be stored")
	}
}

func TestEventAuthorization(t *testing.T) {
	tests := []struct {
		name          string
		authorization string
		wantStatus    int
		wantCode      apigen.ErrorCode
	}{
		{
			name:       "no header",
			wantStatus: http.StatusUnauthorized,
			wantCode:   apigen.ErrorCodeUnauthorized,
		},
		{
			name:          "empty bearer",
			authorization: "Bearer ",
			wantStatus:    http.StatusUnauthorized,
			wantCode:      apigen.ErrorCodeUnauthorized,
		},
		{
			name:          "basic auth",
			authorization: "Basic dXNlcjpwYXNz",
			wantStatus:    http.StatusUnauthorized,
			wantCode:      apigen.ErrorCodeUnauthorized,
		},
		{
			name:          "wrong token",
			authorization: "Bearer 0123456789abcdef0123456789abcdef",
			wantStatus:    http.StatusUnauthorized,
			wantCode:      apigen.ErrorCodeUnauthorized,
		},
		{
			name:          "correct token",
			authorization: "Bearer " + testToken,
			wantStatus:    http.StatusCreated,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := &fakeRecorder{}

			rec := postEventWithHeader(t, recorder, tt.authorization, startBody)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tt.wantStatus, rec.Body)
			}

			if tt.wantCode != "" {
				var problem apigen.Problem
				if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
					t.Fatalf("decode problem: %v", err)
				}
				if problem.Code != tt.wantCode {
					t.Errorf("code = %q, want %q", problem.Code, tt.wantCode)
				}
			}

			if tt.wantStatus == http.StatusUnauthorized {
				if got := rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
					t.Errorf("WWW-Authenticate = %q, want Bearer", got)
				}
			}

			wantRecorded := 0
			if tt.wantStatus == http.StatusCreated {
				wantRecorded = 1
			}
			if len(recorder.inputs) != wantRecorded {
				t.Errorf("recorded %d events, want %d", len(recorder.inputs), wantRecorded)
			}
		})
	}
}

func TestEventDuplicate(t *testing.T) {
	recorder := &fakeRecorder{duplicate: true}

	rec := postEvent(t, recorder, finishBody)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body)
	}

	var receipt apigen.EventReceipt
	if err := json.Unmarshal(rec.Body.Bytes(), &receipt); err != nil {
		t.Fatalf("decode receipt: %v", err)
	}
	if !receipt.Duplicate {
		t.Error("receipt.duplicate = false, want true")
	}
}

func TestEventUnknownType(t *testing.T) {
	body := `{"type":"pause","job_id":"nightly-backup","run_id":"019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61","occurred_at":"2026-11-20T03:00:00Z"}`
	recorder := &fakeRecorder{}

	rec := postEvent(t, recorder, body)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusBadRequest, rec.Body)
	}

	var problem apigen.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if problem.Code != apigen.ErrorCodeValidationFailed {
		t.Errorf("code = %q, want %q", problem.Code, apigen.ErrorCodeValidationFailed)
	}
	if problem.Detail == nil || !strings.Contains(*problem.Detail, "start or finish") {
		t.Errorf("detail = %v, want it to name the allowed types", problem.Detail)
	}
	if len(recorder.inputs) != 0 {
		t.Error("an event with an unknown type must not be stored")
	}
}

func postEventWithContentType(t *testing.T, contentType string, body string) *httptest.ResponseRecorder {
	t.Helper()

	server := New(nil, &fakeRecorder{}, testToken)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/events", strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+testToken)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, request)

	return rec
}

func problemCode(t *testing.T, rec *httptest.ResponseRecorder) apigen.ErrorCode {
	t.Helper()

	var problem apigen.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}

	return problem.Code
}

func TestEventContentType(t *testing.T) {
	tests := []struct {
		contentType string
		wantStatus  int
	}{
		{"application/json", http.StatusCreated},
		{"application/json; charset=utf-8", http.StatusCreated},
		{"", http.StatusUnsupportedMediaType},
		{"text/plain", http.StatusUnsupportedMediaType},
		{"application/x-www-form-urlencoded", http.StatusUnsupportedMediaType},
	}

	for _, tt := range tests {
		t.Run(tt.contentType, func(t *testing.T) {
			rec := postEventWithContentType(t, tt.contentType, startBody)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusUnsupportedMediaType && problemCode(t, rec) != apigen.ErrorCodeUnsupportedMediaType {
				t.Errorf("code = %q, want %q", problemCode(t, rec), apigen.ErrorCodeUnsupportedMediaType)
			}
		})
	}
}

func TestEventRejectsTextPostgresCannotStore(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		wantCode apigen.ErrorCode
	}{
		{
			name:     "invalid UTF-8",
			body:     strings.Replace(startBody, "vm-01", "vm-\xff", 1),
			wantCode: apigen.ErrorCodeInvalidJson,
		},
		{
			name:     "NUL in message",
			body:     strings.Replace(finishBody, "pg_dump", `pg\u0000dump`, 1),
			wantCode: apigen.ErrorCodeValidationFailed,
		},
		{
			name:     "high surrogate alone",
			body:     strings.Replace(finishBody, "pg_dump", `\ud800`, 1),
			wantCode: apigen.ErrorCodeValidationFailed,
		},
		{
			name:     "high surrogate before another escape",
			body:     strings.Replace(finishBody, "pg_dump", `\ud800\u0041`, 1),
			wantCode: apigen.ErrorCodeValidationFailed,
		},
		{
			name:     "low surrogate alone",
			body:     strings.Replace(finishBody, "pg_dump", `\udc00`, 1),
			wantCode: apigen.ErrorCodeValidationFailed,
		},
		{
			name:     "number too large in an unknown field",
			body:     withUnknownField("1e999999"),
			wantCode: apigen.ErrorCodeValidationFailed,
		},
		{
			name:     "number too small in an unknown field",
			body:     withUnknownField("1e-999999"),
			wantCode: apigen.ErrorCodeValidationFailed,
		},
		{
			name:     "deep nesting in an unknown field",
			body:     withUnknownField(strings.Repeat("[", 5000) + strings.Repeat("]", 5000)),
			wantCode: apigen.ErrorCodeValidationFailed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := &fakeRecorder{}
			rec := postEvent(t, recorder, tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
			if code := problemCode(t, rec); code != tt.wantCode {
				t.Errorf("code = %q, want %q", code, tt.wantCode)
			}
			if len(recorder.inputs) != 0 {
				t.Error("rejected event must not be stored")
			}
		})
	}
}

func TestEventRunJobMismatch(t *testing.T) {
	rec := postEvent(t, &fakeRecorder{recordErr: store.ErrRunJobMismatch}, finishBody)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
	if code := problemCode(t, rec); code != apigen.ErrorCodeRunJobMismatch {
		t.Errorf("code = %q, want %q", code, apigen.ErrorCodeRunJobMismatch)
	}
}

func TestEventNormalizesBlankHost(t *testing.T) {
	for _, body := range []string{startBody, finishBody} {
		recorder := &fakeRecorder{}
		rec := postEvent(t, recorder, strings.Replace(body, "vm-01", "", 1))
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
		if recorder.inputs[0].Host != nil {
			t.Error("blank host persisted")
		}
	}
}

func withUnknownField(value string) string {
	return strings.Replace(startBody, `"type": "start",`, `"type": "start", "future": `+value+`,`, 1)
}

func TestEventAcceptsUnusualButStorableText(t *testing.T) {
	for _, body := range []string{
		strings.Replace(finishBody, "pg_dump", `\ud83d\ude00 \\ud800 \\u0000`, 1),
		withUnknownField(`{"n": [1e100, -0.5E-3, 12345678901234567890], "s": null}`),
	} {
		if rec := postEvent(t, &fakeRecorder{}, body); rec.Code != http.StatusCreated {
			t.Errorf("status = %d, body = %s", rec.Code, rec.Body)
		}
	}
}

func TestEventFieldErrors(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		fields     []string
	}{
		{"every field missing", `{}`, []string{"type", "job_id", "run_id", "occurred_at"}},
		{"null body", `null`, []string{"type", "job_id", "run_id", "occurred_at"}},
		{"bad run id", strings.Replace(startBody, testRunID, "nope", 1), []string{"run_id"}},
		{"wrong types", strings.Replace(startBody, `"vm-01"`, `7`, 1), []string{"host"}},
		{"missing finish fields", strings.Replace(startBody, `"start"`, `"finish"`, 1), []string{"exit_code", "duration_ms"}},
		{"exit code", strings.Replace(finishBody, `"exit_code": 2`, `"exit_code": 256`, 1), []string{"exit_code"}},
		{"duration", strings.Replace(finishBody, "161495", "9223372036854775807", 1), []string{"duration_ms"}},
		{"year 10000 in UTC", strings.Replace(startBody, "2026-11-20T03:00:00.412Z", "9999-12-31T23:59:59-23:59", 1), []string{"occurred_at"}},
		{"year 0", strings.Replace(startBody, "2026-11-20T03:00:00.412Z", "0000-06-01T00:00:00Z", 1), []string{"occurred_at"}},
		{"long message", strings.Replace(finishBody, "pg_dump", strings.Repeat("ы", 1025), 1), []string{"message"}},
		{"bad sample", finishWithResources(`{"cpu_time_ms":1,"peak_rss_bytes":1,"sample_interval_ms":5000,"samples":[{}]}`), []string{"resources.samples[0]"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			recorder := &fakeRecorder{}
			rec := postEvent(t, recorder, tt.body)
			problem := decode[apigen.Problem](t, rec)
			if rec.Code != http.StatusBadRequest || problem.Code != apigen.ErrorCodeValidationFailed || problem.Errors == nil {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
			}
			var got []string
			for _, e := range *problem.Errors {
				got = append(got, e.Field)
			}
			if !slices.Equal(got, tt.fields) {
				t.Errorf("fields = %v, want %v", got, tt.fields)
			}
			if problem.Detail == nil || !strings.Contains(*problem.Detail, tt.fields[0]) {
				t.Errorf("detail = %v, want it to name the field for jobrun logs", problem.Detail)
			}
			if len(recorder.inputs) != 0 {
				t.Error("rejected event must not be stored")
			}
		})
	}
}
