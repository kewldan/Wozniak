package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/store"
)

const runsPath = "/api/v1/jobs/nightly-backup/runs"

func TestListRunsFilters(t *testing.T) {
	panel := &fakePanel{job: testJob()}
	if rec := servePanel(t, panel, runsPath); rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if arg := panel.runsArg; arg.JobID != "nightly-backup" || arg.Status != nil || arg.Late != nil || arg.OldestFirst || arg.Now.IsZero() {
		t.Errorf("default arguments = %+v", arg)
	}

	if rec := servePanel(t, panel, runsPath+"?status=finish_overdue&late=false&order=oldest"); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if arg := panel.runsArg; arg.Status == nil || *arg.Status != "finish_overdue" || arg.Late == nil || *arg.Late || !arg.OldestFirst {
		t.Errorf("filtered arguments = %+v", arg)
	}

	for query, field := range map[string]string{
		"status=pending":     "status",
		"late=1":             "late",
		"order=desc":         "order",
		"limit=101":          "limit",
		"include_median=yes": "include_median",
	} {
		panel := &fakePanel{job: testJob()}
		rec := servePanel(t, panel, runsPath+"?"+query)
		problem := decode[apigen.Problem](t, rec)
		if rec.Code != http.StatusBadRequest || problem.Code != apigen.ErrorCodeValidationFailed {
			t.Errorf("%s: status = %d, body = %s", query, rec.Code, rec.Body)
			continue
		}
		if problem.Errors == nil || (*problem.Errors)[0].Field != field {
			t.Errorf("%s: errors = %v, want field %s", query, problem.Errors, field)
		}
		if panel.runsArg.JobID != "" || panel.medianCalls != 0 {
			t.Errorf("%s: the store was queried", query)
		}
	}
}

func TestListRunsCursorOrder(t *testing.T) {
	seen := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	run := func(minute int) store.Run {
		at := seen.Add(time.Duration(minute) * time.Minute)
		return store.Run{RunID: uuid.New(), JobID: "nightly-backup", FirstSeenAt: at, StartReceivedAt: &at, StartOccurredAt: &at}
	}
	panel := &fakePanel{job: testJob(), runs: []store.Run{run(0), run(1)}}

	page := decode[apigen.RunPage](t, servePanel(t, panel, runsPath+"?limit=1&order=oldest"))
	if page.NextCursor == nil {
		t.Fatal("no cursor")
	}
	oldest := *page.NextCursor
	if rec := servePanel(t, panel, runsPath+"?order=oldest&cursor="+oldest); rec.Code != http.StatusOK || !panel.runsArg.OldestFirst || !panel.runsArg.BeforeSeenAt.Equal(seen) {
		t.Errorf("same order: status = %d, arguments = %+v", rec.Code, panel.runsArg)
	}

	// A cursor issued before the order parameter existed.
	legacy := "eyJ0IjoiMjAyNi0xMS0yMFQxMDowMDowMFoiLCJpZCI6IjAxOWFhMWYwLTdjM2UtN2QyYS05YjFlLTNmNWMyYThkNGU2MSJ9"
	if rec := servePanel(t, panel, runsPath+"?cursor="+legacy); rec.Code != http.StatusOK || panel.runsArg.BeforeRunID.String() != testRunID {
		t.Errorf("legacy cursor: status = %d, body = %s", rec.Code, rec.Body)
	}

	for _, query := range []string{
		"cursor=" + oldest,
		"order=oldest&cursor=" + legacy,
		"cursor=!!!",
		"cursor=" + strings.Repeat("a", maxCursorLength+1),
	} {
		rec := servePanel(t, panel, runsPath+"?"+query)
		if rec.Code != http.StatusBadRequest || problemCode(t, rec) != apigen.ErrorCodeInvalidCursor {
			t.Errorf("%.40s: status = %d, body = %s", query, rec.Code, rec.Body)
		}
	}
}
