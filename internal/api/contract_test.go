package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"

	apispec "github.com/kewldan/Wozniak/api"
	"github.com/kewldan/Wozniak/internal/hostmetrics"
	"github.com/kewldan/Wozniak/internal/monitor"
	"github.com/kewldan/Wozniak/internal/store"
)

const specURL = "https://wozniak.test/openapi.json"

type contract struct {
	doc      map[string]any
	compiler *jsonschema.Compiler
}

func loadContract(t *testing.T) contract {
	t.Helper()
	var raw any
	if err := yaml.Unmarshal(apispec.OpenAPI, &raw); err != nil {
		t.Fatal(err)
	}
	// The validator expects the value types of its own JSON decoder.
	encoded, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.AssertFormat()
	if err := compiler.AddResource(specURL, doc); err != nil {
		t.Fatal(err)
	}
	return contract{doc: doc.(map[string]any), compiler: compiler}
}

func escapePointer(part string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(part)
}

// check validates an answer against the schema the contract gives for its
// status and content type.
func (c contract) check(t *testing.T, method, path string, rec *httptest.ResponseRecorder) {
	t.Helper()
	status := strconv.Itoa(rec.Code)
	operation := c.doc["paths"].(map[string]any)[path].(map[string]any)[strings.ToLower(method)].(map[string]any)
	response, ok := operation["responses"].(map[string]any)[status].(map[string]any)
	if !ok {
		t.Errorf("%s %s: status %s is not in the contract", method, path, status)
		return
	}
	pointer := "/paths/" + escapePointer(path) + "/" + strings.ToLower(method) + "/responses/" + status
	if ref, ok := response["$ref"].(string); ok {
		pointer = strings.TrimPrefix(ref, "#")
		response = c.doc["components"].(map[string]any)["responses"].(map[string]any)[ref[strings.LastIndex(ref, "/")+1:]].(map[string]any)
	}
	contentType := rec.Header().Get("Content-Type")
	if _, ok := response["content"].(map[string]any)[contentType]; !ok {
		t.Errorf("%s %s %s: content type %q is not in the contract", method, path, status, contentType)
		return
	}
	schema, err := c.compiler.Compile(specURL + "#" + pointer + "/content/" + escapePointer(contentType) + "/schema")
	if err != nil {
		t.Fatal(err)
	}
	body, err := jsonschema.UnmarshalJSON(rec.Body)
	if err != nil {
		t.Errorf("%s %s %s: %v", method, path, status, err)
		return
	}
	if err := schema.Validate(body); err != nil {
		t.Errorf("%s %s %s: %v", method, path, status, err)
	}
}

func TestRoutesMatchContract(t *testing.T) {
	var documented, served []string
	for path, item := range loadContract(t).doc["paths"].(map[string]any) {
		for method := range item.(map[string]any) {
			documented = append(documented, strings.ToUpper(method)+" "+path)
		}
	}
	for _, r := range (&Server{}).contractRoutes() {
		served = append(served, r.pattern)
	}
	slices.Sort(documented)
	slices.Sort(served)
	if !slices.Equal(documented, served) {
		t.Errorf("contract and routes differ\ncontract: %v\nroutes:   %v", documented, served)
	}
}

type fakeHostMetrics []store.HostMetricPoint

func (f fakeHostMetrics) LatestHostMetrics(context.Context, string) ([]store.HostMetricPoint, error) {
	return f, nil
}

func (f fakeHostMetrics) HostMetricHistory(context.Context, string, store.BucketSize, time.Time, time.Time) ([]store.HostMetricPoint, error) {
	return f, nil
}

// contractServer has data in every optional field of the answers.
func contractServer() *Server {
	now := time.Now().UTC().Truncate(time.Microsecond)
	job := testJob()
	finished := store.Run{
		RunID: uuid.MustParse(testRunID), JobID: job.ID, FirstSeenAt: now,
		StartReceivedAt: &now, StartOccurredAt: &now, StartHost: ptr("vm-01"), StartMessage: ptr("started"),
		FinishReceivedAt: &now, FinishOccurredAt: &now, FinishHost: ptr("vm-01"), FinishMessage: ptr("done"),
		ExitCode: ptr(int16(3)), ReportedDurationMs: ptr(int64(1000)), Late: true,
	}
	running := store.Run{RunID: uuid.New(), JobID: job.ID, FirstSeenAt: now, StartReceivedAt: &now, StartOccurredAt: &now}
	view := func(id string, last *store.Run) store.JobView {
		named := job
		named.ID = id
		return store.JobView{
			Status:  store.JobStatus{Job: named, State: monitor.JobState{State: monitor.Pending, Since: now, NextStartDueAt: now}},
			LastRun: last, WeeklySuccessPercent: ptr(50.0),
		}
	}

	return &Server{
		token:  testToken,
		events: &fakeRecorder{},
		panel: &fakePanel{
			views: []store.JobView{view(job.ID, &finished), view("without-runs", nil)},
			job:   job, run: finished, runs: []store.Run{finished, running},
		},
		metrics: &fakeMetrics{
			metrics: map[uuid.UUID]store.RunMetrics{finished.RunID: {
				Run:       finished,
				Resources: &store.RunResource{CpuTimeMs: 1, PeakRssBytes: 2, SampleIntervalMs: 5000},
				Samples:   []store.RunSample{{At: now, OffsetMs: 1, CpuPercent: 1.5, RssBytes: 2}},
			}},
			trend: []store.ListJobTrendRow{{RunID: finished.RunID, FinishedAt: now, DurationMs: 1000, CpuTimeMs: ptr(int64(1)), PeakRssBytes: ptr(int64(2))}},
			stats: []store.StatsBucket{{Start: now, Runs: 1, AvgDurationMs: ptr(int64(1))}},
		},
		hosts: &fakeHosts{rows: []store.Host{{Name: "vm-01", State: "online", StateSince: now, LastCheckedAt: &now}}},
		hostMetrics: fakeHostMetrics{
			{At: now, Sample: hostmetrics.Sample{Metric: "load1", Value: 0.5}},
			{At: now, Sample: hostmetrics.Sample{Metric: "disk_total_bytes", Mount: "/", Value: 100}},
		},
	}
}

func TestResponsesMatchContract(t *testing.T) {
	captureLog(t)
	c := loadContract(t)
	server := contractServer()
	handler := server.Handler()

	answered := map[string]bool{"/api/v1/health": true} // needs a database, see below
	for _, tt := range []struct {
		path, target string
		status       int
	}{
		{"/api/v1/jobs", "/api/v1/jobs", 200},
		{"/api/v1/jobs/{job_id}", "/api/v1/jobs/nightly-backup", 200},
		{"/api/v1/jobs/{job_id}", "/api/v1/jobs/without-runs", 200},
		{"/api/v1/jobs/{job_id}", "/api/v1/jobs/unknown", 404},
		{"/api/v1/jobs/{job_id}/runs", runsPath + "?limit=1", 200},
		{"/api/v1/jobs/{job_id}/runs", runsPath, 200},
		{"/api/v1/jobs/{job_id}/runs", runsPath + "?late=maybe", 400},
		{"/api/v1/jobs/{job_id}/runs", runsPath + "?cursor=!", 400},
		{"/api/v1/jobs/{job_id}/trend", "/api/v1/jobs/nightly-backup/trend", 200},
		{"/api/v1/jobs/{job_id}/trend", "/api/v1/jobs/nightly-backup/trend?limit=0", 400},
		{"/api/v1/jobs/{job_id}/stats", "/api/v1/jobs/nightly-backup/stats?bucket=day", 200},
		{"/api/v1/jobs/{job_id}/stats", "/api/v1/jobs/nightly-backup/stats?bucket=week", 400},
		{"/api/v1/runs/{run_id}", "/api/v1/runs/" + testRunID, 200},
		{"/api/v1/runs/{run_id}", "/api/v1/runs/nope", 404},
		{"/api/v1/runs/{run_id}/metrics", "/api/v1/runs/" + testRunID + "/metrics", 200},
		{"/api/v1/hosts", "/api/v1/hosts", 200},
		{"/api/v1/hosts/{host}", "/api/v1/hosts/vm-01", 200},
		{"/api/v1/hosts/{host}", "/api/v1/hosts/vm-02", 404},
		{"/api/v1/hosts/{host}/metrics", "/api/v1/hosts/vm-01/metrics", 200},
	} {
		rec := get(handler, tt.target)
		if rec.Code != tt.status {
			t.Errorf("%s: status = %d, want %d, body = %s", tt.target, rec.Code, tt.status, rec.Body)
			continue
		}
		c.check(t, http.MethodGet, tt.path, rec)
		answered[tt.path] = true
	}

	const events = "/api/v1/events"
	answered[events] = true
	for _, tt := range []struct {
		body   string
		err    error
		repeat bool
		status int
	}{
		{body: startBody, status: 201},
		{body: finishBody, repeat: true, status: 200},
		{body: `{"type":`, status: 400},
		{body: `{}`, status: 400},
		{body: startBody, err: store.ErrRunJobMismatch, status: 409},
		{body: strings.Repeat(" ", maxEventBodyBytes+1), status: 413},
		{body: startBody, err: store.ErrJobNotFound, status: 422},
		{body: startBody, err: context.Canceled, status: 503},
	} {
		server.events = &fakeRecorder{recordErr: tt.err, duplicate: tt.repeat}
		rec := postTo(handler, tt.body)
		if rec.Code != tt.status {
			t.Errorf("event: status = %d, want %d, body = %s", rec.Code, tt.status, rec.Body)
			continue
		}
		c.check(t, http.MethodPost, events, rec)
	}
	for _, header := range []string{"", "Bearer " + testToken} { // 401, then 415
		request := httptest.NewRequest(http.MethodPost, events, strings.NewReader(startBody))
		request.Header.Set("Authorization", header)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, request)
		c.check(t, http.MethodPost, events, rec)
	}

	down := New(testPool(t, "127.0.0.1:1"), nil, testToken).Handler()
	for path := range c.doc["paths"].(map[string]any) {
		if !answered[path] {
			t.Errorf("%s has no case in this test", path)
		}
		if path != events {
			target := strings.NewReplacer("{job_id}", "a", "{host}", "a", "{run_id}", testRunID).Replace(path)
			c.check(t, http.MethodGet, path, get(down, target))
		}
	}
}

func TestContractExamplesAreValidEvents(t *testing.T) {
	captureLog(t)
	c := loadContract(t)
	post := c.doc["paths"].(map[string]any)["/api/v1/events"].(map[string]any)["post"].(map[string]any)
	media := post["requestBody"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)
	for name, example := range media["examples"].(map[string]any) {
		body, err := json.Marshal(example.(map[string]any)["value"])
		if err != nil {
			t.Fatal(err)
		}
		if rec := postEvent(t, &fakeRecorder{}, string(body)); rec.Code != http.StatusCreated {
			t.Errorf("%s: status = %d, body = %s", name, rec.Code, rec.Body)
		}
	}
}
