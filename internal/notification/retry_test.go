package notification

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

func recordPauses(t *testing.T, sender domain.NotificationSender) *[]time.Duration {
	t.Helper()

	pauses := &[]time.Duration{}
	record := func(wait time.Duration) { *pauses = append(*pauses, wait) }

	switch s := sender.(type) {
	case *discordSender:
		s.pause = record
	case *telegramSender:
		s.pause = record
	case *ntfySender:
		s.pause = record
	case *webhookSender:
		s.pause = record
	case *notifiarrSender:
		s.pause = record
	default:
		t.Fatalf("unknown sender %T", sender)
	}

	return pauses
}

func TestSenders_RetryOnceAfterARateLimit(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			srv, requests := answeringServer(t, func(attempt int, w http.ResponseWriter) {
				if attempt == 1 {
					w.Header().Set("Retry-After", "2")
					w.WriteHeader(http.StatusTooManyRequests)
				}
			})
			sender := fx.build(zerolog.Nop(), srv.URL)
			pauses := recordPauses(t, sender)

			err := sender.Send(domain.NotificationEventSyncSuccess, successPayload())

			if err != nil {
				t.Fatalf("Send: got %v, want the retry to deliver", err)
			}
			sent := requests.all()
			if len(sent) != 2 {
				t.Fatalf("requests: got %d, want the first and one retry", len(sent))
			}
			if string(sent[0].body) != string(sent[1].body) || len(sent[1].body) == 0 {
				t.Errorf("retry body: got %q, want the same message as %q", sent[1].body, sent[0].body)
			}
			if len(*pauses) != 1 || (*pauses)[0] != 2*time.Second {
				t.Errorf("pauses: got %v, want one of 2s", *pauses)
			}
		})
	}
}

func TestSenders_GiveUpAfterASecondRateLimit(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			log, logs := capturedLogger(t)
			srv, requests := answeringServer(t, func(_ int, w http.ResponseWriter) {
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusTooManyRequests)
			})
			sender := fx.build(log, srv.URL)
			pauses := recordPauses(t, sender)

			err := sender.Send(domain.NotificationEventSyncSuccess, successPayload())

			if err == nil || !strings.Contains(err.Error(), "429") {
				t.Fatalf("Send: got %v, want an error naming the status 429", err)
			}
			if got := len(requests.all()); got != 2 {
				t.Errorf("requests: got %d, want 2", got)
			}
			if len(*pauses) != 1 {
				t.Errorf("pauses: got %v, want one", *pauses)
			}
			if !strings.Contains(logs.String(), `"level":"warn"`) || !strings.Contains(logs.String(), `"status":429`) {
				t.Errorf("log output does not warn about the status 429:\n%s", logs)
			}
		})
	}
}

func TestSenders_RateLimitWait(t *testing.T) {
	tests := []struct {
		name   string
		header string
		body   string
		want   time.Duration
	}{
		{"seconds in the header", "7", "", 7 * time.Second},
		{"fractional seconds in the header", "0.5", "", 500 * time.Millisecond},
		{"discord's JSON body", "", `{"message": "You are being rate limited.", "retry_after": 1.5, "global": false}`, 1500 * time.Millisecond},
		{"telegram's JSON body", "", `{"ok": false, "error_code": 429, "parameters": {"retry_after": 3}}`, 3 * time.Second},
		{"the header wins over the body", "2", `{"retry_after": 9}`, 2 * time.Second},
		{"a long wait is capped", "600", "", 30 * time.Second},
		{"a long wait in the body is capped", "", `{"retry_after": 86400}`, 30 * time.Second},
		{"no hint", "", "slow down", time.Second},
		{"a negative hint", "-5", "", time.Second},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv, _ := answeringServer(t, func(attempt int, w http.ResponseWriter) {
				if attempt > 1 {
					return
				}
				if tc.header != "" {
					w.Header().Set("Retry-After", tc.header)
				}
				w.WriteHeader(http.StatusTooManyRequests)
				io.WriteString(w, tc.body)
			})
			sender := fixtureNamed(t, "discord").build(zerolog.Nop(), srv.URL)
			pauses := recordPauses(t, sender)

			if err := sender.Send(domain.NotificationEventSyncSuccess, successPayload()); err != nil {
				t.Fatalf("Send: %v", err)
			}

			if len(*pauses) != 1 || (*pauses)[0] != tc.want {
				t.Errorf("pauses: got %v, want one of %v", *pauses, tc.want)
			}
		})
	}
}

func TestSenders_FailedSendIsLoggedAsAWarningWithoutTheMessage(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			log, logs := capturedLogger(t)
			srv := echoingServer(t, http.StatusInternalServerError, "")
			sender := fx.build(log, srv.URL)

			_ = sender.Send(domain.NotificationEventSyncFailed, failurePayload())

			output := logs.String()
			if !strings.Contains(output, `"level":"warn"`) || strings.Contains(output, `"level":"error"`) {
				t.Errorf("log output: want the failed send at warn level:\n%s", output)
			}
			if !strings.Contains(output, `"sender":"`+fx.name+`"`) || !strings.Contains(output, `"status":500`) {
				t.Errorf("log output does not name the service and the status:\n%s", output)
			}
			if strings.Contains(output, "Pixel 9") || strings.Contains(output, "Bad Gateway") {
				t.Errorf("log output holds the message body:\n%s", output)
			}
		})
	}
}
