package hostcheck

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/kewldan/Wozniak/internal/agentapi"
	"github.com/kewldan/Wozniak/internal/apigen"
)

const (
	DefaultTimeout   = 3 * time.Second
	maxAnswerBytes   = 4 << 10
	maxVersionLength = 64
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

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+"/healthz", nil)
	if err != nil {
		return Result{State: apigen.Unreachable, Error: "invalid address"}
	}
	req.Header.Set("Authorization", "Bearer "+p.token)
	req.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return classify(err, p.timeout)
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
			return classify(ctx.Err(), p.timeout)
		}
		return Result{State: apigen.AgentDown, Error: "agent sent an invalid answer"}
	}
	return Result{State: apigen.Online, Health: agentapi.AgentHealth{
		Host:      *answer.Host,
		Version:   truncate(*answer.Version, maxVersionLength),
		StartedAt: answer.StartedAt,
		AgentTime: answer.AgentTime,
	}}
}

func classify(err error, timeout time.Duration) Result {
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
	default:
		return Result{State: apigen.Unreachable, Error: "network error"}
	}
}

func formatSeconds(d time.Duration) string {
	return fmt.Sprintf("%g s", d.Seconds())
}

func truncate(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	return string([]rune(value)[:limit])
}
