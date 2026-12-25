package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/kewldan/Wozniak/internal/apigen"
)

// interruptedBudget limits the finish delivery once a signal asked jobrun to stop.
const interruptedBudget = 5 * time.Second

type eventDelivery struct {
	client       *http.Client
	backoff      time.Duration
	maxBackoff   time.Duration
	startBudget  time.Duration
	finishBudget time.Duration
}

func defaultEventDelivery() eventDelivery {
	return eventDelivery{
		client: &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		backoff:      500 * time.Millisecond,
		maxBackoff:   5 * time.Second,
		startBudget:  10 * time.Second,
		finishBudget: time.Minute,
	}
}

func runMonitored(signals <-chan os.Signal, cfg runConfig, stdin io.Reader, stdout, stderr io.Writer, delivery eventDelivery) int {
	host := hostName()
	interrupt := delivery.reportStart(signals, cfg, apigen.StartEvent{
		Type:       "start",
		JobId:      cfg.jobID,
		RunId:      cfg.runID,
		OccurredAt: time.Now().UTC(),
		Host:       host,
	}, stderr)

	var result commandResult
	if interrupt != nil {
		result = commandResult{exitCode: signalExitCode(interrupt), signal: interrupt, skipped: true}
		delivery.finishBudget = min(delivery.finishBudget, interruptedBudget)
	} else {
		result = execute(signals, cfg.command, stdin, stdout, stderr)
	}
	message := finishMessage(result)
	delivery.reportFinish(signals, cfg, apigen.FinishEvent{
		Type:       "finish",
		JobId:      cfg.jobID,
		RunId:      cfg.runID,
		OccurredAt: time.Now().UTC(),
		Host:       host,
		ExitCode:   result.exitCode,
		DurationMs: result.duration.Milliseconds(),
		Message:    &message,
		Resources:  result.resources,
	}, stderr)
	return result.exitCode
}

// reportStart returns the signal that arrived before the command could start, if any.
func (d eventDelivery) reportStart(signals <-chan os.Signal, cfg runConfig, event apigen.StartEvent, stderr io.Writer) os.Signal {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.report(ctx, nil, cfg, "start", event, d.startBudget, stderr)
	}()
	select {
	case sig := <-signals:
		cancel()
		<-done
		return sig
	case <-done:
	}
	select {
	case sig := <-signals:
		return sig
	default:
		return nil
	}
}

// reportFinish keeps the command's result when a signal arrives: the signal
// only shortens the delivery to one last try within interruptedBudget.
func (d eventDelivery) reportFinish(signals <-chan os.Signal, cfg runConfig, event apigen.FinishEvent, stderr io.Writer) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	hurry := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.report(ctx, hurry, cfg, "finish", event, d.finishBudget, stderr)
	}()
	select {
	case <-signals:
		close(hurry)
		defer time.AfterFunc(interruptedBudget, cancel).Stop()
		<-done
	case <-done:
	}
}

func finishMessage(result commandResult) string {
	switch {
	case result.startErr != nil:
		return fmt.Sprintf("could not start command: %.990s", result.startErr.Error())
	case result.skipped:
		return fmt.Sprintf("command not started: jobrun got signal %d (%s)", result.exitCode-128, result.signal)
	case result.signal != nil:
		return fmt.Sprintf("command killed by signal %d (%s)", result.exitCode-128, result.signal)
	default:
		return fmt.Sprintf("command exited with code %d", result.exitCode)
	}
}

func hostName() *string {
	name, err := os.Hostname()
	if err != nil || name == "" || len(name) > 253 {
		return nil
	}
	return &name
}

func retryable(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusInternalServerError,
		http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

func (d eventDelivery) report(ctx context.Context, hurry <-chan struct{}, cfg runConfig, kind string, event any, budget time.Duration, stderr io.Writer) {
	if err := d.send(ctx, hurry, cfg, event, budget); err != nil {
		_, _ = fmt.Fprintf(stderr, "jobrun: cannot report %s for %q (run %s): %v\n", kind, cfg.jobID, cfg.runID, err)
	}
}

// send retries until the budget runs out. Closing hurry ends the current pause
// and makes the next attempt at once.
func (d eventDelivery) send(ctx context.Context, hurry <-chan struct{}, cfg runConfig, event any, budget time.Duration) error {
	if strings.ContainsFunc(cfg.token, unicode.IsControl) {
		return errors.New("WOZNIAK_TOKEN contains control characters")
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode event: %w", err)
	}
	req, err := apigen.NewPostEventRequestWithBody(strings.TrimRight(cfg.serverURL, "/")+"/", "application/json", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	if (req.URL.Scheme != "http" && req.URL.Scheme != "https") || req.URL.Hostname() == "" || req.URL.User != nil {
		return fmt.Errorf("WOZNIAK_URL must be an HTTP(S) URL without credentials")
	}
	req.Header.Set("Authorization", "Bearer "+cfg.token)
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	req = req.WithContext(ctx)
	deadline, _ := ctx.Deadline()
	wait := d.backoff
	for attempt := 1; ; attempt++ {
		status, detail, err := d.post(req)
		if err == nil {
			if status == http.StatusOK || status == http.StatusCreated {
				return nil
			}
			err = fmt.Errorf("HTTP %d%s", status, detail)
			if !retryable(status) {
				return err
			}
		}
		pause := retryPause(wait)
		if ctx.Err() != nil || pause >= time.Until(deadline) {
			return fmt.Errorf("after %d attempt(s): %w", attempt, err)
		}
		timer := time.NewTimer(pause)
		select {
		case <-timer.C:
			wait = min(wait*2, d.maxBackoff)
		case <-hurry:
			hurry = nil
			wait = d.backoff
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("after %d attempt(s): %w", attempt, err)
		}
		timer.Stop()
	}
}

func (d eventDelivery) post(req *http.Request) (int, string, error) {
	attempt := req.Clone(req.Context())
	body, err := req.GetBody()
	if err != nil {
		return 0, "", fmt.Errorf("reopen event body: %w", err)
	}
	attempt.Body = body
	resp, err := d.client.Do(attempt)
	if err != nil {
		return 0, "", fmt.Errorf("post event: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	return resp.StatusCode, problemDetail(raw), nil
}

func problemDetail(raw []byte) string {
	var problem struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if json.Unmarshal(raw, &problem) != nil || problem.Code == "" {
		return ""
	}
	if problem.Detail == "" {
		return " " + problem.Code
	}
	return fmt.Sprintf(" %s: %.200s", problem.Code, problem.Detail)
}
