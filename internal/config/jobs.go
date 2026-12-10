package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const (
	defaultStartGrace = time.Minute
	maxJobNameLength  = 200
)

const maxJobDuration = math.MaxInt32 * time.Second

var jobIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

type JobSpec struct {
	ID            string
	Name          string
	StartInterval time.Duration
	MaxDuration   time.Duration
	StartGrace    time.Duration
}

type jobsFile struct {
	Jobs  []jobEntry  `yaml:"jobs"`
	Hosts []hostEntry `yaml:"hosts"`
}

type jobEntry struct {
	ID            string `yaml:"id"`
	Name          string `yaml:"name"`
	StartInterval string `yaml:"start_interval"`
	MaxDuration   string `yaml:"max_duration"`
	StartGrace    string `yaml:"start_grace"`
}

func LoadJobsFile(path string) ([]JobSpec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read jobs file: %w", err)
	}

	specs, err := ParseJobs(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return specs, nil
}

func decodeFile(data []byte) (jobsFile, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	var file jobsFile
	if err := decoder.Decode(&file); err != nil {
		if errors.Is(err, io.EOF) {
			return jobsFile{}, nil
		}
		return jobsFile{}, fmt.Errorf("parse yaml: %w", err)
	}
	return file, nil
}

func ParseJobs(data []byte) ([]JobSpec, error) {
	file, err := decodeFile(data)
	if err != nil {
		return nil, err
	}

	if len(file.Jobs) == 0 {
		return nil, errors.New("jobs list is empty")
	}

	specs := make([]JobSpec, 0, len(file.Jobs))
	seen := make(map[string]struct{}, len(file.Jobs))

	for index, entry := range file.Jobs {
		spec, err := entry.spec()
		if err != nil {
			return nil, fmt.Errorf("jobs[%d]: %w", index, err)
		}
		if _, duplicate := seen[spec.ID]; duplicate {
			return nil, fmt.Errorf("jobs[%d]: duplicate id %q", index, spec.ID)
		}
		seen[spec.ID] = struct{}{}
		specs = append(specs, spec)
	}

	return specs, nil
}

func (e jobEntry) spec() (JobSpec, error) {
	id := strings.TrimSpace(e.ID)
	if id == "" {
		return JobSpec{}, errors.New("id is required")
	}
	if !jobIDPattern.MatchString(id) {
		return JobSpec{}, fmt.Errorf("id %q must match %q", id, jobIDPattern.String())
	}

	name := strings.TrimSpace(e.Name)
	if name == "" {
		name = id
	} else if utf8.RuneCountInString(name) > maxJobNameLength {
		return JobSpec{}, fmt.Errorf("name must be at most %d characters", maxJobNameLength)
	}

	startInterval, err := parseJobDuration("start_interval", e.StartInterval)
	if err != nil {
		return JobSpec{}, err
	}
	if startInterval <= 0 {
		return JobSpec{}, errors.New("start_interval must be positive")
	}

	maxDuration, err := parseJobDuration("max_duration", e.MaxDuration)
	if err != nil {
		return JobSpec{}, err
	}
	if maxDuration <= 0 {
		return JobSpec{}, errors.New("max_duration must be positive")
	}

	startGrace := defaultStartGrace
	if strings.TrimSpace(e.StartGrace) != "" {
		startGrace, err = parseJobDuration("start_grace", e.StartGrace)
		if err != nil {
			return JobSpec{}, err
		}
		if startGrace < 0 {
			return JobSpec{}, errors.New("start_grace must not be negative")
		}
	}

	return JobSpec{
		ID:            id,
		Name:          name,
		StartInterval: startInterval,
		MaxDuration:   maxDuration,
		StartGrace:    startGrace,
	}, nil
}

func parseJobDuration(field, raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("%s is required", field)
	}

	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: %w", field, raw, err)
	}
	if value%time.Second != 0 {
		return 0, fmt.Errorf("%s %q must be whole seconds", field, raw)
	}
	if value > maxJobDuration {
		return 0, fmt.Errorf("%s %q must be at most %s", field, raw, maxJobDuration)
	}

	return value, nil
}
