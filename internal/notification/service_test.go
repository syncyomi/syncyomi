package notification

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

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

func TestService_TestSendsTwoRealisticSamples(t *testing.T) {
	var (
		mu     sync.Mutex
		bodies []map[string]any
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		mu.Lock()
		bodies = append(bodies, body)
		mu.Unlock()
	}))
	t.Cleanup(srv.Close)
	s := newTestService(&fakeNotificationRepo{})

	err := s.Test(t.Context(), domain.Notification{Name: "hook", Type: domain.NotificationTypeWebhook, Webhook: srv.URL})

	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if len(bodies) != 2 {
		t.Fatalf("messages: got %d, want 2", len(bodies))
	}
	events := map[string]bool{}
	for _, body := range bodies {
		subject, _ := body["subject"].(string)
		message, _ := body["message"].(string)
		event, _ := body["event"].(string)
		events[event] = true
		if !strings.HasPrefix(subject, "Test: ") {
			t.Errorf("subject %q: want a Test: prefix", subject)
		}
		if strings.ContainsAny(message, "{}") || !strings.Contains(message, "Pixel 9") {
			t.Errorf("message %q: want sample names and no placeholders", message)
		}
	}
	if !events[string(domain.NotificationEventSyncSuccess)] || !events[string(domain.NotificationEventSyncFailed)] {
		t.Errorf("events: got %v, want a sample success and a sample failure", events)
	}
}
