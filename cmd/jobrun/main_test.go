package main

import (
	"bytes"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
)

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
		{name: "missing URL", args: args, token: "test-secret", code: 1, stderr: "missing environment variables: WOZNIAK_URL"},
		{name: "blank token", args: args, url: "http://localhost", token: " ", code: 1, stderr: "missing environment variables: WOZNIAK_TOKEN"},
		{name: "missing both", args: args, code: 1, stderr: "missing environment variables: WOZNIAK_URL, WOZNIAK_TOKEN"},
		{name: "prepared", args: args, url: "http://localhost", token: "test-secret", stdout: "prepared job"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := map[string]string{"WOZNIAK_URL": tc.url, "WOZNIAK_TOKEN": tc.token}
			var stdout, stderr bytes.Buffer
			if got := run(tc.args, func(key string) string { return env[key] }, &stdout, &stderr); got != tc.code {
				t.Fatalf("exit code = %d, want %d; stderr = %q", got, tc.code, stderr.String())
			}
			for _, output := range []struct{ got, want string }{
				{stdout.String(), tc.stdout}, {stderr.String(), tc.stderr},
			} {
				if (output.want == "" && output.got != "") || !strings.Contains(output.got, output.want) || strings.Contains(output.got, "test-secret") {
					t.Errorf("output = %q, want %q without token", output.got, output.want)
				}
			}
			if tc.name == "prepared" {
				fields := strings.Fields(stdout.String())
				id, err := uuid.Parse(fields[len(fields)-1])
				if err != nil || id.Version() != 7 {
					t.Errorf("expected UUIDv7 in %q", stdout.String())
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
	getenv := func(string) string { return "configured" }
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"-h"}, 1},
		{[]string{"backup", "--", "true"}, 1},
		{nil, 2},
	} {
		if got := run(tc.args, getenv, failingWriter{}, failingWriter{}); got != tc.code {
			t.Errorf("run(%q) = %d, want %d", tc.args, got, tc.code)
		}
	}
}
