// Package notify delivers queued alerts to Telegram.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"time"

	"github.com/kewldan/Wozniak/internal/monitor"
	"github.com/kewldan/Wozniak/internal/store"
)

const (
	notificationRetention = 7 * 24 * time.Hour

	queueTimeout = 2 * time.Second
	sendTimeout  = 4 * time.Second

	firstBackoff = 5 * time.Second
	maxBackoff   = 5 * time.Minute
	// A message with an unknown outcome is sent again at most this many times:
	// a duplicate alert is better than a lost one, a stream of them is not.
	maxUnconfirmedRetries = 2
	defaultRetryAfter     = 30 * time.Second
)

// Queue is the durable outbox, see store.Queries.
type Queue interface {
	PeekNotification(context.Context) (store.Notification, error)
	BeginNotification(context.Context, int64) (bool, error)
	FinishNotification(context.Context, int64) error
	RetryNotification(context.Context, int64, time.Duration, store.NotificationAttempts) error
	PruneNotifications(context.Context, time.Time) error
}

type Telegram struct {
	endpoint string
	chatID   string
	client   *http.Client
	// settle is the queue update of the last attempt if the queue refused it.
	settle func(context.Context) error
}

func NewTelegram(token, chatID string) *Telegram {
	return &Telegram{
		endpoint: "https://api.telegram.org/bot" + token + "/sendMessage",
		chatID:   chatID,
		client: &http.Client{Timeout: sendTimeout, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
}

// Run delivers messages one by one until ctx is done. An attempt that has
// begun is completed first, which takes at most two queueTimeouts and one
// sendTimeout.
func (t *Telegram) Run(ctx context.Context, queue Queue) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	cleanup := time.NewTicker(time.Hour)
	defer cleanup.Stop()
	pruneNotifications(ctx, queue, time.Now())

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-cleanup.C:
			pruneNotifications(ctx, queue, now)
		case <-tick.C:
			if err := t.deliver(ctx, queue); err != nil && ctx.Err() == nil {
				log.Printf("telegram notification: %v", err)
			}
		}
	}
}

func pruneNotifications(ctx context.Context, queue Queue, now time.Time) {
	opCtx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	if err := queue.PruneNotifications(opCtx, now.Add(-notificationRetention)); err != nil && ctx.Err() == nil {
		log.Printf("prune telegram outbox: %v", err)
	}
}

func (t *Telegram) deliver(ctx context.Context, queue Queue) error {
	if t.settle != nil {
		if err := withTimeout(ctx, t.settle); err != nil {
			return fmt.Errorf("record the previous attempt: %w", err)
		}
		t.settle = nil
	}

	var n store.Notification
	err := withTimeout(ctx, func(ctx context.Context) (err error) {
		n, err = queue.PeekNotification(ctx)
		return err
	})
	if errors.Is(err, store.ErrNoNotification) {
		return nil
	}
	if err != nil {
		return err
	}
	body, err := t.body(n)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	// From here on a shutdown must not leave the attempt half-recorded.
	ctx = context.WithoutCancel(ctx)
	var started bool
	err = withTimeout(ctx, func(ctx context.Context) (err error) {
		started, err = queue.BeginNotification(ctx, n.ID)
		return err
	})
	if err != nil {
		// The mark may have been committed even so. Nothing was sent, take it back.
		t.settle = func(ctx context.Context) error { return queue.RetryNotification(ctx, n.ID, 0, n.Attempts) }
		return err
	}
	if !started {
		return nil
	}

	result := t.send(ctx, body)
	t.settle = func(ctx context.Context) error { return settle(ctx, queue, n, result) }
	err = withTimeout(ctx, t.settle)
	if err == nil {
		t.settle = nil
	}
	if err = errors.Join(result.err, err); err != nil {
		return fmt.Errorf("job %s (%s): %w", n.JobID, n.Status, err)
	}
	return nil
}

func withTimeout(ctx context.Context, op func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, queueTimeout)
	defer cancel()
	return op(ctx)
}

type outcome int

const (
	delivered   outcome = iota
	rejected            // Telegram refused the message for good.
	limited             // Telegram asked to wait; the message was not sent.
	unsent              // The request certainly did not reach Telegram.
	unconfirmed         // The message may have been delivered.
)

type sendResult struct {
	outcome    outcome
	retryAfter time.Duration
	err        error
}

func settle(ctx context.Context, queue Queue, n store.Notification, result sendResult) error {
	attempts := n.Attempts
	switch result.outcome {
	case limited:
		return queue.RetryNotification(ctx, n.ID, result.retryAfter, attempts)
	case unsent:
		attempts.Unsent++
		return queue.RetryNotification(ctx, n.ID, backoff(attempts.Unsent), attempts)
	case unconfirmed:
		if attempts.Unconfirmed >= maxUnconfirmedRetries {
			return nil // Stays in the outbox as dispatched until it is pruned.
		}
		attempts.Unconfirmed++
		return queue.RetryNotification(ctx, n.ID, backoff(attempts.Unconfirmed), attempts)
	default:
		return queue.FinishNotification(ctx, n.ID)
	}
}

func backoff(attempt int) time.Duration {
	delay := firstBackoff
	for ; attempt > 1 && delay < maxBackoff; attempt-- {
		delay *= 2
	}
	return min(delay, maxBackoff)
}

func (t *Telegram) body(n store.Notification) ([]byte, error) {
	body, err := json.Marshal(struct {
		ChatID string `json:"chat_id"`
		Text   string `json:"text"`
	}{t.chatID, text(n)})
	if err != nil {
		return nil, errors.New("cannot encode message")
	}
	return body, nil
}

func text(n store.Notification) string {
	var b strings.Builder
	b.WriteString("Wozniak · " + n.JobID)
	if n.JobName != "" && n.JobName != n.JobID {
		b.WriteString(" (" + n.JobName + ")")
	}
	b.WriteString("\n" + message[n.Status])
	if n.ExitCode != nil && *n.ExitCode != 0 {
		fmt.Fprintf(&b, "\nКод завершения: %d", *n.ExitCode)
	}
	if n.Since != nil {
		b.WriteString("\nВремя: " + n.Since.UTC().Format("2006-01-02 15:04:05 UTC"))
	}
	if n.RunID != nil {
		b.WriteString("\nЗапуск: " + n.RunID.String())
	}
	return b.String()
}

func (t *Telegram) send(ctx context.Context, body []byte) sendResult {
	// Without a connection not a single byte could be sent.
	var connected atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, bytes.NewReader(body))
	if err != nil {
		return sendResult{outcome: unsent, err: errors.New("cannot create request")}
	}
	req.Header.Set("Content-Type", "application/json")

	// The errors of Do contain the URL and with it the bot token.
	resp, err := t.client.Do(req)
	if err != nil {
		if !connected.Load() {
			return sendResult{outcome: unsent, err: errors.New("cannot connect to Telegram, will retry")}
		}
		return sendResult{outcome: unconfirmed, err: errors.New("delivery unconfirmed")}
	}
	defer func() { _ = resp.Body.Close() }()

	var answer struct {
		OK         bool `json:"ok"`
		Parameters struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&answer)

	switch code := resp.StatusCode; {
	case code == http.StatusTooManyRequests:
		wait := defaultRetryAfter
		if seconds := answer.Parameters.RetryAfter; decodeErr == nil && seconds > 0 {
			wait = time.Duration(min(86400, seconds)) * time.Second
		}
		return sendResult{outcome: limited, retryAfter: wait}
	case code >= 400 && code < 500 && code != http.StatusRequestTimeout:
		return sendResult{outcome: rejected, err: fmt.Errorf("request rejected (HTTP %d)", code)}
	case code == http.StatusOK && decodeErr == nil && answer.OK:
		return sendResult{outcome: delivered}
	default:
		return sendResult{outcome: unconfirmed, err: fmt.Errorf("delivery unconfirmed (HTTP %d)", code)}
	}
}

var message = map[monitor.Status]string{
	monitor.Failed:        "Ошибка выполнения задания.",
	monitor.FinishOverdue: "Нет подтверждения завершения в срок.",
	monitor.StartOverdue:  "Нет ожидаемого запуска.",
	monitor.Succeeded:     "Задание восстановилось: запуск завершился успешно.",
}
