package config

import (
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

func TestLoadJobsFileMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.yaml")

	if _, err := LoadJobsFile(path); err == nil {
		t.Fatal("LoadJobsFile() error = nil for a missing file")
	}
}

func TestLoadJobsFileExample(t *testing.T) {
	path := filepath.Join("..", "..", "config", "jobs.example.yaml")

	specs, err := LoadJobsFile(path)
	if err != nil {
		t.Fatalf("LoadJobsFile(%q) error = %v", path, err)
	}
	if len(specs) == 0 {
		t.Fatalf("LoadJobsFile(%q) returned no jobs", path)
	}
}
