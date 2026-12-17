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
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/kewldan/Wozniak/internal/monitor"
	"github.com/kewldan/Wozniak/internal/store"
)

const notificationRetention = 7 * 24 * time.Hour

type Queue interface {
	PeekNotification(context.Context) (store.Notification, error)
	BeginNotification(context.Context, int64) (bool, error)
	FinishNotification(context.Context, int64) error
	RetryNotification(context.Context, int64, time.Duration) error
	PruneNotifications(context.Context, time.Time) error
}

type Telegram struct {
	endpoint string
	chatID   string
	client   *http.Client
}

func NewTelegram(token, chatID string) *Telegram {
	return &Telegram{
		endpoint: "https://api.telegram.org/bot" + token + "/sendMessage",
		chatID:   chatID,
		client: &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
}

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
	if err := queue.PruneNotifications(ctx, now.Add(-notificationRetention)); err != nil && ctx.Err() == nil {
		log.Printf("prune telegram outbox: %v", err)
	}
}

type telegramRejection struct {
	status int
}

func (e telegramRejection) Error() string {
	return fmt.Sprintf("request rejected (HTTP %d)", e.status)
}

func (t *Telegram) deliver(ctx context.Context, queue Queue) error {
	n, err := queue.PeekNotification(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	req, err := t.request(ctx, n)
	if err != nil {
		return err
	}
	started, err := queue.BeginNotification(ctx, n.ID)
	if err != nil || !started {
		return err
	}
	retryAfter, sendErr := t.send(req)
	if retryAfter > 0 {
		return queue.RetryNotification(ctx, n.ID, retryAfter)
	}
	if sendErr != nil {
		var rejected telegramRejection
		if errors.As(sendErr, &rejected) {
			sendErr = errors.Join(sendErr, queue.FinishNotification(ctx, n.ID))
		}
		return fmt.Errorf("job %s (%s): %w", n.JobID, n.Status, sendErr)
	}
	return queue.FinishNotification(ctx, n.ID)
}

func (t *Telegram) request(ctx context.Context, n store.Notification) (*http.Request, error) {
	payload := struct {
		ChatID string `json:"chat_id"`
		Text   string `json:"text"`
	}{t.chatID, "Wozniak · " + n.JobID + "\n" + message[n.Status]}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, errors.New("cannot encode message")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("cannot create request")
	}
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func (t *Telegram) send(req *http.Request) (time.Duration, error) {
	resp, err := t.client.Do(req)
	if err != nil {
		// The HTTP error can contain the bot token in the URL.
		return 0, errors.New("delivery unconfirmed")
	}
	defer func() { _ = resp.Body.Close() }()

	// A definitive client error means Telegram did not send the message.
	if resp.StatusCode >= 400 && resp.StatusCode < 500 &&
		resp.StatusCode != http.StatusRequestTimeout && resp.StatusCode != http.StatusTooManyRequests {
		return 0, telegramRejection{status: resp.StatusCode}
	}

	var result struct {
		OK         bool `json:"ok"`
		Parameters struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&result); err != nil {
		return 0, fmt.Errorf("invalid response (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return time.Duration(max(1, min(86400, result.Parameters.RetryAfter))) * time.Second, nil
	}
	if resp.StatusCode != http.StatusOK || !result.OK {
		return 0, fmt.Errorf("delivery unconfirmed (HTTP %d)", resp.StatusCode)
	}
	return 0, nil
}

var message = map[monitor.Status]string{
	monitor.Failed:        "Ошибка выполнения задания.",
	monitor.FinishOverdue: "Нет подтверждения завершения в срок.",
	monitor.StartOverdue:  "Нет ожидаемого запуска.",
	monitor.Succeeded:     "Задание восстановилось: запуск завершился успешно.",
}
