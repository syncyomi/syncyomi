package notification

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

type senderFixture struct {
	name    string
	secrets []string
	build   func(log zerolog.Logger, serverURL string) domain.NotificationSender
}

func senderFixtures() []senderFixture {
	events := []string{string(domain.NotificationEventSyncSuccess)}

	return []senderFixture{
		{
			name:    "telegram",
			secrets: []string{"123456:ABCtelegramSecretToken"},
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
			name:    "discord",
			secrets: []string{"discordSecretToken_xyz-123", "1122334455667788"},
			build: func(log zerolog.Logger, serverURL string) domain.NotificationSender {
				return NewDiscordSender(log, domain.Notification{
					Name:    "dc",
					Type:    domain.NotificationTypeDiscord,
					Enabled: true,
					Events:  events,
					Webhook: serverURL + "/api/webhooks/1122334455667788/discordSecretToken_xyz-123",
				})
			},
		},
		{
			name:    "webhook",
			secrets: []string{"private-hook-path-9f3a", "querySecretValue", "bearerSecretToken"},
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
			name:    "ntfy",
			secrets: []string{"my-private-topic-77", "ntfy-secret-sub"},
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
			name:    "notifiarr",
			secrets: []string{"notifiarrApiKey-0123456789"},
			build: func(log zerolog.Logger, serverURL string) domain.NotificationSender {
				sender := NewNotifiarrSender(log, domain.Notification{
					Name:    "nf",
					Type:    domain.NotificationTypeNotifiarr,
					Enabled: true,
					Events:  events,
					APIKey:  "notifiarrApiKey-0123456789",
				}).(*notifiarrSender)
				sender.baseUrl = serverURL + "/api/v1/notification/syncyomi"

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
		Subject: "Sync Completed Successfully!",
		Message: "Sync Completed",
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

func TestSenders_InvalidURLDoesNotLeakSecrets(t *testing.T) {
	const secret = "invalid-url-secret-77"
	raw := "http://exa mple.com/" + secret

	for _, typ := range []domain.NotificationType{domain.NotificationTypeDiscord, domain.NotificationTypeNtfy, domain.NotificationTypeWebhook} {
		t.Run(string(typ), func(t *testing.T) {
			log, logs := capturedLogger(t)
			settings := domain.Notification{Name: "bad", Type: typ, Enabled: true, Webhook: raw}
			var sender domain.NotificationSender
			switch typ {
			case domain.NotificationTypeDiscord:
				sender = NewDiscordSender(log, settings)
			case domain.NotificationTypeNtfy:
				sender = NewNtfySender(log, settings)
			default:
				sender = NewWebhookSender(log, settings)
			}

			err := sender.Send(domain.NotificationEventSyncSuccess, testPayload())

			if err == nil {
				t.Fatal("Send: got nil error, want an invalid url error")
			}
			assertNoSecrets(t, "returned error", err.Error(), []string{secret})
			assertNoSecrets(t, "log output", logs.String(), []string{secret})
		})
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
			if !strings.Contains(logs.String(), `"name":"`) {
				t.Errorf("log output does not carry the notification name:\n%s", logs)
			}
		})
	}
}

func TestServiceTest_ReturnedErrorDoesNotLeakSecrets(t *testing.T) {
	t.Parallel()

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

	err = s.Test(t.Context(), domain.Notification{
		Name:    "hook",
		Type:    domain.NotificationTypeWebhook,
		Webhook: target.String(),
	})

	if err == nil {
		t.Fatal("Test: got nil error, want a bad status error")
	}
	assertNoSecrets(t, "returned error", err.Error(), []string{secret})
}
