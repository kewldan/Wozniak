package hostcheck

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kewldan/Wozniak/internal/apigen"
)

const testToken = "agent-token-for-tests-0123456789abcdef"

func agentServer(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://")
}

// rawServer reads a request, writes answer and closes the connection.
func rawServer(t *testing.T, answer string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_, _ = conn.Read(make([]byte, 4096))
			_, _ = conn.Write([]byte(answer))
			_ = conn.Close()
		}
	}()
	return listener.Addr().String()
}

func TestProbeScrapesMetrics(t *testing.T) {
	health := `{"host":"m3105","version":"a\u0000b","started_at":"2026-12-10T09:00:00Z","agent_time":"2026-12-10T12:00:00Z"}`
	for _, tc := range []struct {
		name    string
		code    int
		body    string
		samples int
	}{
		{"metrics", 200, "# TYPE wozniak_host_load1 gauge\nwozniak_host_load1 0.5\n", 1},
		{"older agent", 404, "", 0},
		{"broken text", 200, "{", 0},
		{"too large", 200, strings.Repeat("#", maxMetricsBytes+1), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			address := agentServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/healthz" {
					_, _ = w.Write([]byte(health))
					return
				}
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(tc.body))
			})
			got := NewProber(testToken, time.Second).Probe(t.Context(), address)
			if got.State != apigen.Online || len(got.Samples) != tc.samples || got.Health.Version != "ab" {
				t.Fatalf("Probe() = %+v, want online with %d samples", got, tc.samples)
			}
		})
	}
}

func TestProbe(t *testing.T) {
	healthy := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" || r.Header.Get("Authorization") != "Bearer "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"host":"m3105","version":"` + strings.Repeat("v", 80) + `","started_at":"2026-12-10T09:00:00Z","agent_time":"2026-12-10T12:00:00Z"}`))
	}

	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	refusedAddress := closed.Addr().String()
	_ = closed.Close()

	for _, tc := range []struct {
		name    string
		address string
		token   string
		state   apigen.HostState
		err     string
	}{
		{name: "healthy", address: agentServer(t, healthy), token: testToken, state: apigen.Online},
		{name: "wrong token", address: agentServer(t, healthy), token: "other", state: apigen.AgentDown, err: "agent rejected the token"},
		{name: "server error", address: agentServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		}), token: testToken, state: apigen.AgentDown, err: "agent answered HTTP 502"},
		{name: "invalid answer", address: agentServer(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("<html>"))
		}), token: testToken, state: apigen.AgentDown, err: "agent sent an invalid answer"},
		{name: "redirect", address: agentServer(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://example.com/", http.StatusFound)
		}), token: testToken, state: apigen.AgentDown, err: "agent answered HTTP 302"},
		{name: "closed without an answer", address: rawServer(t, ""), token: testToken, state: apigen.AgentDown, err: "connection closed without an answer"},
		{name: "not HTTP", address: rawServer(t, "SSH-2.0-OpenSSH_9.9\r\n"), token: testToken, state: apigen.AgentDown, err: "agent sent an invalid answer"},
		{name: "connection refused", address: refusedAddress, token: testToken, state: apigen.AgentDown, err: "connection refused"},
		{name: "no answer", address: agentServer(t, func(_ http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}), token: testToken, state: apigen.Unreachable, err: "no answer within 0.2 s"},
		{name: "unknown name", address: "wozniak-no-such-host.invalid:9105", token: testToken, state: apigen.Unreachable, err: "name not resolved"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := NewProber(tc.token, 200*time.Millisecond).Probe(context.Background(), tc.address)
			if got.State != tc.state || got.Error != tc.err {
				t.Fatalf("Probe() = %s %q, want %s %q", got.State, got.Error, tc.state, tc.err)
			}
			if tc.state != apigen.Online {
				return
			}
			if got.Health.Host != "m3105" || len(got.Health.Version) != maxVersionLength ||
				!got.Health.StartedAt.Equal(time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)) {
				t.Fatalf("health = %+v, want the agent answer with the version cut to %d", got.Health, maxVersionLength)
			}
		})
	}

	for _, missing := range []string{"host", "version", "started_at", "agent_time"} {
		t.Run("missing "+missing, func(t *testing.T) {
			answer := map[string]string{
				"host":       "m3105",
				"version":    "dev",
				"started_at": "2026-12-10T09:00:00Z",
				"agent_time": "2026-12-10T12:00:00Z",
			}
			delete(answer, missing)
			body, err := json.Marshal(answer)
			if err != nil {
				t.Fatal(err)
			}
			address := agentServer(t, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write(body)
			})
			got := NewProber(testToken, 200*time.Millisecond).Probe(context.Background(), address)
			if got.State != apigen.AgentDown || got.Error != "agent sent an invalid answer" {
				t.Fatalf("Probe() = %s %q, want agent_down with invalid answer", got.State, got.Error)
			}
		})
	}
}
