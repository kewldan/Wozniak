package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"github.com/kewldan/Wozniak/internal/monitor"
	"github.com/kewldan/Wozniak/internal/store"
)

const testToken = "123:secret"

// fakeQueue holds one message, like the head of the outbox.
type fakeQueue struct {
	message    store.Notification
	dispatched bool
	finished   bool
	delay      time.Duration
	onBegin    func()
	beginErr   error
	settleErr  error
	peeks      int
}

func (q *fakeQueue) PeekNotification(ctx context.Context) (store.Notification, error) {
	q.peeks++
	if err := ctx.Err(); err != nil {
		return store.Notification{}, err
	}
	if q.dispatched || q.finished {
		return store.Notification{}, store.ErrNoNotification
	}
	return q.message, nil
}

func (q *fakeQueue) BeginNotification(context.Context, int64) (bool, error) {
	q.dispatched = true
	if q.onBegin != nil {
		q.onBegin()
	}
	return q.beginErr == nil, q.beginErr
}

func (q *fakeQueue) FinishNotification(ctx context.Context, _ int64) error {
	if err := errors.Join(ctx.Err(), q.settleErr); err != nil {
		return err
	}
	q.finished = true
	return nil
}

func (q *fakeQueue) RetryNotification(ctx context.Context, _ int64, delay time.Duration, attempts store.NotificationAttempts) error {
	if err := errors.Join(ctx.Err(), q.settleErr); err != nil {
		return err
	}
	q.delay, q.dispatched, q.message.Attempts = delay, false, attempts
	return nil
}

func (q *fakeQueue) PruneNotifications(context.Context, time.Time) error { return nil }

func failedMessage() store.Notification {
	return store.Notification{ID: 1, JobID: "test-job", Status: monitor.Failed}
}

func telegramAnswering(t *testing.T, code int, reply string) (*Telegram, *int) {
	t.Helper()
	requests := new(int)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*requests++
		w.WriteHeader(code)
		_, _ = fmt.Fprint(w, reply)
	}))
	t.Cleanup(server.Close)
	sender := NewTelegram(testToken, "-123")
	sender.endpoint = server.URL + "/bot" + testToken + "/sendMessage"
	return sender, requests
}

func TestDeliverOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		code     int
		reply    string
		before   store.NotificationAttempts
		finished bool
		waiting  bool
		delay    time.Duration
		after    store.NotificationAttempts
		fails    bool
	}{
		{name: "accepted", code: 200, reply: `{"ok":true}`, finished: true},
		{name: "unauthorized", code: 401, reply: `{"ok":false}`, finished: true, fails: true},
		{name: "forbidden", code: 403, reply: `{"ok":false}`, finished: true, fails: true},
		{name: "rate limit", code: 429, reply: `{"ok":false,"parameters":{"retry_after":3}}`, waiting: true, delay: 3 * time.Second},
		{name: "rate limit without a body", code: 429, reply: `<html>`, waiting: true, delay: defaultRetryAfter},
		{name: "server error", code: 502, reply: `{"ok":false}`, waiting: true, delay: 5 * time.Second,
			after: store.NotificationAttempts{Unconfirmed: 1}, fails: true},
		{name: "second server error", code: 502, reply: `<html>`, waiting: true, delay: 10 * time.Second,
			before: store.NotificationAttempts{Unsent: 4, Unconfirmed: 1}, after: store.NotificationAttempts{Unsent: 4, Unconfirmed: 2}, fails: true},
		{name: "last unconfirmed retry", code: 502, reply: `{"ok":false}`,
			before: store.NotificationAttempts{Unconfirmed: 2}, after: store.NotificationAttempts{Unconfirmed: 2}, fails: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sender, _ := telegramAnswering(t, tc.code, tc.reply)
			q := &fakeQueue{message: failedMessage()}
			q.message.Attempts = tc.before
			err := sender.deliver(t.Context(), q)
			if (err != nil) != tc.fails || q.finished != tc.finished || q.delay != tc.delay ||
				q.message.Attempts != tc.after || !q.dispatched != tc.waiting {
				t.Fatalf("deliver() = %v, queue = %+v", err, q)
			}
		})
	}
}

func TestDeliverRequeuesWhatWasNeverSent(t *testing.T) {
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	refused := closed.Addr().String()
	_ = closed.Close()

	for _, address := range []string{refused, "wozniak-no-such-host.invalid"} {
		sender := NewTelegram(testToken, "-123")
		sender.endpoint = "http://" + address + "/bot" + testToken
		q := &fakeQueue{message: failedMessage()}
		for attempt := 1; attempt <= 10; attempt++ {
			err := sender.deliver(t.Context(), q)
			if err == nil || strings.Contains(err.Error(), "secret") {
				t.Fatalf("%s: error = %v, want one without the token", address, err)
			}
			if q.dispatched || q.message.Attempts != (store.NotificationAttempts{Unsent: attempt}) || q.delay != backoff(attempt) {
				t.Fatalf("%s: queue after attempt %d = %+v, want the message waiting", address, attempt, q)
			}
		}
	}
	if backoff(1) != 5*time.Second || backoff(3) != 20*time.Second || backoff(1000) != maxBackoff {
		t.Fatalf("backoff = %s, %s, %s", backoff(1), backoff(3), backoff(1000))
	}
}

func TestDeliverCountsALostAnswerAsUnconfirmed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	defer server.Close()
	sender := NewTelegram(testToken, "-123")
	sender.endpoint = server.URL
	q := &fakeQueue{message: failedMessage()}
	if err := sender.deliver(t.Context(), q); err == nil || q.message.Attempts != (store.NotificationAttempts{Unconfirmed: 1}) {
		t.Fatalf("deliver() = %v, queue = %+v", err, q)
	}
}

func TestDeliverCompletesTheAttemptOnShutdown(t *testing.T) {
	sender, requests := telegramAnswering(t, 200, `{"ok":true}`)
	ctx, cancel := context.WithCancel(t.Context())
	q := &fakeQueue{message: failedMessage(), onBegin: cancel}
	if err := sender.deliver(ctx, q); err != nil || !q.finished || *requests != 1 {
		t.Fatalf("deliver() = %v, queue = %+v, requests = %d", err, q, *requests)
	}

	q = &fakeQueue{message: failedMessage()}
	if err := sender.deliver(ctx, q); err == nil || q.dispatched || *requests != 1 {
		t.Fatalf("a new attempt began after shutdown: %v, %+v", err, q)
	}
}

func TestDeliverRepeatsAnUnrecordedOutcome(t *testing.T) {
	sender, requests := telegramAnswering(t, 429, `{"ok":false,"parameters":{"retry_after":3}}`)
	q := &fakeQueue{message: failedMessage(), settleErr: errors.New("database is down")}
	for range 2 {
		if err := sender.deliver(t.Context(), q); err == nil || !q.dispatched {
			t.Fatalf("deliver() = %v, queue = %+v", err, q)
		}
	}
	q.settleErr = nil
	_ = sender.deliver(t.Context(), q)
	if q.dispatched || *requests != 2 {
		t.Fatalf("queue = %+v after %d requests, want the message back in the queue and sent again", q, *requests)
	}
}

func TestDeliverTakesBackAnUncertainMark(t *testing.T) {
	sender, requests := telegramAnswering(t, 200, `{"ok":true}`)
	q := &fakeQueue{message: failedMessage(), beginErr: errors.New("commit outcome unknown")}
	if err := sender.deliver(t.Context(), q); err == nil || *requests != 0 {
		t.Fatalf("deliver() = %v after %d requests", err, *requests)
	}
	q.beginErr = nil
	if err := sender.deliver(t.Context(), q); err != nil || !q.finished || *requests != 1 {
		t.Fatalf("deliver() = %v, queue = %+v, requests = %d", err, q, *requests)
	}
}

func TestMessageText(t *testing.T) {
	since := time.Date(2026, 12, 25, 13, 0, 5, 0, time.FixedZone("MSK", 3*3600))
	run, code := uuid.MustParse("019aa1f0-7c3e-7d2a-9b1e-3f5c2a8d4e61"), int16(3)
	got := text(store.Notification{
		JobID: "backup", JobName: "Nightly <backup>", Status: monitor.Failed, Since: &since, RunID: &run, ExitCode: &code,
	})
	want := "Wozniak · backup (Nightly <backup>)\nОшибка выполнения задания.\nКод завершения: 3\n" +
		"Время: 2026-12-25 10:00:05 UTC\nЗапуск: " + run.String()
	if got != want {
		t.Errorf("text = %q, want %q", got, want)
	}

	// A message queued by an older version has no details.
	sender := NewTelegram(testToken, "-123")
	body, err := sender.body(store.Notification{JobID: "backup", JobName: "backup", Status: monitor.Succeeded})
	var payload map[string]string
	if err != nil || json.Unmarshal(body, &payload) != nil || payload["chat_id"] != "-123" ||
		payload["text"] != "Wozniak · backup\nЗадание восстановилось: запуск завершился успешно." {
		t.Errorf("body = %s, %v", body, err)
	}
}

func TestRunKeepsGoingAndStops(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)
	synctest.Test(t, func(t *testing.T) {
		q := &fakeQueue{finished: true}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			NewTelegram(testToken, "-123").Run(ctx, q)
		}()
		time.Sleep(5*time.Second + time.Millisecond)
		cancel()
		<-done
		if q.peeks != 5 {
			t.Errorf("peeks = %d, want one a second", q.peeks)
		}
	})
	if logs.Len() != 0 {
		t.Errorf("unexpected log: %s", logs.String())
	}
}
