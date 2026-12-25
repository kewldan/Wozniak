package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	envDatabaseURL   = "WOZNIAK_DATABASE_URL"
	envToken         = "WOZNIAK_TOKEN"
	envListenAddr    = "WOZNIAK_LISTEN_ADDR"
	envJobsFile      = "WOZNIAK_JOBS_FILE"
	envAgentToken    = "WOZNIAK_AGENT_TOKEN"
	envTelegramToken = "WOZNIAK_TELEGRAM_BOT_TOKEN"
	envTelegramChat  = "WOZNIAK_TELEGRAM_CHAT_ID"
	envAgentPoll     = "WOZNIAK_AGENT_POLL_INTERVAL"
)

const (
	defaultListenAddr = ":8080"
	defaultJobsFile   = "/etc/wozniak/jobs.yaml"
	minTokenLength    = 32
	placeholderPrefix = "change-me"
	defaultAgentPoll  = 15 * time.Second
	minAgentPoll      = time.Second
	maxAgentPoll      = 10 * time.Minute
)

type Config struct {
	DatabaseURL   string
	Token         string
	ListenAddr    string
	JobsFile      string
	AgentToken    string
	AgentPoll     time.Duration
	TelegramToken string
	TelegramChat  string
}

var telegramTokenPattern = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)

func LoadConfig() (Config, error) {
	var problems []error

	databaseURL := strings.TrimSpace(os.Getenv(envDatabaseURL))
	if databaseURL == "" {
		problems = append(problems, fmt.Errorf("%s is required", envDatabaseURL))
	}

	token := os.Getenv(envToken)
	if token == "" {
		problems = append(problems, fmt.Errorf("%s is required", envToken))
	} else if err := checkToken(envToken, token); err != nil {
		problems = append(problems, err)
	}

	listenAddr, err := loadListenAddr()
	if err != nil {
		problems = append(problems, err)
	}

	agentToken := os.Getenv(envAgentToken)
	if agentToken != "" {
		if err := checkToken(envAgentToken, agentToken); err != nil {
			problems = append(problems, err)
		}
	}

	agentPoll, err := loadAgentPoll()
	if err != nil {
		problems = append(problems, err)
	}

	telegramToken := strings.TrimSpace(os.Getenv(envTelegramToken))
	telegramChat := strings.TrimSpace(os.Getenv(envTelegramChat))
	if (telegramToken == "") != (telegramChat == "") {
		problems = append(problems, fmt.Errorf("set both %s and %s", envTelegramToken, envTelegramChat))
	}
	if telegramToken != "" && !telegramTokenPattern.MatchString(telegramToken) {
		problems = append(problems, fmt.Errorf("%s is not a valid bot token", envTelegramToken))
	}

	if len(problems) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(problems...))
	}

	jobsFile := strings.TrimSpace(os.Getenv(envJobsFile))
	if jobsFile == "" {
		jobsFile = defaultJobsFile
	}

	return Config{
		DatabaseURL:   databaseURL,
		Token:         token,
		ListenAddr:    listenAddr,
		JobsFile:      jobsFile,
		AgentToken:    agentToken,
		AgentPoll:     agentPoll,
		TelegramToken: telegramToken,
		TelegramChat:  telegramChat,
	}, nil
}

// checkToken never puts the value into the error. Whitespace is rejected
// because HTTP drops it around a header value, so such a token never matches.
func checkToken(name, token string) error {
	if strings.ContainsFunc(token, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return fmt.Errorf("%s must not contain spaces or control characters", name)
	}
	if strings.HasPrefix(strings.ToLower(token), placeholderPrefix) {
		return fmt.Errorf("%s still has the example value, generate one with: openssl rand -hex 32", name)
	}
	if len(token) < minTokenLength {
		return fmt.Errorf("%s must be at least %d characters, got %d", name, minTokenLength, len(token))
	}
	return nil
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
