package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kewldan/Wozniak/internal/agentapi"
)

const testAgentToken = "agent-token-for-tests-0123456789abcdef"

func TestLoadAgentConfig(t *testing.T) {
	for _, tc := range []struct {
		name, listen, token string
		want                string
		err                 string
	}{
		{name: "defaults", token: testAgentToken, want: defaultAgentListen},
		{name: "custom address", listen: "172.17.0.1:9200", token: testAgentToken, want: "172.17.0.1:9200"},
		{name: "missing token", err: "WOZNIAK_AGENT_TOKEN"},
		{name: "short token", token: "short", err: "WOZNIAK_AGENT_TOKEN"},
		{name: "example token", token: "change-me-to-another-random-32-byte-hex-value", err: "example value"},
		{name: "no port", listen: "127.0.0.1", token: testAgentToken, err: "WOZNIAK_AGENT_LISTEN"},
		{name: "bad port", listen: ":70000", token: testAgentToken, err: "port"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := map[string]string{"WOZNIAK_AGENT_LISTEN": tc.listen, "WOZNIAK_AGENT_TOKEN": tc.token}
			cfg, err := loadAgentConfig(func(key string) string { return env[key] })
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("error = %v, want one mentioning %s", err, tc.err)
				}
				return
			}
			if err != nil || cfg.listen != tc.want {
				t.Fatalf("listen = %q, %v; want %q", cfg.listen, err, tc.want)
			}
		})
	}
}

func testAgent() *agent {
	started := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	return &agent{
		host:      "m3105",
		version:   "v1.0.0",
		token:     testAgentToken,
		startedAt: started,
		now:       func() time.Time { return started.Add(time.Hour) },
	}
}

func TestAgentHealth(t *testing.T) {
	srv := httptest.NewServer(testAgent().handler())
	defer srv.Close()

	for _, tc := range []struct {
		name, path, auth string
		status           int
	}{
		{name: "valid token", path: "/healthz", auth: "Bearer " + testAgentToken, status: http.StatusOK},
		{name: "no token", path: "/healthz", status: http.StatusUnauthorized},
		{name: "wrong token", path: "/healthz", auth: "Bearer " + strings.Repeat("x", len(testAgentToken)), status: http.StatusUnauthorized},
		{name: "wrong scheme", path: "/healthz", auth: "Basic " + testAgentToken, status: http.StatusUnauthorized},
		{name: "metrics without token", path: "/metrics", status: http.StatusUnauthorized},
		{name: "unknown path", path: "/missing", auth: "Bearer " + testAgentToken, status: http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, srv.URL+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.auth != "" {
				req.Header.Set("Authorization", tc.auth)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != tc.status {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.status)
			}
			if tc.status == http.StatusUnauthorized && resp.Header.Get("WWW-Authenticate") != "Bearer" {
				t.Errorf("WWW-Authenticate = %q, want Bearer", resp.Header.Get("WWW-Authenticate"))
			}
			if tc.status != http.StatusOK {
				return
			}
			var got agentapi.AgentHealth
			if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			want := agentapi.AgentHealth{
				Host:      "m3105",
				Version:   "v1.0.0",
				StartedAt: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC),
				AgentTime: time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC),
			}
			if got != want {
				t.Fatalf("health = %+v, want %+v", got, want)
			}
		})
	}
}

func TestServeAgentStopsOnSignal(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var logs bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- serveAgent(ctx, listener, testAgent(), &logs) }()

	req, err := http.NewRequest(http.MethodGet, "http://"+listener.Addr().String()+"/healthz", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testAgentToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serveAgent = %v, want nil after shutdown", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("agent did not stop")
	}
	if !strings.Contains(logs.String(), `listening on 127.0.0.1:`) || strings.Contains(logs.String(), testAgentToken) {
		t.Fatalf("log = %q, want the address and no token", logs.String())
	}
}

func TestRunAgentRejectsMissingToken(t *testing.T) {
	var stderr bytes.Buffer
	if got := run([]string{"agent"}, func(string) string { return "" }, nil, io.Discard, &stderr, defaultEventDelivery()); got != 2 {
		t.Fatalf("exit code = %d, want 2", got)
	}
	if !strings.Contains(stderr.String(), "WOZNIAK_AGENT_TOKEN") {
		t.Fatalf("stderr = %q, want the missing variable", stderr.String())
	}
}

func TestDiskLogReportsChangesOnce(t *testing.T) {
	var out bytes.Buffer
	log := diskLog{out: &out}
	for _, err := range []error{nil, errors.New("denied"), errors.New("denied"), nil, nil} {
		log.report("/mnt/data", err)
	}
	want := "jobrun agent: no metrics for disk \"/mnt/data\": denied\njobrun agent: disk \"/mnt/data\" is readable again\n"
	if out.String() != want {
		t.Fatalf("log = %q, want %q", out.String(), want)
	}
}
