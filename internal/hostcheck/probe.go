package hostcheck

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kewldan/Wozniak/internal/agentapi"
	"github.com/kewldan/Wozniak/internal/apigen"
	"github.com/kewldan/Wozniak/internal/hostmetrics"
)

const (
	DefaultTimeout   = 3 * time.Second
	maxAnswerBytes   = 4 << 10
	maxVersionLength = 64
	maxMetricsBytes  = 128 << 10
)

type Prober struct {
	client  *http.Client
	token   string
	timeout time.Duration
}

func NewProber(token string, timeout time.Duration) *Prober {
	return &Prober{
		client: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
			Transport: &http.Transport{
				Proxy:               nil,
				DialContext:         (&net.Dialer{Timeout: timeout}).DialContext,
				MaxIdleConnsPerHost: 1,
				IdleConnTimeout:     time.Minute,
			},
		},
		token:   token,
		timeout: timeout,
	}
}

func (p *Prober) Probe(ctx context.Context, address string) Result {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	// An error on an open connection still means that the machine answered.
	var connected atomic.Bool
	traced := httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
	})
	req, err := http.NewRequestWithContext(traced, http.MethodGet, "http://"+address+"/healthz", nil)
	if err != nil {
		return Result{State: apigen.Unreachable, Error: "invalid address"}
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return classify(err, p.timeout, connected.Load())
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return Result{State: apigen.AgentDown, Error: "agent rejected the token"}
	case resp.StatusCode != http.StatusOK:
		return Result{State: apigen.AgentDown, Error: fmt.Sprintf("agent answered HTTP %d", resp.StatusCode)}
	}

	var answer struct {
		Host      *string   `json:"host"`
		Version   *string   `json:"version"`
		StartedAt time.Time `json:"started_at"`
		AgentTime time.Time `json:"agent_time"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, maxAnswerBytes)).Decode(&answer)
	if err != nil || answer.Host == nil || answer.Version == nil || answer.StartedAt.IsZero() || answer.AgentTime.IsZero() {
		if ctx.Err() != nil {
			return classify(ctx.Err(), p.timeout, true)
		}
		return Result{State: apigen.AgentDown, Error: "agent sent an invalid answer"}
	}
	return Result{State: apigen.Online, Samples: p.scrapeMetrics(ctx, address), Health: agentapi.AgentHealth{
		Host:      *answer.Host,
		Version:   cleanVersion(*answer.Version),
		StartedAt: answer.StartedAt,
		AgentTime: answer.AgentTime,
	}}
}

// Older agents and temporarily unavailable metrics still have a valid health state.
func (p *Prober) scrapeMetrics(ctx context.Context, address string) []hostmetrics.Sample {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+"/metrics", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Accept", "text/plain; version=0.0.4")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxMetricsBytes+1))
	if err != nil || len(body) > maxMetricsBytes {
		return nil
	}
	samples, err := hostmetrics.Parse(bytes.NewReader(body))
	if err != nil {
		return nil
	}
	return samples
}

func classify(err error, timeout time.Duration, connected bool) Result {
	var dnsErr *net.DNSError
	var netErr net.Error
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		return Result{State: apigen.AgentDown, Error: "connection refused"}
	case errors.Is(err, syscall.ECONNRESET):
		return Result{State: apigen.AgentDown, Error: "connection reset"}
	case errors.As(err, &dnsErr):
		return Result{State: apigen.Unreachable, Error: "name not resolved"}
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return Result{State: apigen.Unreachable, Error: "no route to host"}
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return Result{State: apigen.Unreachable, Error: fmt.Sprintf("no answer within %s", formatSeconds(timeout))}
	case connected && (errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)):
		return Result{State: apigen.AgentDown, Error: "connection closed without an answer"}
	case connected:
		return Result{State: apigen.AgentDown, Error: "agent sent an invalid answer"}
	default:
		return Result{State: apigen.Unreachable, Error: "network error"}
	}
}

func formatSeconds(d time.Duration) string {
	return fmt.Sprintf("%g s", d.Seconds())
}

// cleanVersion makes the value storable: PostgreSQL text rejects NUL.
func cleanVersion(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
	if utf8.RuneCountInString(value) <= maxVersionLength {
		return value
	}
	return string([]rune(value)[:maxVersionLength])
}
