package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/store"
)

// Path parameters are checked before the store sees them: a name that cannot
// exist is a 404, not a database error.

func jobIDParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("job_id")
	if !config.ValidJobID(id) {
		notFound(w, "job not found")
		return "", false
	}
	return id, true
}

func runIDParam(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("run_id"))
	if err != nil {
		notFound(w, "run not found")
		return uuid.Nil, false
	}
	return id, true
}

func (s *Server) findJob(w http.ResponseWriter, r *http.Request) (store.Job, bool) {
	id, ok := jobIDParam(w, r)
	if !ok {
		return store.Job{}, false
	}
	return s.loadJob(w, r, id)
}

func (s *Server) loadJob(w http.ResponseWriter, r *http.Request, id string) (store.Job, bool) {
	job, err := s.panel.PanelJob(r.Context(), id)
	if errors.Is(err, store.ErrJobNotFound) {
		notFound(w, "job "+id+" not found")
		return store.Job{}, false
	}
	if err != nil {
		storeError(w, r, "get job", err)
		return store.Job{}, false
	}
	return job, true
}

func (s *Server) findHost(w http.ResponseWriter, r *http.Request) (store.Host, bool) {
	name := r.PathValue("host")
	if !config.ValidHostName(name) {
		notFound(w, "host not found")
		return store.Host{}, false
	}
	host, err := s.hosts.GetHost(r.Context(), name)
	if errors.Is(err, store.ErrHostNotFound) {
		notFound(w, "host "+name+" not found")
		return store.Host{}, false
	}
	if err != nil {
		storeError(w, r, "get host", err)
		return store.Host{}, false
	}
	return host, true
}

type runsQuery struct {
	limit         int
	cursor        string
	status        *string
	late          *bool
	oldestFirst   bool
	includeMedian bool
}

// An empty value means the parameter is not set, for every parameter.
func parseRunsQuery(r *http.Request) (runsQuery, error) {
	query := r.URL.Query()
	out := runsQuery{cursor: query.Get("cursor"), includeMedian: true}
	var problems validationError

	limit, err := limitParam(r, defaultRunPageSize, maxRunPageSize)
	if err != nil {
		problems.add("limit", limitMessage(maxRunPageSize))
	}
	out.limit = limit

	if status := query.Get("status"); status != "" {
		if !apigen.RunStatus(status).Valid() {
			problems.add("status", "must be running, succeeded, failed or finish_overdue")
		}
		out.status = &status
	}
	out.late = boolParam(&problems, query, "late")
	if include := boolParam(&problems, query, "include_median"); include != nil {
		out.includeMedian = *include
	}
	switch order := apigen.ListJobRunsParamsOrder(query.Get("order")); order {
	case "", apigen.Newest:
	case apigen.Oldest:
		out.oldestFirst = true
	default:
		problems.add("order", "must be newest or oldest")
	}

	if len(problems) > 0 {
		return runsQuery{}, problems
	}
	return out, nil
}

func boolParam(problems *validationError, query url.Values, name string) *bool {
	var value bool
	switch query.Get(name) {
	case "":
		return nil
	case "true":
		value = true
	case "false":
	default:
		problems.add(name, "must be true or false")
		return nil
	}
	return &value
}

func limitParam(r *http.Request, fallback, highest int) (int, error) {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return fallback, nil
	}
	limit, err := strconv.Atoi(raw)
	if err != nil || limit < 1 || limit > highest {
		return 0, invalidField("limit", limitMessage(highest))
	}
	return limit, nil
}

func limitMessage(highest int) string {
	return fmt.Sprintf("must be an integer between 1 and %d", highest)
}
