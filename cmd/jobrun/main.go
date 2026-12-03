// Command jobrun wraps a job command, reports its start and finish to the
// server and exits with the command's own exit code.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
)

const usage = "Usage: jobrun <job-id> -- <command> [args...]\n\n" +
	"Set WOZNIAK_URL and WOZNIAK_TOKEN in the environment.\n" +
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
	// Keep the executable and its arguments as separate strings after "--".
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
	// Read the settings the wrapper will use to send events to the server.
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
	// Skip the program name and use run's result as the process exit code.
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
	inv, err := parseArgs(args)
	if err != nil {
		// A failed diagnostic must not replace the usage exit code.
		_, _ = fmt.Fprintf(stderr, "jobrun: %v\n%s", err, usage)
		return 2
	}
	cfg, err := prepareRun(inv, getenv)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "jobrun: %v\n", err)
		return 1
	}
	// Missing monitoring configuration must not prevent the job from running.
	if len(cfg.missing) > 0 {
		_, _ = fmt.Fprintf(stderr, "jobrun: cannot report run %s for %q: missing environment variables: %s\n",
			cfg.runID, cfg.jobID, strings.Join(cfg.missing, ", "))
		return execute(cfg.command, stdin, stdout, stderr).exitCode
	}

	return runMonitored(cfg, stdin, stdout, stderr, delivery)
}

type commandResult struct {
	exitCode int
	duration time.Duration
	startErr error
}

func execute(command []string, stdin io.Reader, stdout, stderr io.Writer) commandResult {
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	// Keep monitoring and diagnostic time outside the process measurement.
	started := time.Now()
	err := cmd.Run()
	duration := time.Since(started)
	if err == nil {
		return commandResult{exitCode: 0, duration: duration}
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return commandResult{exitCode: 128 + int(status.Signal()), duration: duration}
		}
		return commandResult{exitCode: exitErr.ExitCode(), duration: duration}
	}
	_, _ = fmt.Fprintf(stderr, "jobrun: %v\n", err)
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return commandResult{exitCode: 127, duration: duration, startErr: err}
	}
	return commandResult{exitCode: 126, duration: duration, startErr: err}
}
