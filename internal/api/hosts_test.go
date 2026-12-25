package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/store"
)

type fakeHosts struct {
	rows []store.Host
	err  error
}

func (f *fakeHosts) ListHosts(context.Context) ([]store.Host, error) {
	return f.rows, f.err
}

func (f *fakeHosts) GetHost(_ context.Context, name string) (store.Host, error) {
	if f.err != nil {
		return store.Host{}, f.err
	}
	for _, row := range f.rows {
		if row.Name == name {
			return row, nil
		}
	}
	return store.Host{}, store.ErrHostNotFound
}

func serveHosts(t *testing.T, hosts HostReader, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	(&Server{hosts: hosts}).Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestHosts(t *testing.T) {
	moscow := time.FixedZone("MSK", 3*60*60)
	since := time.Date(2026, 12, 10, 15, 0, 0, 0, moscow)
	seen := since.Add(10 * time.Minute)
	version := "v1.0.0"
	refused := "connection refused"
	reader := &fakeHosts{rows: []store.Host{
		{Name: "m3105", State: "online", StateSince: since, LastCheckedAt: &seen, LastSeenAt: &seen, AgentVersion: &version, AgentStartedAt: &since},
		{Name: "vm-02", State: "agent_down", StateSince: since, LastCheckedAt: &seen, LastError: &refused},
		{Name: "vm-03", State: "unknown", StateSince: since},
	}}

	rec := serveHosts(t, reader, "/api/v1/hosts")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var list apigen.HostList
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 3 || list.ServerTime.IsZero() {
		t.Fatalf("list = %+v, want three hosts and the server time", list)
	}
	online := list.Items[0]
	if online.State != apigen.Online || online.StateSince.Location() != time.UTC || !online.LastSeenAt.Equal(seen) || *online.AgentVersion != version || online.Error != nil {
		t.Fatalf("online host = %+v", online)
	}
	if down := list.Items[1]; down.State != apigen.AgentDown || *down.Error != refused || down.LastSeenAt != nil {
		t.Fatalf("agent_down host = %+v", down)
	}
	if fresh := list.Items[2]; fresh.State != apigen.Unknown || fresh.LastCheckedAt != nil || fresh.AgentVersion != nil {
		t.Fatalf("unknown host = %+v", fresh)
	}

	var raw map[string]any
	rec = serveHosts(t, reader, "/api/v1/hosts/vm-02")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, body = %s", rec.Code, rec.Body)
	}
	if err := json.NewDecoder(rec.Body).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	if _, leaked := raw["address"]; leaked || raw["name"] != "vm-02" || raw["last_seen_at"] != nil {
		t.Fatalf("host = %v, want vm-02 without an address and with null last_seen_at", raw)
	}
}

func TestHostsErrors(t *testing.T) {
	reader := &fakeHosts{}
	rec := serveHosts(t, reader, "/api/v1/hosts/nope")
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("missing host: status = %d, type = %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	// The store must not see a name that no machine can have.
	unused := &fakeHosts{err: errors.New("must not be called")}
	for _, target := range []string{"/api/v1/hosts/%00", "/api/v1/hosts/%ff/metrics"} {
		if rec := serveHosts(t, unused, target); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", target, rec.Code)
		}
	}

	rec = serveHosts(t, reader, "/api/v1/hosts")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), `{"items":[],`) {
		t.Fatalf("empty list: status = %d, body = %s", rec.Code, rec.Body)
	}

	reader.err = errors.New("database is down")
	for _, target := range []string{"/api/v1/hosts", "/api/v1/hosts/m3105"} {
		if rec := serveHosts(t, reader, target); rec.Code != http.StatusInternalServerError {
			t.Errorf("%s with a database error: status = %d, want 500", target, rec.Code)
		}
	}
}
