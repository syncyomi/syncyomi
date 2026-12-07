package notification

import (
	"context"
	"encoding/json"
	"errors"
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
	s := newService(zerolog.Nop(), repo, Options{})
	s.pause = func(context.Context, time.Duration) error { return nil }

	return s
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
		mu       sync.Mutex
		requests int
		bodies   = map[string]string{}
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
		requests++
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
	if requests != 2 || len(bodies) != 2 {
		t.Fatalf("messages: got %d requests for %d events, want one completed and one failed sync", requests, len(bodies))
	}
	for _, body := range bodies {
		assertSampleBody(t, body)
	}
	assertJSON(t, []byte(withoutTimestamp(t, bodies["SYNC_SUCCESS"])), `{
		"version": 2,
		"event": "SYNC_SUCCESS",
		"subject": "Test: Sync completed",
		"message": "Pixel 9 finished syncing to phone in 3.2 s.",
		"protocol": "v2",
		"key": {"name": "phone"},
		"device": {"name": "Pixel 9", "app_name": "TachiyomiSY", "app_version": "1.12.0"},
		"sync": {"kind": "delta", "duration_ms": 3200, "uploaded_items": 15, "sent_items": 0, "changes": `+sampleChangesJSON+`},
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

func TestService_TestPausesOnlyBetweenTheSamples(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	s := newTestService(&fakeNotificationRepo{})
	var pauses []time.Duration
	s.pause = func(_ context.Context, wait time.Duration) error {
		pauses = append(pauses, wait)
		return nil
	}

	err := s.Test(t.Context(), domain.Notification{Name: "hook", Type: domain.NotificationTypeWebhook, Webhook: srv.URL})

	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if len(pauses) != 1 || pauses[0] != time.Second {
		t.Errorf("pauses: got %v, want one second between the two samples and none after the last", pauses)
	}
}

func TestService_TestStopsWhenTheRequestIsCancelled(t *testing.T) {
	limited := make(chan struct{}, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
		limited <- struct{}{}
	}))
	t.Cleanup(srv.Close)
	s := newTestService(&fakeNotificationRepo{})
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)

	go func() {
		result <- s.Test(ctx, domain.Notification{Name: "hook", Type: domain.NotificationTypeWebhook, Webhook: srv.URL})
	}()
	<-limited
	cancel()

	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Test: got %v, want the cancellation", err)
		}
	case <-time.After(promptly):
		t.Fatal("Test kept waiting for the rate limit after the request was cancelled")
	}
}

func rateLimitedService(t *testing.T) (*service, chan struct{}) {
	t.Helper()

	limited := make(chan struct{}, 64)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
		limited <- struct{}{}
	}))
	t.Cleanup(srv.Close)
	s := newTestService(&fakeNotificationRepo{listed: []domain.Notification{{
		Name:    "hook",
		Type:    domain.NotificationTypeWebhook,
		Enabled: true,
		Events:  []string{string(domain.NotificationEventSyncSuccess)},
		Webhook: srv.URL,
	}}})
	s.registerSenders()

	return s, limited
}

func closeWithin(t *testing.T, s *service) {
	t.Helper()

	closed := make(chan struct{})
	go func() {
		s.Close()
		close(closed)
	}()

	select {
	case <-closed:
	case <-time.After(promptly):
		t.Fatal("Close did not return: a send is still running")
	}
}

func TestService_CloseEndsEverySendInProgress(t *testing.T) {
	s, limited := rateLimitedService(t)
	s.Send(domain.NotificationEventSyncSuccess, successPayload())
	<-limited

	closeWithin(t, s)

	select {
	case <-limited:
		t.Error("a send retried after the service was closed")
	default:
	}
}

func TestService_SendsNothingAfterClose(t *testing.T) {
	s, limited := rateLimitedService(t)
	s.Close()

	s.Send(domain.NotificationEventSyncSuccess, successPayload())
	s.Close()

	select {
	case <-limited:
		t.Error("a notification was sent after the service was closed")
	default:
	}
}

func TestService_SendIsSafeWhileTargetsChange(t *testing.T) {
	const sends = 40
	delivered := make(chan struct{}, sends)
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { delivered <- struct{}{} }))
	t.Cleanup(srv.Close)
	target := domain.Notification{
		Name:    "hook",
		Type:    domain.NotificationTypeWebhook,
		Enabled: true,
		Events:  []string{string(domain.NotificationEventSyncSuccess)},
		Webhook: srv.URL,
	}
	s := newTestService(&fakeNotificationRepo{listed: []domain.Notification{target}})
	s.registerSenders()
	var callers sync.WaitGroup

	for range 8 {
		callers.Go(func() {
			for range 5 {
				s.Send(domain.NotificationEventSyncSuccess, successPayload())
			}
		})
		callers.Go(func() {
			if _, err := s.Update(context.Background(), target); err != nil {
				t.Errorf("Update: %v", err)
			}
		})
	}
	callers.Wait()

	for got := range sends {
		select {
		case <-delivered:
		case <-time.After(promptly):
			t.Fatalf("delivered: got %d, want all %d notifications", got, sends)
		}
	}
	closeWithin(t, s)
}

func TestService_TestSendsOnlyTheCompletedSampleQuietly(t *testing.T) {
	var (
		mu    sync.Mutex
		quiet = map[string]any{}
	)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		event, _ := body["event"].(string)
		mu.Lock()
		quiet[event] = body["quiet"]
		mu.Unlock()
	}))
	t.Cleanup(srv.Close)
	s := newTestService(&fakeNotificationRepo{})

	err := s.Test(t.Context(), domain.Notification{Name: "hook", Type: domain.NotificationTypeWebhook, Webhook: srv.URL, QuietRoutine: true})

	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(quiet) != 2 || quiet["SYNC_SUCCESS"] != true || quiet["SYNC_FAILED"] != nil {
		t.Errorf("quiet by sample = %v, want only the completed sync delivered quietly", quiet)
	}
}
