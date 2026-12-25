package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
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

type JobSpec struct {
	ID            string
	Name          string
	StartInterval time.Duration
	MaxDuration   time.Duration
	StartGrace    time.Duration
	FinishGrace   time.Duration
}

type jobsFile struct {
	Defaults jobDefaults `yaml:"defaults"`
	Jobs     []jobEntry  `yaml:"jobs"`
	Hosts    []hostEntry `yaml:"hosts"`
}

type jobDefaults struct {
	StartGrace  string `yaml:"start_grace"`
	FinishGrace string `yaml:"finish_grace"`
}

type graces struct {
	start  time.Duration
	finish time.Duration
}

type jobEntry struct {
	ID            string `yaml:"id"`
	Name          string `yaml:"name"`
	StartInterval string `yaml:"start_interval"`
	MaxDuration   string `yaml:"max_duration"`
	StartGrace    string `yaml:"start_grace"`
	FinishGrace   string `yaml:"finish_grace"`
}

// File is the content of the jobs file.
type File struct {
	Jobs  []JobSpec
	Hosts []HostSpec
}

// LoadFile reads the file once, so jobs and hosts come from the same version.
func LoadFile(path string) (File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return File{}, fmt.Errorf("read jobs file: %w", err)
	}

	jobs, err := ParseJobs(data)
	if err != nil {
		return File{}, fmt.Errorf("%s: %w", path, err)
	}
	hosts, err := ParseHosts(data)
	if err != nil {
		return File{}, fmt.Errorf("%s: %w", path, err)
	}

	return File{Jobs: jobs, Hosts: hosts}, nil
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
	// Without this check everything after a stray "---" would be ignored.
	if err := decoder.Decode(new(yaml.Node)); err == nil {
		return jobsFile{}, errors.New(`file must contain a single YAML document, remove the extra "---"`)
	} else if !errors.Is(err, io.EOF) {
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

	defaults, err := file.Defaults.graces()
	if err != nil {
		return nil, fmt.Errorf("defaults: %w", err)
	}

	specs := make([]JobSpec, 0, len(file.Jobs))
	seen := make(map[string]struct{}, len(file.Jobs))

	for index, entry := range file.Jobs {
		spec, err := entry.spec(defaults)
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

func (e jobEntry) spec(defaults graces) (JobSpec, error) {
	id := strings.TrimSpace(e.ID)
	if id == "" {
		return JobSpec{}, errors.New("id is required")
	}
	if !ValidJobID(id) {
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

	startGrace, err := parseGrace("start_grace", e.StartGrace, defaults.start)
	if err != nil {
		return JobSpec{}, err
	}

	finishGrace, err := parseGrace("finish_grace", e.FinishGrace, defaults.finish)
	if err != nil {
		return JobSpec{}, err
	}

	return JobSpec{
		ID:            id,
		Name:          name,
		StartInterval: startInterval,
		MaxDuration:   maxDuration,
		StartGrace:    startGrace,
		FinishGrace:   finishGrace,
	}, nil
}

func (d jobDefaults) graces() (graces, error) {
	start, err := parseGrace("start_grace", d.StartGrace, defaultStartGrace)
	if err != nil {
		return graces{}, err
	}

	finish, err := parseGrace("finish_grace", d.FinishGrace, 0)
	if err != nil {
		return graces{}, err
	}

	return graces{start: start, finish: finish}, nil
}

func parseGrace(field, raw string, fallback time.Duration) (time.Duration, error) {
	if strings.TrimSpace(raw) == "" {
		return fallback, nil
	}

	value, err := parseJobDuration(field, raw)
	if err != nil {
		return 0, err
	}
	if value < 0 {
		return 0, fmt.Errorf("%s must not be negative", field)
	}

	return value, nil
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
