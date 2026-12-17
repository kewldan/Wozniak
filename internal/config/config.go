package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	envDatabaseURL = "WOZNIAK_DATABASE_URL"
	envToken       = "WOZNIAK_TOKEN"
	envListenAddr  = "WOZNIAK_LISTEN_ADDR"
	envJobsFile    = "WOZNIAK_JOBS_FILE"
	envAgentToken  = "WOZNIAK_AGENT_TOKEN"
	envAgentPoll   = "WOZNIAK_AGENT_POLL_INTERVAL"
)

const (
	defaultListenAddr = ":8080"
	defaultJobsFile   = "/etc/wozniak/jobs.yaml"
	minTokenLength    = 32
	defaultAgentPoll  = 15 * time.Second
	minAgentPoll      = time.Second
	maxAgentPoll      = 10 * time.Minute
)

type Config struct {
	DatabaseURL string
	Token       string
	ListenAddr  string
	JobsFile    string
	AgentToken  string
	AgentPoll   time.Duration
}

func LoadConfig() (Config, error) {
	var problems []error

	databaseURL := strings.TrimSpace(os.Getenv(envDatabaseURL))
	if databaseURL == "" {
		problems = append(problems, fmt.Errorf("%s is required", envDatabaseURL))
	}

	token := os.Getenv(envToken)
	switch {
	case token == "":
		problems = append(problems, fmt.Errorf("%s is required", envToken))
	case len(token) < minTokenLength:
		problems = append(problems, fmt.Errorf(
			"%s must be at least %d characters, got %d",
			envToken, minTokenLength, len(token),
		))
	}

	listenAddr, err := loadListenAddr()
	if err != nil {
		problems = append(problems, err)
	}

	agentToken := os.Getenv(envAgentToken)
	if agentToken != "" && len(agentToken) < minTokenLength {
		problems = append(problems, fmt.Errorf(
			"%s must be at least %d characters, got %d",
			envAgentToken, minTokenLength, len(agentToken),
		))
	}

	agentPoll, err := loadAgentPoll()
	if err != nil {
		problems = append(problems, err)
	}

	if len(problems) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(problems...))
	}

	jobsFile := strings.TrimSpace(os.Getenv(envJobsFile))
	if jobsFile == "" {
		jobsFile = defaultJobsFile
	}

	return Config{
		DatabaseURL: databaseURL,
		Token:       token,
		ListenAddr:  listenAddr,
		JobsFile:    jobsFile,
		AgentToken:  agentToken,
		AgentPoll:   agentPoll,
	}, nil
}

func loadAgentPoll() (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(envAgentPoll))
	if raw == "" {
		return defaultAgentPoll, nil
	}

	value, err := time.ParseDuration(raw)
	if err != nil || value < minAgentPoll || value > maxAgentPoll {
		return 0, fmt.Errorf("%s must be a duration from %s to %s, got %q", envAgentPoll, minAgentPoll, maxAgentPoll, raw)
	}

	return value, nil
}

func loadListenAddr() (string, error) {
	raw := strings.TrimSpace(os.Getenv(envListenAddr))
	if raw == "" {
		return defaultListenAddr, nil
	}

	_, port, err := net.SplitHostPort(raw)
	if err != nil {
		return "", fmt.Errorf(
			"%s must be an address like %q, got %q",
			envListenAddr, defaultListenAddr, raw,
		)
	}

	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return "", fmt.Errorf("%s must use a port between 1 and 65535, got %q", envListenAddr, raw)
	}

	return raw, nil
}
