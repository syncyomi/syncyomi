package notification

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

type senderFixture struct {
	name             string
	notificationName string
	secrets          []string
	build            func(log zerolog.Logger, serverURL string) domain.NotificationSender
}

func senderFixtures() []senderFixture {
	events := []string{string(domain.NotificationEventSyncSuccess)}

	return []senderFixture{
		{
			name:             "telegram",
			notificationName: "tg",
			secrets:          []string{"123456:ABCtelegramSecretToken"},
			build: func(log zerolog.Logger, serverURL string) domain.NotificationSender {
				sender := NewTelegramSender(log, domain.Notification{
					Name:    "tg",
					Type:    domain.NotificationTypeTelegram,
					Enabled: true,
					Events:  events,
					Token:   "123456:ABCtelegramSecretToken",
					Channel: "4242",
				}).(*telegramSender)
				sender.baseURL = serverURL

				return sender
			},
		},
		{
			name:             "discord",
			notificationName: "dc",
			secrets:          []string{"discordSecretToken_xyz-123", "1122334455667788"},
			build: func(log zerolog.Logger, serverURL string) domain.NotificationSender {
				return NewDiscordSender(log, domain.Notification{
					Name:    "dc",
					Type:    domain.NotificationTypeDiscord,
					Enabled: true,
					Events:  events,
					Webhook: serverURL + "/api/webhooks/1122334455667788/discordSecretToken_xyz-123",
				}, "1.8.1")
			},
		},
		{
			name:             "webhook",
			notificationName: "hook",
			secrets:          []string{"private-hook-path-9f3a", "querySecretValue", "bearerSecretToken"},
			build: func(log zerolog.Logger, serverURL string) domain.NotificationSender {
				return NewWebhookSender(log, domain.Notification{
					Name:    "hook",
					Type:    domain.NotificationTypeWebhook,
					Enabled: true,
					Events:  events,
					Webhook: serverURL + "/private-hook-path-9f3a?key=querySecretValue",
					Token:   "bearerSecretToken",
				})
			},
		},
		{
			name:             "ntfy",
			notificationName: "ntfy",
			secrets:          []string{"my-private-topic-77", "ntfy-secret-sub"},
			build: func(log zerolog.Logger, serverURL string) domain.NotificationSender {
				return NewNtfySender(log, domain.Notification{
					Name:    "ntfy",
					Type:    domain.NotificationTypeNtfy,
					Enabled: true,
					Events:  events,
					Webhook: serverURL + "/ntfy-secret-sub/my-private-topic-77",
				})
			},
		},
		{
			name:             "notifiarr",
			notificationName: "nf",
			secrets:          []string{"notifiarrApiKey-0123456789"},
			build: func(log zerolog.Logger, serverURL string) domain.NotificationSender {
				sender := NewNotifiarrSender(log, domain.Notification{
					Name:    "nf",
					Type:    domain.NotificationTypeNotifiarr,
					Enabled: true,
					Events:  events,
					APIKey:  "notifiarrApiKey-0123456789",
				}).(*notifiarrSender)
				sender.baseURL = serverURL + "/api/v1/notification/syncyomi"

				return sender
			},
		},
	}
}

func capturedLogger(t *testing.T) (zerolog.Logger, *bytes.Buffer) {
	t.Helper()

	previous := zerolog.GlobalLevel()
	zerolog.SetGlobalLevel(zerolog.TraceLevel)
	t.Cleanup(func() { zerolog.SetGlobalLevel(previous) })

	buf := &bytes.Buffer{}

	return zerolog.New(buf).Level(zerolog.TraceLevel), buf
}

func echoingServer(t *testing.T, status int, extra string) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		fmt.Fprintf(w, "denied %s key=%s auth=%s %s", r.URL.RequestURI(), r.Header.Get("X-Api-Key"), r.Header.Get("Authorization"), extra)
	}))
	t.Cleanup(srv.Close)

	return srv
}

func closedServerURL(t *testing.T) string {
	t.Helper()

	srv := httptest.NewServer(http.NotFoundHandler())
	addr := srv.URL
	srv.Close()

	return addr
}

func testPayload() domain.NotificationPayload {
	return domain.NotificationPayload{
		Title:   "Sync completed",
		Summary: "Pixel 9 finished syncing to phone.",
		Event:   domain.NotificationEventSyncSuccess,
	}
}

func assertNoSecrets(t *testing.T, what, text string, secrets []string) {
	t.Helper()

	for _, secret := range secrets {
		if strings.Contains(text, secret) {
			t.Errorf("%s leaks %q:\n%s", what, secret, text)
		}
	}
}

func TestSenders_BadStatusDoesNotLeakSecrets(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			log, logs := capturedLogger(t)
			srv := echoingServer(t, http.StatusInternalServerError, "")
			sender := fx.build(log, srv.URL)

			err := sender.Send(domain.NotificationEventSyncSuccess, testPayload())

			if err == nil {
				t.Fatal("Send: got nil error, want a bad status error")
			}
			assertNoSecrets(t, "returned error", err.Error(), fx.secrets)
			assertNoSecrets(t, "log output", logs.String(), fx.secrets)
			if !strings.Contains(err.Error(), "500") {
				t.Errorf("returned error %q does not name the status 500", err)
			}
			if !strings.Contains(logs.String(), "500") {
				t.Errorf("log output does not name the status 500:\n%s", logs)
			}
		})
	}
}

func TestSenders_ConnectionErrorDoesNotLeakSecrets(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			log, logs := capturedLogger(t)
			base := closedServerURL(t)
			sender := fx.build(log, base)

			err := sender.Send(domain.NotificationEventSyncSuccess, testPayload())

			if err == nil {
				t.Fatal("Send: got nil error, want a connection error")
			}
			assertNoSecrets(t, "returned error", err.Error(), fx.secrets)
			assertNoSecrets(t, "log output", logs.String(), fx.secrets)
			if !strings.Contains(err.Error(), "connection refused") {
				t.Errorf("returned error %q does not name the network cause", err)
			}
			if !strings.Contains(logs.String(), "connection refused") {
				t.Errorf("log output does not name the network cause:\n%s", logs)
			}
			if strings.Contains(err.Error(), "&{") || strings.Contains(logs.String(), "map[") {
				t.Errorf("request object was formatted into the output:\n%s\n%s", err, logs)
			}
		})
	}
}

func TestSenders_ConnectionErrorKeepsHostForDebugging(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			log, logs := capturedLogger(t)
			base := closedServerURL(t)
			host := strings.TrimPrefix(base, "http://")
			sender := fx.build(log, base)

			err := sender.Send(domain.NotificationEventSyncSuccess, testPayload())

			if err == nil {
				t.Fatal("Send: got nil error, want a connection error")
			}
			if !strings.Contains(err.Error(), host) {
				t.Errorf("returned error %q does not name host %q", err, host)
			}
			if !strings.Contains(logs.String(), host) {
				t.Errorf("log output does not name host %q:\n%s", host, logs)
			}
		})
	}
}

func TestSenders_ResponseBodyIsBounded(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			log, logs := capturedLogger(t)
			srv := echoingServer(t, http.StatusBadGateway, strings.Repeat("x", 1<<20))
			sender := fx.build(log, srv.URL)

			err := sender.Send(domain.NotificationEventSyncSuccess, testPayload())

			if err == nil {
				t.Fatal("Send: got nil error, want a bad status error")
			}
			if len(err.Error()) > 600 {
				t.Errorf("returned error is %d bytes, want a bounded summary", len(err.Error()))
			}
			if logs.Len() > 4096 {
				t.Errorf("log output is %d bytes, want a bounded summary", logs.Len())
			}
		})
	}
}

func TestSenders_SuccessfulDeliveryDoesNotLogSecrets(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			log, logs := capturedLogger(t)
			srv := echoingServer(t, http.StatusOK, "")
			sender := fx.build(log, srv.URL)

			err := sender.Send(domain.NotificationEventSyncSuccess, testPayload())

			if err != nil {
				t.Fatalf("Send: unexpected error %v", err)
			}
			assertNoSecrets(t, "log output", logs.String(), fx.secrets)
		})
	}
}

func TestSenders_InvalidAddressDoesNotQuoteItsParseError(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			log, logs := capturedLogger(t)
			sender := fx.build(log, "http://127.0.0.1:secretport")

			err := sender.Send(domain.NotificationEventSyncSuccess, testPayload())

			if err == nil {
				t.Fatal("Send: got nil error, want an invalid address error")
			}
			assertNoSecrets(t, "returned error", err.Error(), []string{"secretport"})
			assertNoSecrets(t, "log output", logs.String(), []string{"secretport"})
			if !strings.Contains(err.Error(), "not a valid URL") {
				t.Errorf("returned error %q does not say the address is not a valid URL", err)
			}
		})
	}
}

func TestSenders_MalformedRedirectDoesNotLeakSecrets(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			log, logs := capturedLogger(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", "http://redirect.invalid/%zz"+r.URL.RequestURI()+"?k="+r.Header.Get("X-Api-Key")+"&a="+r.Header.Get("Authorization"))
				w.WriteHeader(http.StatusFound)
			}))
			t.Cleanup(srv.Close)
			sender := fx.build(log, srv.URL)

			err := sender.Send(domain.NotificationEventSyncSuccess, testPayload())

			if err == nil {
				t.Fatal("Send: got nil error, want a redirect error")
			}
			assertNoSecrets(t, "returned error", err.Error(), fx.secrets)
			assertNoSecrets(t, "log output", logs.String(), fx.secrets)
			if !strings.Contains(err.Error(), "Location") {
				t.Errorf("returned error %q does not name the redirect problem", err)
			}
		})
	}
}

func TestSenders_ResponseSummaryDropsControlCharacters(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			log, logs := capturedLogger(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusBadGateway)
				io.WriteString(w, "bad\x1b[31m\x00\x07 gateway\r\nnext\tline")
			}))
			t.Cleanup(srv.Close)
			sender := fx.build(log, srv.URL)

			err := sender.Send(domain.NotificationEventSyncSuccess, testPayload())

			if err == nil {
				t.Fatal("Send: got nil error, want a bad status error")
			}
			for _, r := range err.Error() {
				if unicode.IsControl(r) {
					t.Fatalf("returned error %q holds control character %U", err, r)
				}
			}
			if strings.Contains(logs.String(), `\u001b`) || strings.Contains(logs.String(), `\u0000`) {
				t.Errorf("log output holds escaped control characters:\n%s", logs)
			}
			if !strings.Contains(err.Error(), "gateway next line") {
				t.Errorf("returned error %q lost the readable text", err)
			}
		})
	}
}

func TestTelegramSender_ScrubsTheSecretPartOfTheToken(t *testing.T) {
	log, logs := capturedLogger(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, "unauthorized ABCtelegramSecretToken")
	}))
	t.Cleanup(srv.Close)
	sender := senderFixtures()[0].build(log, srv.URL)

	err := sender.Send(domain.NotificationEventSyncSuccess, testPayload())

	if err == nil {
		t.Fatal("Send: got nil error, want a bad status error")
	}
	assertNoSecrets(t, "returned error", err.Error(), []string{"ABCtelegramSecretToken"})
	assertNoSecrets(t, "log output", logs.String(), []string{"ABCtelegramSecretToken"})
}

func TestSenders_ResponseSummaryKeepsCommonPathWords(t *testing.T) {
	log, _ := capturedLogger(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, "invalid webhooks request for api caller")
	}))
	t.Cleanup(srv.Close)
	sender := senderFixtures()[1].build(log, srv.URL)

	err := sender.Send(domain.NotificationEventSyncSuccess, testPayload())

	if err == nil || !strings.Contains(err.Error(), "invalid webhooks request for api caller") {
		t.Fatalf("Send: got %v, want the response text kept", err)
	}
}

func TestWebhookSender_ReusesTheConnectionAfterALargeErrorBody(t *testing.T) {
	log, _ := capturedLogger(t)
	var connections atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, strings.Repeat("x", 20000))
	}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	srv.Start()
	t.Cleanup(srv.Close)
	sender := senderFixtures()[2].build(log, srv.URL)

	for range 2 {
		if err := sender.Send(domain.NotificationEventSyncSuccess, testPayload()); err == nil {
			t.Fatal("Send: got nil error, want a bad status error")
		}
	}

	if got := connections.Load(); got != 1 {
		t.Errorf("connections: got %d, want 1 reused connection", got)
	}
}

func TestSenders_LogNotificationNameAndSender(t *testing.T) {
	for _, fx := range senderFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			log, logs := capturedLogger(t)
			srv := echoingServer(t, http.StatusInternalServerError, "")
			sender := fx.build(log, srv.URL)

			_ = sender.Send(domain.NotificationEventSyncSuccess, testPayload())

			if !strings.Contains(logs.String(), `"sender":"`+fx.name+`"`) {
				t.Errorf("log output does not name the sender %q:\n%s", fx.name, logs)
			}
			if !strings.Contains(logs.String(), `"name":"`+fx.notificationName+`"`) {
				t.Errorf("log output does not carry the notification name %q:\n%s", fx.notificationName, logs)
			}
		})
	}
}

func TestServiceTest_ReturnedErrorDoesNotLeakSecrets(t *testing.T) {
	const secret = "service-test-secret-path"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "denied "+r.URL.Path)
	}))
	t.Cleanup(srv.Close)
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	target.Path = "/" + secret
	s := newTestService(&fakeNotificationRepo{})
	started := time.Now()

	err = s.Test(t.Context(), domain.Notification{
		Name:    "hook",
		Type:    domain.NotificationTypeWebhook,
		Webhook: target.String(),
	})

	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Errorf("Test took %v, want the pause between events to be injectable", elapsed)
	}
	if err == nil {
		t.Fatal("Test: got nil error, want a bad status error")
	}
	assertNoSecrets(t, "returned error", err.Error(), []string{secret})
}
