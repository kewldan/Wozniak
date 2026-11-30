package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const defaultJobTimeout = time.Hour

type JobSpec struct {
	Name     string
	Schedule string
	Timeout  time.Duration
}

type jobsFile struct {
	Jobs []jobEntry `yaml:"jobs"`
}

type jobEntry struct {
	Name     string `yaml:"name"`
	Schedule string `yaml:"schedule"`
	Timeout  string `yaml:"timeout"`
}

func LoadJobsFile(path string) ([]JobSpec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read jobs configuration %s: %w", path, err)
	}

	specs, err := ParseJobs(data)
	if err != nil {
		return nil, fmt.Errorf("parse jobs configuration %s: %w", path, err)
	}

	return specs, nil
}

func ParseJobs(data []byte) ([]JobSpec, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	var file jobsFile
	if err := decoder.Decode(&file); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, fmt.Errorf("decode YAML: %w", err)
	}

	specs := make([]JobSpec, 0, len(file.Jobs))
	seen := make(map[string]struct{}, len(file.Jobs))

	for i, entry := range file.Jobs {
		name := strings.TrimSpace(entry.Name)
		if name == "" {
			return nil, fmt.Errorf("jobs[%d]: name is required", i)
		}
		if _, duplicate := seen[name]; duplicate {
			return nil, fmt.Errorf("jobs[%d]: duplicate job name %q", i, name)
		}
		seen[name] = struct{}{}

		schedule := strings.TrimSpace(entry.Schedule)
		if schedule == "" {
			return nil, fmt.Errorf("job %q: schedule is required", name)
		}

		timeout := defaultJobTimeout
		if raw := strings.TrimSpace(entry.Timeout); raw != "" {
			parsed, err := time.ParseDuration(raw)
			if err != nil {
				return nil, fmt.Errorf("job %q: invalid timeout %q: %w", name, raw, err)
			}
			if parsed <= 0 {
				return nil, fmt.Errorf("job %q: timeout must be positive", name)
			}
			timeout = parsed
		}

		specs = append(specs, JobSpec{Name: name, Schedule: schedule, Timeout: timeout})
	}

	return specs, nil
}