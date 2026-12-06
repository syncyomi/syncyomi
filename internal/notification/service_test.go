package notification

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

type fakeNotificationRepo struct {
	listed []domain.Notification
	stored []domain.Notification
}

func (f *fakeNotificationRepo) List(context.Context) ([]domain.Notification, error) {
	return f.listed, nil
}

func (f *fakeNotificationRepo) Find(context.Context, domain.NotificationQueryParams) ([]domain.Notification, int, error) {
	return f.listed, len(f.listed), nil
}

func (f *fakeNotificationRepo) FindByID(context.Context, int) (*domain.Notification, error) {
	return nil, nil
}

func (f *fakeNotificationRepo) Store(_ context.Context, n domain.Notification) (*domain.Notification, error) {
	f.stored = append(f.stored, n)
	return &n, nil
}

func (f *fakeNotificationRepo) Update(_ context.Context, n domain.Notification) (*domain.Notification, error) {
	return &n, nil
}

func (f *fakeNotificationRepo) Delete(context.Context, int) error {
	return nil
}

func newTestService(repo *fakeNotificationRepo) *service {
	return &service{
		log:     zerolog.Nop(),
		repo:    repo,
		senders: []domain.NotificationSender{},
	}
}

func TestService_StoreRejectsInvalidWebhookURL(t *testing.T) {
	repo := &fakeNotificationRepo{}
	s := newTestService(repo)

	_, err := s.Store(context.Background(), domain.Notification{
		Name:    "bad",
		Type:    domain.NotificationTypeWebhook,
		Webhook: "foo",
	})

	if err == nil {
		t.Fatal("Store: got nil error, want a rejected url")
	}
	if len(repo.stored) != 0 {
		t.Errorf("repo.Store calls: got %d, want 0", len(repo.stored))
	}
}

func TestService_TestRejectsInvalidWebhookURL(t *testing.T) {
	s := newTestService(&fakeNotificationRepo{})

	err := s.Test(context.Background(), domain.Notification{
		Type:    domain.NotificationTypeWebhook,
		Webhook: "foo",
	})

	if err == nil || !strings.Contains(err.Error(), "webhook url") {
		t.Fatalf("Test: got %v, want a rejected webhook url", err)
	}
}

func TestService_registerSendersIncludesWebhook(t *testing.T) {
	s := newTestService(&fakeNotificationRepo{listed: []domain.Notification{{
		Name:    "hook",
		Type:    domain.NotificationTypeWebhook,
		Enabled: true,
		Webhook: "https://example.com/hook",
	}}})

	s.registerSenders()

	if len(s.senders) != 1 {
		t.Errorf("senders: got %d, want 1", len(s.senders))
	}
}

func TestService_TestSendsTwoStructuredSamples(t *testing.T) {
	var (
		mu     sync.Mutex
		bodies = map[string]string{}
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read: %v", err)
		}
		var body struct {
			Event string `json:"event"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("decode: %v", err)
		}
		mu.Lock()
		bodies[body.Event] = string(raw)
		mu.Unlock()
	}))
	t.Cleanup(srv.Close)
	s := newTestService(&fakeNotificationRepo{})
	s.opts = Options{Version: "1.8.1", PublicURL: "https://sync.example.com", BaseURL: "/"}

	err := s.Test(t.Context(), domain.Notification{Name: "hook", Type: domain.NotificationTypeWebhook, Webhook: srv.URL})

	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if len(bodies) != 2 {
		t.Fatalf("messages: got %d, want a completed and a failed sync", len(bodies))
	}
	for _, body := range bodies {
		assertSampleBody(t, body)
	}
	assertJSON(t, []byte(withoutTimestamp(t, bodies["SYNC_SUCCESS"])), `{
		"version": 2,
		"event": "SYNC_SUCCESS",
		"subject": "Test: Sync completed",
		"message": "Pixel 9 finished syncing to phone.",
		"protocol": "v2",
		"key": {"name": "phone"},
		"device": {"name": "Pixel 9", "app_name": "TachiyomiSY", "app_version": "1.12.0"},
		"link": "https://sync.example.com/keys"
	}`)
	assertJSON(t, []byte(withoutTimestamp(t, bodies["SYNC_FAILED"])), `{
		"version": 2,
		"event": "SYNC_FAILED",
		"subject": "Test: Sync failed",
		"message": "Pixel 9 could not sync to phone. The reverse proxy could not reach SyncYomi.",
		"protocol": "v2",
		"key": {"name": "phone"},
		"device": {"name": "Pixel 9", "app_name": "TachiyomiSY", "app_version": "1.12.0"},
		"failure": {"cause": "The reverse proxy could not reach SyncYomi.", "detail": "Failed to sync: 502 Bad Gateway"},
		"link": "https://sync.example.com/keys"
	}`)
}

func assertSampleBody(t *testing.T, body string) {
	t.Helper()

	var decoded map[string]any
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	for _, field := range []string{"subject", "message"} {
		text, _ := decoded[field].(string)
		if text == "" || strings.ContainsAny(text, "{}*") {
			t.Errorf("%s %q: want sample text without placeholders or markup", field, text)
		}
	}
	if strings.Contains(strings.Trim(body, "{}"), "{{") || strings.Contains(body, "%!") || strings.Contains(body, "{0}") {
		t.Errorf("body %q holds an unfilled placeholder", body)
	}
}

func withoutTimestamp(t *testing.T, body string) string {
	t.Helper()

	var decoded map[string]any
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	if stamp, _ := decoded["timestamp"].(string); stamp == "" {
		t.Errorf("body %q has no timestamp", body)
	}
	delete(decoded, "timestamp")
	trimmed, err := json.Marshal(decoded)
	if err != nil {
		t.Fatal(err)
	}

	return string(trimmed)
}

func TestService_SendDeliversThePreparedMessage(t *testing.T) {
	received := make(chan []byte, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read: %v", err)
		}
		received <- raw
	}))
	t.Cleanup(srv.Close)
	s := newTestService(&fakeNotificationRepo{listed: []domain.Notification{{
		Name:    "hook",
		Type:    domain.NotificationTypeWebhook,
		Enabled: true,
		Events:  []string{string(domain.NotificationEventSyncFailed)},
		Webhook: srv.URL,
	}}})
	s.opts = Options{Version: "1.8.1", PublicURL: "https://sync.example.com", BaseURL: "/"}
	s.registerSenders()

	s.Send(domain.NotificationEventSyncFailed, domain.NotificationPayload{
		Timestamp: sampleTime(),
		Device:    &domain.NotificationDevice{ID: "dev-1"},
		Key:       &domain.NotificationKey{Name: "phone"},
		Failure:   &domain.NotificationFailure{Detail: "Failed to push sync data"},
	})

	select {
	case body := <-received:
		assertJSON(t, body, `{
			"version": 2,
			"event": "SYNC_FAILED",
			"subject": "Sync failed",
			"message": "A device could not sync to phone. The upload with the older sync method did not go through.",
			"timestamp": "2026-12-07T10:30:00Z",
			"key": {"name": "phone"},
			"device": {"id": "dev-1"},
			"failure": {"cause": "The upload with the older sync method did not go through.", "detail": "Failed to push sync data"},
			"link": "https://sync.example.com/keys"
		}`)
	case <-time.After(5 * time.Second):
		t.Fatal("no notification was delivered")
	}
}
