package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/hostcheck"
	"github.com/kewldan/Wozniak/internal/store"
)

func TestHostMetricsBecomeStaleWhileAgentStaysOnline(t *testing.T) {
	ctx := t.Context()
	pool := openPool(t, testJobs())
	var metricsOnline atomic.Bool
	metricsOnline.Store(true)
	agent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/healthz":
			_, _ = fmt.Fprint(w, `{"host":"vm-01","version":"dev","started_at":"2026-12-10T09:00:00Z","agent_time":"2026-12-10T12:00:00Z"}`)
		case r.URL.Path == "/metrics" && metricsOnline.Load():
			_, _ = fmt.Fprint(w, "# TYPE wozniak_host_uptime_seconds gauge\nwozniak_host_uptime_seconds 100\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer agent.Close()

	hosts := []config.HostSpec{{Name: "vm-01", Address: strings.TrimPrefix(agent.URL, "http://")}}
	if _, err := store.SyncHosts(ctx, pool, hosts); err != nil {
		t.Fatal(err)
	}
	prober := hostcheck.NewProber(testToken, time.Second)
	checker := hostcheck.New(hosts, store.New(pool), prober.Probe, time.Second, hostcheck.LogChange)
	handler := handlerOf(pool)
	poll := func() apigen.HostMetrics {
		t.Helper()
		if err := checker.Check(ctx); err != nil {
			t.Fatal(err)
		}
		rec := request(t, handler, http.MethodGet, "/api/v1/hosts/vm-01/metrics", "")
		var response apigen.HostMetrics
		if err := json.Unmarshal(rec.Body.Bytes(), &response); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("metrics response = %d, %s", rec.Code, rec.Body)
		}
		return response
	}

	fresh := poll()
	if fresh.Stale || len(fresh.Latest) != 1 {
		t.Fatalf("first scrape should be fresh: %+v", fresh)
	}
	metricsOnline.Store(false)
	stale := poll()
	if !stale.Stale || len(stale.Latest) != 1 || !stale.Latest[0].At.Equal(fresh.Latest[0].At) {
		t.Fatalf("failed scrape should preserve and mark the previous value: %+v", stale)
	}
	rec := request(t, handler, http.MethodGet, "/api/v1/hosts/vm-01", "")
	var host apigen.Host
	if err := json.Unmarshal(rec.Body.Bytes(), &host); rec.Code != http.StatusOK || err != nil || host.State != apigen.Online {
		t.Fatalf("agent should still be online: %d, %s", rec.Code, rec.Body)
	}
	metricsOnline.Store(true)
	recovered := poll()
	if recovered.Stale || len(recovered.Latest) != 1 || !recovered.Latest[0].At.After(fresh.Latest[0].At) {
		t.Fatalf("successful scrape should clear stale state: %+v", recovered)
	}
}
