package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const jobsYAML = `
jobs:
  - id: nightly-backup
    name: Nightly database backup
    start_interval: 24h
    max_duration: 30m
    start_grace: 10m

  - id: demo-slow
    start_interval: 5m
    max_duration: 30s
`

func TestParseJobs(t *testing.T) {
	specs, err := ParseJobs([]byte(jobsYAML))
	if err != nil {
		t.Fatalf("ParseJobs() error = %v", err)
	}
	if len(specs) != 2 {
		t.Fatalf("ParseJobs() returned %d jobs, want 2", len(specs))
	}

	first := specs[0]
	if first.ID != "nightly-backup" {
		t.Errorf("jobs[0].ID = %q", first.ID)
	}
	if first.Name != "Nightly database backup" {
		t.Errorf("jobs[0].Name = %q", first.Name)
	}
	if first.StartInterval != 24*time.Hour {
		t.Errorf("jobs[0].StartInterval = %v", first.StartInterval)
	}
	if first.MaxDuration != 30*time.Minute {
		t.Errorf("jobs[0].MaxDuration = %v", first.MaxDuration)
	}
	if first.StartGrace != 10*time.Minute {
		t.Errorf("jobs[0].StartGrace = %v", first.StartGrace)
	}

	second := specs[1]
	if second.Name != "demo-slow" {
		t.Errorf("jobs[1].Name = %q, want the id", second.Name)
	}
	if second.StartGrace != defaultStartGrace {
		t.Errorf("jobs[1].StartGrace = %v, want %v", second.StartGrace, defaultStartGrace)
	}
	if second.FinishGrace != 0 {
		t.Errorf("jobs[1].FinishGrace = %v, want 0", second.FinishGrace)
	}
}

func TestParseJobsDefaults(t *testing.T) {
	specs, err := ParseJobs([]byte(`
defaults:
  start_grace: 2m
  finish_grace: 30s
jobs:
  - id: inherits
    start_interval: 5m
    max_duration: 1m
  - id: overrides
    start_interval: 5m
    max_duration: 1m
    start_grace: 0s
    finish_grace: 5m
`))
	if err != nil {
		t.Fatalf("ParseJobs() error = %v", err)
	}

	want := [][2]time.Duration{
		{2 * time.Minute, 30 * time.Second},
		{0, 5 * time.Minute},
	}
	for i, spec := range specs {
		got := [2]time.Duration{spec.StartGrace, spec.FinishGrace}
		if got != want[i] {
			t.Errorf("jobs[%d] start_grace, finish_grace = %v, want %v", i, got, want[i])
		}
	}
}

func TestParseJobsErrors(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want string
	}{
		{
			name: "empty file",
			yaml: "",
			want: "empty",
		},
		{
			name: "unknown field",
			yaml: "other: 1\n",
			want: "field",
		},
		{
			name: "empty list",
			yaml: "jobs: []\n",
			want: "empty",
		},
		{
			name: "unknown job field",
			yaml: "jobs:\n  - id: a\n    start_interval: 5m\n    max_duration: 1m\n    schedule: '* * * * *'\n",
			want: "field",
		},
		{
			name: "duplicate id",
			yaml: "jobs:\n  - id: a\n    start_interval: 5m\n    max_duration: 1m\n  - id: a\n    start_interval: 5m\n    max_duration: 1m\n",
			want: "duplicate",
		},
		{
			name: "invalid id",
			yaml: "jobs:\n  - id: Nightly Backup\n    start_interval: 5m\n    max_duration: 1m\n",
			want: "id",
		},
		{
			name: "missing interval",
			yaml: "jobs:\n  - id: a\n    max_duration: 1m\n",
			want: "start_interval",
		},
		{
			name: "sub-second duration",
			yaml: "jobs:\n  - id: a\n    start_interval: 1500ms\n    max_duration: 1m\n",
			want: "whole seconds",
		},
		{
			name: "duration overflows the database column",
			yaml: "jobs:\n  - id: a\n    start_interval: 1193047h\n    max_duration: 1m\n",
			want: "must be at most",
		},
		{
			name: "negative start grace",
			yaml: "jobs:\n  - id: a\n    start_interval: 5m\n    max_duration: 1m\n    start_grace: -1s\n",
			want: "start_grace must not be negative",
		},
		{
			name: "negative finish grace",
			yaml: "jobs:\n  - id: a\n    start_interval: 5m\n    max_duration: 1m\n    finish_grace: -1s\n",
			want: "finish_grace must not be negative",
		},
		{
			name: "negative default grace",
			yaml: "defaults:\n  finish_grace: -30s\njobs:\n  - id: a\n    start_interval: 5m\n    max_duration: 1m\n",
			want: "defaults: finish_grace must not be negative",
		},
		{
			name: "invalid default grace",
			yaml: "defaults:\n  start_grace: soon\njobs:\n  - id: a\n    start_interval: 5m\n    max_duration: 1m\n",
			want: "defaults: invalid start_grace",
		},
		{
			name: "unknown default field",
			yaml: "defaults:\n  max_duration: 1m\njobs:\n  - id: a\n    start_interval: 5m\n    max_duration: 1m\n",
			want: "field max_duration not found",
		},
		{
			name: "second document",
			yaml: "jobs:\n  - id: a\n    start_interval: 5m\n    max_duration: 1m\n---\nhosts:\n  - {name: vm-01, address: 'a:1'}\n",
			want: "single YAML document",
		},
		{
			name: "broken second document",
			yaml: "jobs:\n  - id: a\n    start_interval: 5m\n    max_duration: 1m\n---\n[\n",
			want: "parse yaml",
		},
		{
			name: "zero interval",
			yaml: "jobs:\n  - id: a\n    start_interval: 0s\n    max_duration: 1m\n",
			want: "positive",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseJobs([]byte(tt.yaml))
			if err == nil {
				t.Fatalf("ParseJobs() error = nil, want an error about %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ParseJobs() error = %q, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestLoadFileMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.yaml")

	if _, err := LoadFile(path); err == nil {
		t.Fatal("LoadFile() error = nil for a missing file")
	}
}

func TestLoadFileExample(t *testing.T) {
	path := filepath.Join("..", "..", "config", "jobs.example.yaml")

	file, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile(%q) error = %v", path, err)
	}
	if len(file.Jobs) == 0 {
		t.Fatalf("LoadFile(%q) returned no jobs", path)
	}
}

func TestLoadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.yaml")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	const jobs = "---\njobs:\n  - {id: a, start_interval: 5m, max_duration: 1m}\n"
	write(jobs + "hosts:\n  - {name: vm-01, address: 'a:1'}\n")
	file, err := LoadFile(path)
	if err != nil || len(file.Jobs) != 1 || len(file.Hosts) != 1 {
		t.Fatalf("LoadFile() = %+v, %v", file, err)
	}

	write(jobs + "hosts:\n  - {name: vm-01}\n")
	if _, err := LoadFile(path); err == nil || !strings.Contains(err.Error(), "hosts[0]") || !strings.Contains(err.Error(), path) {
		t.Errorf("LoadFile() error = %v, want the path and the bad host", err)
	}
}
