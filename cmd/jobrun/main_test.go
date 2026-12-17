package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestExecuteMeasuresDuration(t *testing.T) {
	result := execute([]string{"sh", "-c", "sleep 0.05; exit 3"}, nil, io.Discard, io.Discard)
	if result.exitCode != 3 || result.duration < 50*time.Millisecond {
		t.Fatalf("got exit %d after %s; want exit 3 after at least 50ms", result.exitCode, result.duration)
	}
}

func TestExecuteNonExecutable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "job")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if got := execute([]string{path}, nil, io.Discard, &stderr).exitCode; got != 126 || stderr.Len() == 0 {
		t.Fatalf("got exit %d, stderr %q; want exit 126 and diagnostic", got, stderr.String())
	}
}

func TestPrepareRunWithoutMonitoring(t *testing.T) {
	inv := invocation{jobID: "backup", command: []string{"true"}}
	cfg, err := prepareRun(inv, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.runID.Version() != 7 {
		t.Fatalf("expected UUIDv7, got %q", cfg.runID)
	}
	if !reflect.DeepEqual(cfg.invocation, inv) {
		t.Fatalf("invocation changed: got %#v, want %#v", cfg.invocation, inv)
	}
}

func TestParseArgs(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want invocation
	}{
		{"command", []string{"backup", "--", "true"}, invocation{"backup", []string{"true"}}},
		{"preserves arguments", []string{"backup", "--", "echo", "--help", "a b", ""}, invocation{"backup", []string{"echo", "--help", "a b", ""}}},
		{"no arguments", nil, invocation{}},
		{"no job ID", []string{"--", "true"}, invocation{}},
		{"no separator", []string{"backup", "true", "arg"}, invocation{}},
		{"no command", []string{"backup", "--"}, invocation{}},
		{"empty command", []string{"backup", "--", ""}, invocation{}},
		{"shortest ID", []string{"9", "--", "true"}, invocation{"9", []string{"true"}}},
		{"longest ID", []string{strings.Repeat("a", 61) + "_-", "--", "true"}, invocation{strings.Repeat("a", 61) + "_-", []string{"true"}}},
		{"ID too long", []string{strings.Repeat("a", 64), "--", "true"}, invocation{}},
		{"uppercase ID", []string{"Backup", "--", "true"}, invocation{}},
		{"ID with slash", []string{"backup/daily", "--", "true"}, invocation{}},
		{"ID starts with punctuation", []string{"-backup", "--", "true"}, invocation{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseArgs(tc.args)
			if got.jobID != tc.want.jobID || !reflect.DeepEqual(got.command, tc.want.command) || (err != nil) != (tc.want.jobID == "") {
				t.Fatalf("parseArgs(%q) = %#v, %v; want %#v", tc.args, got, err, tc.want)
			}
		})
	}
}

func TestRun(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	args := []string{"backup", "--", "true"}
	for _, tc := range []struct {
		name           string
		args           []string
		url, token     string
		code           int
		stdout, stderr string
	}{
		{name: "short help", args: []string{"-h"}, stdout: "Usage:"},
		{name: "long help", args: []string{"--help"}, stdout: "Usage:"},
		{name: "invalid ID", args: []string{"Backup", "--", "true"}, code: 2, stderr: "invalid job ID"},
		{name: "missing URL", args: args, token: "test-secret", stderr: "missing environment variables: WOZNIAK_URL"},
		{name: "blank token", args: []string{"backup", "--", "sh", "-c", "read -r line; printf '%s' \"$line\"; exit 3"}, url: "http://localhost", token: " ", code: 3, stdout: "job output", stderr: "missing environment variables: WOZNIAK_TOKEN"},
		{name: "missing both", args: args, stderr: "missing environment variables: WOZNIAK_URL, WOZNIAK_TOKEN"},
		{name: "configured", args: args, url: "http://localhost", token: "test-secret"},
		{name: "command failed", args: []string{"backup", "--", "false"}, url: "http://localhost", token: "test-secret", code: 1},
		{name: "command not found", args: []string{"backup", "--", "/no-such-wozniak-command"}, url: "http://localhost", token: "test-secret", code: 127, stderr: "no-such-wozniak-command"},
		{name: "terminated by signal", args: []string{"backup", "--", "sh", "-c", "kill -TERM $$"}, url: "http://localhost", token: "test-secret", code: 143},
	} {
		t.Run(tc.name, func(t *testing.T) {
			serverURL := tc.url
			if serverURL != "" {
				serverURL = server.URL
			}
			env := map[string]string{"WOZNIAK_URL": serverURL, "WOZNIAK_TOKEN": tc.token}
			var stdout, stderr bytes.Buffer
			if got := run(tc.args, func(key string) string { return env[key] }, strings.NewReader("job output\n"), &stdout, &stderr, defaultEventDelivery()); got != tc.code {
				t.Fatalf("exit code = %d, want %d; stderr = %q", got, tc.code, stderr.String())
			}
			for _, output := range []struct{ got, want string }{
				{stdout.String(), tc.stdout}, {stderr.String(), tc.stderr},
			} {
				if (output.want == "" && output.got != "") || !strings.Contains(output.got, output.want) || strings.Contains(output.got, "test-secret") {
					t.Errorf("output = %q, want %q without token", output.got, output.want)
				}
			}
		})
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

func TestRunWriteErrors(t *testing.T) {
	getenv := func(string) string { return "" }
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"-h"}, 1},
		{[]string{"backup", "--", "sh", "-c", "exit 3"}, 3},
		{nil, 2},
	} {
		if got := run(tc.args, getenv, nil, failingWriter{}, failingWriter{}, defaultEventDelivery()); got != tc.code {
			t.Errorf("run(%q) = %d, want %d", tc.args, got, tc.code)
		}
	}
}

func TestExecuteHidesToken(t *testing.T) {
	t.Setenv("WOZNIAK_TOKEN", "test-secret")
	t.Setenv("WOZNIAK_AGENT_TOKEN", "agent-secret")
	t.Setenv("WOZNIAK_URL", "http://localhost")
	var stdout bytes.Buffer
	execute([]string{"sh", "-c", "printf '%s|%s|%s' \"${WOZNIAK_TOKEN-unset}\" \"${WOZNIAK_AGENT_TOKEN-unset}\" \"$WOZNIAK_URL\""}, nil, &stdout, io.Discard)
	if got := stdout.String(); got != "unset|unset|http://localhost" {
		t.Fatalf("command environment = %q, want both tokens removed and URL kept", got)
	}
}

func TestExecuteForwardsTermination(t *testing.T) {
	ready := filepath.Join(t.TempDir(), "ready")
	results := make(chan commandResult, 1)
	go func() {
		results <- execute([]string{"sh", "-c", "touch \"$0\"; exec sleep 10", ready}, nil, io.Discard, io.Discard)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("command did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-results:
		if result.exitCode != 143 || result.signal != syscall.SIGTERM {
			t.Fatalf("result = %+v, want exit 143 by SIGTERM", result)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("command was not terminated")
	}
}
