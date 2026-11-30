package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	envDatabaseURL  = "WOZNIAK_DATABASE_URL"
	envHTTPPort     = "WOZNIAK_HTTP_PORT"
	envIngestTokens = "WOZNIAK_INGEST_TOKENS"
	envJobsFile     = "WOZNIAK_JOBS_FILE"
)

const (
	defaultHTTPPort = 8080
	defaultJobsFile = "config/jobs.yaml"
)

type Config struct {
	DatabaseURL  string
	HTTPPort     int
	IngestTokens []string
	JobsFile     string
}

func LoadConfig() (Config, error) {
	var problems []error

	databaseURL := strings.TrimSpace(os.Getenv(envDatabaseURL))
	if databaseURL == "" {
		problems = append(problems, fmt.Errorf("%s is required and must not be empty", envDatabaseURL))
	}

	port, err := loadHTTPPort()
	if err != nil {
		problems = append(problems, err)
	}

	tokens, err := loadIngestTokens()
	if err != nil {
		problems = append(problems, err)
	}

	if len(problems) > 0 {
		return Config{}, fmt.Errorf("invalid server configuration: %w", errors.Join(problems...))
	}

	jobsFile := strings.TrimSpace(os.Getenv(envJobsFile))
	if jobsFile == "" {
		jobsFile = defaultJobsFile
	}

	return Config{
		DatabaseURL:  databaseURL,
		HTTPPort:     port,
		IngestTokens: tokens,
		JobsFile:     jobsFile,
	}, nil
}

func loadHTTPPort() (int, error) {
	raw := strings.TrimSpace(os.Getenv(envHTTPPort))
	if raw == "" {
		return defaultHTTPPort, nil
	}

	port, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number, got %q", envHTTPPort, raw)
	}

	if port < 1 || port > 65535 {
		return 0, fmt.Errorf("%s must be between 1 and 65535, got %d", envHTTPPort, port)
	}

	return port, nil
}

func loadIngestTokens() ([]string, error) {
	raw := os.Getenv(envIngestTokens)
	if strings.TrimSpace(raw) == "" {
		return nil, fmt.Errorf("%s is required and must contain at least one token", envIngestTokens)
	}

	var tokens []string
	seen := make(map[string]struct{})

	for _, part := range strings.Split(raw, ",") {
		token := strings.TrimSpace(part)
		if token == "" {
			continue
		}
		if _, duplicate := seen[token]; duplicate {
			continue
		}
		seen[token] = struct{}{}
		tokens = append(tokens, token)
	}

	if len(tokens) == 0 {
		return nil, fmt.Errorf("%s is required and must contain at least one token", envIngestTokens)
	}

	return tokens, nil
}