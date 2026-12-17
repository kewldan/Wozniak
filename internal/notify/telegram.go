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

type Queue interface {
	TakeNotification(context.Context) (store.Notification, error)
	RetryNotification(context.Context, store.Notification, time.Duration) error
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
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if err := t.deliver(ctx, queue); err != nil && ctx.Err() == nil {
				log.Printf("telegram notification: %v", err)
			}
		}
	}
}

func (t *Telegram) deliver(ctx context.Context, queue Queue) error {
	n, err := queue.TakeNotification(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	retryAfter, err := t.send(ctx, n)
	if retryAfter > 0 {
		return queue.RetryNotification(ctx, n, retryAfter)
	}
	if err != nil {
		return fmt.Errorf("job %s (%s): %w", n.JobID, n.Status, err)
	}
	return nil
}

func (t *Telegram) send(ctx context.Context, n store.Notification) (time.Duration, error) {
	payload := struct {
		ChatID string `json:"chat_id"`
		Text   string `json:"text"`
	}{t.chatID, "Wozniak · " + n.JobID + "\n" + message[n.Status]}
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, errors.New("cannot encode message")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, errors.New("cannot create request")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.client.Do(req)
	if err != nil {
		// The HTTP error can contain the bot token in the URL.
		return 0, errors.New("delivery unconfirmed")
	}
	defer func() { _ = resp.Body.Close() }()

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
		return 0, fmt.Errorf("request rejected (HTTP %d)", resp.StatusCode)
	}
	return 0, nil
}

var message = map[monitor.Status]string{
	monitor.Failed:        "Ошибка выполнения задания.",
	monitor.FinishOverdue: "Нет подтверждения завершения в срок.",
	monitor.StartOverdue:  "Нет ожидаемого запуска.",
	monitor.Succeeded:     "Задание восстановилось: запуск завершился успешно.",
}
