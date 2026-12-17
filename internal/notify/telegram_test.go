package notify

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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
