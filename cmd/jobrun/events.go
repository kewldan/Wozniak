package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/kewldan/Wozniak/internal/apigen"
)

type eventDelivery struct {
	client   *http.Client
	attempts int
	backoff  time.Duration
}

func defaultEventDelivery() eventDelivery {
	return eventDelivery{
		client: &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		attempts: 3,
		backoff:  250 * time.Millisecond,
	}
}

func runMonitored(cfg runConfig, stdin io.Reader, stdout, stderr io.Writer, delivery eventDelivery) int {
	delivery.report(cfg, "start", apigen.StartEvent{
		Type:       "start",
		JobId:      cfg.jobID,
		RunId:      cfg.runID,
		OccurredAt: time.Now().UTC(),
	}, stderr)

	result := execute(cfg.command, stdin, stdout, stderr)
	message := fmt.Sprintf("command exited with code %d", result.exitCode)
	if result.startErr != nil {
		message = fmt.Sprintf("could not start command: %.990s", result.startErr.Error())
	}
	delivery.report(cfg, "finish", apigen.FinishEvent{
		Type:       "finish",
		JobId:      cfg.jobID,
		RunId:      cfg.runID,
		OccurredAt: time.Now().UTC(),
		ExitCode:   result.exitCode,
		DurationMs: result.duration.Milliseconds(),
		Message:    &message,
	}, stderr)
	return result.exitCode
}

func (d eventDelivery) report(cfg runConfig, kind string, event any, stderr io.Writer) {
	if err := d.send(cfg, event); err != nil {
		_, _ = fmt.Fprintf(stderr, "jobrun: cannot report %s for %q (run %s): %v\n", kind, cfg.jobID, cfg.runID, err)
	}
}

func (d eventDelivery) send(cfg runConfig, event any) error {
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
	for attempt := 1; ; attempt++ {
		status, err := d.post(req)
		if err == nil {
			switch status {
			case http.StatusOK, http.StatusCreated:
				return nil
			case http.StatusInternalServerError, http.StatusServiceUnavailable:
				err = fmt.Errorf("HTTP %d", status)
			default:
				return fmt.Errorf("HTTP %d", status)
			}
		}
		if attempt >= d.attempts {
			return fmt.Errorf("after %d attempt(s): %w", attempt, err)
		}
		time.Sleep(d.backoff * time.Duration(attempt))
	}
}

func (d eventDelivery) post(req *http.Request) (int, error) {
	// Each attempt owns its body. The transport closes it after sending.
	attempt := req.Clone(req.Context())
	body, err := req.GetBody()
	if err != nil {
		return 0, fmt.Errorf("reopen event body: %w", err)
	}
	attempt.Body = body
	resp, err := d.client.Do(attempt)
	if err != nil {
		return 0, fmt.Errorf("post event: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	// Drain small responses so the next event can reuse the connection.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 16<<10))
	return resp.StatusCode, nil
}
