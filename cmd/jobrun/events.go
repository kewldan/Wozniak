package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/kewldan/Wozniak/internal/apigen"
)

type eventDelivery struct {
	client       *http.Client
	attempts     int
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
		attempts:     10,
		backoff:      500 * time.Millisecond,
		maxBackoff:   5 * time.Second,
		startBudget:  10 * time.Second,
		finishBudget: time.Minute,
	}
}

func runMonitored(cfg runConfig, stdin io.Reader, stdout, stderr io.Writer, delivery eventDelivery) int {
	host := hostName()
	delivery.report(cfg, "start", apigen.StartEvent{
		Type:       "start",
		JobId:      cfg.jobID,
		RunId:      cfg.runID,
		OccurredAt: time.Now().UTC(),
		Host:       host,
	}, delivery.startBudget, stderr)

	result := execute(cfg.command, stdin, stdout, stderr)
	message := finishMessage(result)
	delivery.report(cfg, "finish", apigen.FinishEvent{
		Type:       "finish",
		JobId:      cfg.jobID,
		RunId:      cfg.runID,
		OccurredAt: time.Now().UTC(),
		Host:       host,
		ExitCode:   result.exitCode,
		DurationMs: result.duration.Milliseconds(),
		Message:    &message,
		Resources:  result.resources,
	}, delivery.finishBudget, stderr)
	return result.exitCode
}

func finishMessage(result commandResult) string {
	switch {
	case result.startErr != nil:
		return fmt.Sprintf("could not start command: %.990s", result.startErr.Error())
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

func (d eventDelivery) report(cfg runConfig, kind string, event any, budget time.Duration, stderr io.Writer) {
	if err := d.send(cfg, event, budget); err != nil {
		_, _ = fmt.Fprintf(stderr, "jobrun: cannot report %s for %q (run %s): %v\n", kind, cfg.jobID, cfg.runID, err)
	}
}

func (d eventDelivery) send(cfg runConfig, event any, budget time.Duration) error {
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
	ctx, cancel := context.WithTimeout(req.Context(), budget)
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
		if attempt >= d.attempts || pause >= time.Until(deadline) {
			return fmt.Errorf("after %d attempt(s): %w", attempt, err)
		}
		time.Sleep(pause)
		wait = min(wait*2, d.maxBackoff)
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
