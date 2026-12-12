package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/apigen"
)

const usage = "Usage: jobrun <job-id> -- <command> [args...]\n" +
	"       jobrun agent\n\n" +
	"Set WOZNIAK_URL and WOZNIAK_TOKEN in the environment to report runs.\n" +
	"The agent answers the server's health polls; it needs WOZNIAK_AGENT_TOKEN\n" +
	"and listens on WOZNIAK_AGENT_LISTEN (default 127.0.0.1:9105).\n" +
	"Exit status 2 indicates incorrect usage.\n"

type invocation struct {
	jobID   string
	command []string
}

var jobIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

func parseArgs(args []string) (invocation, error) {
	if len(args) < 3 || args[1] != "--" || args[2] == "" {
		return invocation{}, fmt.Errorf("expected a job ID and a command separated by --")
	}
	if !jobIDPattern.MatchString(args[0]) {
		return invocation{}, fmt.Errorf("invalid job ID %q: expected [a-z0-9][a-z0-9_-]{0,62}", args[0])
	}
	return invocation{jobID: args[0], command: args[2:]}, nil
}

type runConfig struct {
	invocation
	serverURL string
	token     string
	runID     uuid.UUID
	missing   []string
}

func prepareRun(inv invocation, getenv func(string) string) (runConfig, error) {
	cfg := runConfig{invocation: inv, serverURL: getenv("WOZNIAK_URL"), token: getenv("WOZNIAK_TOKEN")}
	if strings.TrimSpace(cfg.serverURL) == "" {
		cfg.missing = append(cfg.missing, "WOZNIAK_URL")
	}
	if strings.TrimSpace(cfg.token) == "" {
		cfg.missing = append(cfg.missing, "WOZNIAK_TOKEN")
	}
	id, err := uuid.NewV7()
	if err != nil {
		return runConfig{}, fmt.Errorf("generate run ID: %w", err)
	}
	cfg.runID = id
	return cfg, nil
}

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdin, os.Stdout, os.Stderr, defaultEventDelivery()))
}

func run(args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer, delivery eventDelivery) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		if _, err := fmt.Fprint(stdout, usage); err != nil {
			_, _ = fmt.Fprintf(stderr, "jobrun: write help: %v\n", err)
			return 1
		}
		return 0
	}
	if len(args) == 1 && args[0] == "agent" {
		return runAgent(getenv, stderr)
	}
	inv, err := parseArgs(args)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "jobrun: %v\n%s", err, usage)
		return 2
	}
	cfg, err := prepareRun(inv, getenv)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "jobrun: %v\n", err)
		return 1
	}
	delivery = delivery.withEnv(getenv, stderr)
	if len(cfg.missing) > 0 {
		_, _ = fmt.Fprintf(stderr, "jobrun: cannot report run %s for %q: missing environment variables: %s\n",
			cfg.runID, cfg.jobID, strings.Join(cfg.missing, ", "))
		return execute(cfg.command, stdin, stdout, stderr).exitCode
	}

	return runMonitored(cfg, stdin, stdout, stderr, delivery)
}

type commandResult struct {
	exitCode  int
	signal    os.Signal
	duration  time.Duration
	startErr  error
	resources *apigen.ResourceUsage
}

var forwardedSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP}

func execute(command []string, stdin io.Reader, stdout, stderr io.Writer) commandResult {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, forwardedSignals...)
	defer signal.Stop(signals)

	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	cmd.Env = commandEnv(os.Environ())
	started := time.Now()
	if err := cmd.Start(); err != nil {
		_, _ = fmt.Fprintf(stderr, "jobrun: %v\n", err)
		code := 126
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			code = 127
		}
		return commandResult{exitCode: code, duration: time.Since(started), startErr: err}
	}

	sampler := newSampler(cmd.Process.Pid, started)
	defer sampler.close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var err error
	for waiting := true; waiting; {
		select {
		case <-sampler.ticks:
			sampler.sample()
		case sig := <-signals:
			_ = cmd.Process.Signal(sig)
		case err = <-done:
			waiting = false
		}
	}
	duration := time.Since(started)
	resources := sampler.finish(cmd.ProcessState)
	if err == nil {
		return commandResult{exitCode: 0, duration: duration, resources: resources}
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return commandResult{exitCode: 128 + int(status.Signal()), signal: status.Signal(), duration: duration, resources: resources}
		}
		return commandResult{exitCode: exitErr.ExitCode(), duration: duration, resources: resources}
	}
	_, _ = fmt.Fprintf(stderr, "jobrun: %v\n", err)
	return commandResult{exitCode: 1, duration: duration, resources: resources}
}

func commandEnv(environ []string) []string {
	env := make([]string, 0, len(environ))
	for _, kv := range environ {
		if !strings.HasPrefix(kv, "WOZNIAK_TOKEN=") && !strings.HasPrefix(kv, "WOZNIAK_AGENT_TOKEN=") {
			env = append(env, kv)
		}
	}
	return env
}
