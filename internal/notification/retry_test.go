package notification

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

func recordPauses(t *testing.T, sender domain.NotificationSender) *[]time.Duration {
	t.Helper()

	pauses := &[]time.Duration{}
	record := func(_ context.Context, wait time.Duration) error {
		*pauses = append(*pauses, wait)
		return nil
	}

	switch s := sender.(type) {
	case *discordSender:
		s.sleep = record
	case *telegramSender:
		s.sleep = record
	case *ntfySender:
		s.sleep = record
	case *webhookSender:
		s.sleep = record
	case *notifiarrSender:
		s.sleep = record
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

			err := sender.Send(t.Context(), successPayload())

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

			err := sender.Send(t.Context(), successPayload())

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
		{"fractional seconds in the header", "2.5", "", 2500 * time.Millisecond},
		{"less than the shortest wait", "0.5", "", time.Second},
		{"a vanishing wait", "1e-10", "", time.Second},
		{"zero", "0", "", time.Second},
		{"a negative hint", "-5", "", time.Second},
		{"not a number", "NaN", "", time.Second},
		{"infinite", "Inf", "", time.Second},
		{"negative infinite", "-Inf", "", time.Second},
		{"a long wait is capped", "600", "", 30 * time.Second},
		{"a huge number is capped", "1e300", "", 30 * time.Second},
		{"a far-future date is capped", "Fri, 31 Dec 2399 23:59:59 GMT", "", 30 * time.Second},
		{"a date in the past", "Mon, 01 Jan 2001 00:00:00 GMT", "", time.Second},
		{"discord's JSON body", "", `{"message": "You are being rate limited.", "retry_after": 1.5, "global": false}`, 1500 * time.Millisecond},
		{"telegram's JSON body", "", `{"ok": false, "error_code": 429, "parameters": {"retry_after": 3}}`, 3 * time.Second},
		{"the header wins over the body", "2", `{"retry_after": 9}`, 2 * time.Second},
		{"an unusable header falls back to the body", "NaN", `{"retry_after": 4}`, 4 * time.Second},
		{"a long wait in the body is capped", "", `{"retry_after": 86400}`, 30 * time.Second},
		{"a huge number in the body is capped", "", `{"retry_after": 1e300}`, 30 * time.Second},
		{"a tiny wait in the body", "", `{"retry_after": 0.001}`, time.Second},
		{"a negative wait in the body", "", `{"retry_after": -3}`, time.Second},
		{"no hint", "", "slow down", time.Second},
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

			if err := sender.Send(t.Context(), successPayload()); err != nil {
				t.Fatalf("Send: %v", err)
			}

			if len(*pauses) != 1 || (*pauses)[0] != tc.want {
				t.Errorf("pauses: got %v, want one of %v", *pauses, tc.want)
			}
		})
	}
}

const promptly = 5 * time.Second

func TestSenders_StopWaitingForARateLimitWhenCancelled(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			limited := make(chan struct{}, 4)
			srv, requests := answeringServer(t, func(_ int, w http.ResponseWriter) {
				w.Header().Set("Retry-After", "30")
				w.WriteHeader(http.StatusTooManyRequests)
				limited <- struct{}{}
			})
			sender := fx.build(zerolog.Nop(), srv.URL)
			ctx, cancel := context.WithCancel(t.Context())
			result := make(chan error, 1)

			go func() { result <- sender.Send(ctx, successPayload()) }()
			<-limited
			cancel()

			select {
			case err := <-result:
				if !errors.Is(err, context.Canceled) {
					t.Errorf("Send: got %v, want the cancellation", err)
				}
			case <-time.After(promptly):
				t.Fatal("Send kept waiting for the rate limit after it was cancelled")
			}
			if got := len(requests.all()); got != 1 {
				t.Errorf("requests: got %d, want no retry after the cancellation", got)
			}
		})
	}
}

func TestSenders_AbandonARequestWhenCancelled(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			arrived := make(chan struct{}, 1)
			release := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				arrived <- struct{}{}
				<-release
			}))
			t.Cleanup(srv.Close)
			t.Cleanup(func() { close(release) })
			log, logs := capturedLogger(t)
			sender := fx.build(log, srv.URL)
			ctx, cancel := context.WithCancel(t.Context())
			result := make(chan error, 1)

			go func() { result <- sender.Send(ctx, successPayload()) }()
			<-arrived
			cancel()

			select {
			case err := <-result:
				if !errors.Is(err, context.Canceled) {
					t.Errorf("Send: got %v, want the cancellation", err)
				}
				assertNoSecrets(t, "returned error", err.Error(), fx.secrets)
				assertNoSecrets(t, "log output", logs.String(), fx.secrets)
			case <-time.After(promptly):
				t.Fatal("Send kept waiting for an answer after it was cancelled")
			}
		})
	}
}

func TestSenders_DoNotRepeatWhatTheReceiverAnswers(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			log, logs := capturedLogger(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
				io.Copy(w, r.Body)
				io.WriteString(w, " "+r.Header.Get("X-Title")+" echoed-by-receiver")
			}))
			t.Cleanup(srv.Close)
			sender := fx.build(log, srv.URL)

			err := sender.Send(t.Context(), failurePayload())

			if err == nil || err.Error() != "bad status: 400" {
				t.Fatalf("Send: got %v, want only the status", err)
			}
			for _, echoed := range []string{"Pixel 9", "Bad Gateway", "phone", "echoed-by-receiver"} {
				if strings.Contains(logs.String(), echoed) {
					t.Errorf("log output repeats %q from the receiver's answer:\n%s", echoed, logs)
				}
			}
			if !strings.Contains(logs.String(), `"status":400`) {
				t.Errorf("log output does not name the status:\n%s", logs)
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

			_ = sender.Send(t.Context(), failurePayload())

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
