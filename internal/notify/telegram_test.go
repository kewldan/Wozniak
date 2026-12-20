package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/kewldan/Wozniak/internal/monitor"
	"github.com/kewldan/Wozniak/internal/store"
)

func TestTelegramSend(t *testing.T) {
	for _, tc := range []struct {
		name  string
		code  int
		reply string
		retry time.Duration
		fails bool
	}{
		{"accepted", 200, `{"ok":true}`, 0, false},
		{"rate limit", 429, `{"ok":false,"parameters":{"retry_after":3}}`, 3 * time.Second, false},
		{"rejected", 400, `{"ok":false}`, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload map[string]string
				err := json.NewDecoder(r.Body).Decode(&payload)
				if r.Method != http.MethodPost || r.URL.Path != "/bot123:test/sendMessage" || err != nil ||
					payload["chat_id"] != "-123" || !strings.Contains(payload["text"], "test-job") ||
					!strings.Contains(payload["text"], "восстановилось") {
					t.Errorf("unexpected Telegram request: %s %s %+v, %v", r.Method, r.URL.Path, payload, err)
				}
				w.WriteHeader(tc.code)
				_, _ = fmt.Fprint(w, tc.reply)
			}))
			defer server.Close()
			sender := NewTelegram("123:test", "-123")
			sender.endpoint = server.URL + "/bot123:test/sendMessage"
			req, err := sender.request(t.Context(), store.Notification{JobID: "test-job", Status: monitor.Succeeded})
			if err != nil {
				t.Fatal(err)
			}
			retry, err := sender.send(req)
			if retry != tc.retry || (err != nil) != tc.fails {
				t.Fatalf("send returned %s, %v", retry, err)
			}
		})
	}
}

type notificationQueueStub struct {
	storeNotification store.Notification
	dispatched        bool
	finished          bool
	retry             time.Duration
}

func (q *notificationQueueStub) PeekNotification(context.Context) (store.Notification, error) {
	if q.dispatched || q.finished {
		return store.Notification{}, pgx.ErrNoRows
	}
	return q.storeNotification, nil
}

func (q *notificationQueueStub) BeginNotification(context.Context, int64) (bool, error) {
	q.dispatched = true
	return true, nil
}

func (q *notificationQueueStub) FinishNotification(context.Context, int64) error {
	q.finished = true
	return nil
}

func (q *notificationQueueStub) RetryNotification(_ context.Context, _ int64, delay time.Duration) error {
	q.retry = delay
	q.dispatched = false
	return nil
}

func (q *notificationQueueStub) PruneNotifications(context.Context, time.Time) error { return nil }

func TestTelegramDeliveryFinalization(t *testing.T) {
	for _, tc := range []struct {
		name     string
		code     int
		reply    string
		finished bool
		retry    time.Duration
	}{
		{"unauthorized", http.StatusUnauthorized, `{"ok":false}`, true, 0},
		{"forbidden", http.StatusForbidden, `{"ok":false}`, true, 0},
		{"unconfirmed", http.StatusBadGateway, `{"ok":false}`, false, 0},
		{"rate limit", http.StatusTooManyRequests, `{"ok":false,"parameters":{"retry_after":3}}`, false, 3 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.code)
				_, _ = fmt.Fprint(w, tc.reply)
			}))
			defer server.Close()
			q := &notificationQueueStub{storeNotification: store.Notification{
				ID: 1, JobID: "test-job", Status: monitor.Failed,
			}}
			sender := NewTelegram("123:test", "-123")
			sender.endpoint = server.URL
			err := sender.deliver(t.Context(), q)
			if (err != nil) != (tc.retry == 0) || q.finished != tc.finished ||
				q.retry != tc.retry || q.dispatched != (tc.retry == 0) {
				t.Fatalf("delivery error = %v, queue = %+v", err, q)
			}
		})
	}
}
