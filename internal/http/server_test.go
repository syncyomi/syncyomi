package http

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/config"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/r3labs/sse/v2"
	"github.com/rs/zerolog"
)

const routingTestKey = "device-key"

func newRoutingTestServer() Server {
	cfg := &domain.Config{BaseURL: "/", SessionSecret: "test-secret"}
	return Server{
		log:                 zerolog.Nop(),
		sse:                 sse.New(),
		config:              &config.AppConfig{Config: cfg},
		cookieStore:         newCookieStore(cfg),
		authService:         &mockAuthService{stamp: currentStamp},
		apiService:          &mockAPIKeyService{validKey: routingTestKey},
		notificationService: &fakeNotificationService{},
		syncService:         &mockSyncService{},
		networkAddresses:    func() ([]string, error) { return []string{}, nil },
	}
}

func authedSessionCookie(t *testing.T, s Server) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	sess, _ := s.cookieStore.Get(req, sessionName)
	markSessionAuthenticated(sess, currentStamp)
	rec := httptest.NewRecorder()
	if err := sess.Save(req, rec); err != nil {
		t.Fatalf("saving session: %v", err)
	}
	return rec.Header().Get("Set-Cookie")
}

func TestServer_HandlerRejectsAPIKeysOnAdminRoutes(t *testing.T) {
	adminRoutes := []struct{ method, path string }{
		{http.MethodGet, "/api/keys"},
		{http.MethodPost, "/api/keys"},
		{http.MethodDelete, "/api/keys/other-key"},
		{http.MethodGet, "/api/notification"},
		{http.MethodPost, "/api/notification"},
		{http.MethodGet, "/api/config"},
		{http.MethodPatch, "/api/config"},
		{http.MethodGet, "/api/logs/files"},
		{http.MethodGet, "/api/updates/latest"},
		{http.MethodGet, "/api/changelog"},
		{http.MethodGet, "/api/preferences"},
		{http.MethodPut, "/api/preferences"},
		{http.MethodGet, "/api/events?stream=logs"},
		{http.MethodPatch, "/api/sync/admin/other-key/devices/1"},
		{http.MethodGet, "/api/sync/admin/other-key/log"},
	}
	credentials := []struct {
		name  string
		apply func(*http.Request)
	}{
		{"header", func(r *http.Request) { r.Header.Set("X-API-Token", routingTestKey) }},
		{"query", func(r *http.Request) {
			q := r.URL.Query()
			q.Set("apikey", routingTestKey)
			r.URL.RawQuery = q.Encode()
		}},
	}
	handler := newRoutingTestServer().Handler()

	for _, route := range adminRoutes {
		for _, cred := range credentials {
			t.Run(route.method+" "+route.path+" via "+cred.name, func(t *testing.T) {
				req := httptest.NewRequest(route.method, route.path, nil)
				cred.apply(req)
				rec := httptest.NewRecorder()

				handler.ServeHTTP(rec, req)

				if rec.Code != http.StatusUnauthorized {
					t.Errorf("got status %v, want %v", rec.Code, http.StatusUnauthorized)
				}
			})
		}
	}
}

func TestServer_HandlerServesAdminRoutesToSession(t *testing.T) {
	s := newRoutingTestServer()
	handler := s.Handler()
	cookie := authedSessionCookie(t, s)

	for _, path := range []string{"/api/keys", "/api/notification"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Cookie", cookie)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("got status %v, want %v", rec.Code, http.StatusOK)
			}
		})
	}
}

func TestServer_HandlerServesSyncRoutesToAPIKey(t *testing.T) {
	handler := newRoutingTestServer().Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/sync/v2/capabilities", nil)
	req.Header.Set("X-API-Token", routingTestKey)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("got status %v, want %v", rec.Code, http.StatusOK)
	}
}

func TestServer_HandlerFilesASyncUnderAKeySentInTheQuery(t *testing.T) {
	server := newRoutingTestServer()
	syncs := server.syncService.(*mockSyncService)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/sync/v2/capabilities?apikey="+routingTestKey, nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %v, want %v", rec.Code, http.StatusOK)
	}
	if syncs.suggestedPartsKey != routingTestKey {
		t.Errorf("sync filed under key %q, want %q", syncs.suggestedPartsKey, routingTestKey)
	}
}

func TestServer_HandlerRejectsSyncRoutesWithoutAnAPIKey(t *testing.T) {
	server := newRoutingTestServer()
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/sync/content"},
		{http.MethodPut, "/api/sync/content"},
		{http.MethodPost, "/api/sync/event"},
		{http.MethodGet, "/api/sync/v2/capabilities"},
		{http.MethodPost, "/api/sync/v2/merge"},
		{http.MethodPost, "/api/sync/v2/deletions"},
		{http.MethodGet, "/api/sync/v2/snapshot"},
	} {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			req := httptest.NewRequest(route.method, route.path, nil)
			req.Header.Set("Cookie", authedSessionCookie(t, server))
			rec := httptest.NewRecorder()

			server.Handler().ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Errorf("got status %v for a signed-in browser without a key, want %v", rec.Code, http.StatusUnauthorized)
			}
		})
	}
}

type switchableStamp struct {
	*mockAuthService
	mu        sync.Mutex
	stamp     string
	err       error
	blocking  bool
	lookupRan chan struct{}
}

func (s *switchableStamp) CurrentPasswordStamp(ctx context.Context) (string, error) {
	s.mu.Lock()
	blocking, lookupRan := s.blocking, s.lookupRan
	stamp, err := s.stamp, s.err
	s.mu.Unlock()

	if blocking {
		select {
		case lookupRan <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return "", ctx.Err()
	}

	return stamp, err
}

func (s *switchableStamp) set(stamp string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stamp = stamp
}

func (s *switchableStamp) setErr(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

func (s *switchableStamp) blockLookups() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.blocking = true
	s.lookupRan = make(chan struct{}, 1)
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestServer_EventStreamEndsWhenThePasswordChanges(t *testing.T) {
	auth := &switchableStamp{mockAuthService: &mockAuthService{}, stamp: currentStamp}
	s := newRoutingTestServer()
	s.authService = auth
	s.streamRecheckInterval = 10 * time.Millisecond
	s.sse.CreateStream("logs")
	cookie := authedSessionCookie(t, s)
	server := httptest.NewServer(s.Handler())
	t.Cleanup(server.Close)

	req, err := http.NewRequest(http.MethodGet, server.URL+"/api/events?stream=logs", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	ended := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		close(ended)
	}()

	select {
	case <-ended:
		t.Fatal("stream ended while the session was still valid")
	case <-time.After(100 * time.Millisecond):
	}

	auth.set("stamp-after-password-change")

	select {
	case <-ended:
	case <-time.After(2 * time.Second):
		t.Fatal("stream still open after the password changed")
	}
}

const recheckWarning = "could not re-check the session"

type openStream struct {
	server *httptest.Server
	resp   *http.Response
	ended  chan struct{}
}

func openEventStream(t *testing.T, s Server) openStream {
	t.Helper()
	s.sse.CreateStream("logs")
	cookie := authedSessionCookie(t, s)
	server := httptest.NewServer(s.Handler())
	t.Cleanup(server.Close)

	req, err := http.NewRequest(http.MethodGet, server.URL+"/api/events?stream=logs", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })

	ended := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		close(ended)
	}()

	return openStream{server: server, resp: resp, ended: ended}
}

func TestServer_EventStreamSurvivesAFailedSessionRecheck(t *testing.T) {
	auth := &switchableStamp{mockAuthService: &mockAuthService{}, stamp: currentStamp}
	logs := &lockedBuffer{}
	s := newRoutingTestServer()
	s.log = zerolog.New(logs)
	s.authService = auth
	s.streamRecheckInterval = 10 * time.Millisecond
	stream := openEventStream(t, s)

	auth.setErr(errTest)
	deadline := time.After(2 * time.Second)
	for !strings.Contains(logs.String(), recheckWarning) {
		select {
		case <-deadline:
			t.Fatal("no warning was logged for the failed re-check")
		case <-time.After(5 * time.Millisecond):
		}
	}

	select {
	case <-stream.ended:
		t.Fatal("stream ended because of a transient lookup error")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestServer_EventStreamDoesNotWarnWhenTheClientLeavesMidRecheck(t *testing.T) {
	auth := &switchableStamp{mockAuthService: &mockAuthService{}, stamp: currentStamp}
	logs := &lockedBuffer{}
	s := newRoutingTestServer()
	s.log = zerolog.New(logs)
	s.authService = auth
	s.streamRecheckInterval = 10 * time.Millisecond
	stream := openEventStream(t, s)
	auth.blockLookups()
	select {
	case <-auth.lookupRan:
	case <-time.After(2 * time.Second):
		t.Fatal("the session re-check never started")
	}

	stream.resp.Body.Close()
	stream.server.Close()

	if got := logs.String(); strings.Contains(got, recheckWarning) {
		t.Errorf("log output = %q, want no warning for a re-check cancelled by the client leaving", got)
	}
}

func TestServer_HandlerServesPasskeyCapabilitiesWithoutASession(t *testing.T) {
	handler := newRoutingTestServer().Handler()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/auth/capabilities", nil))

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"passkeys":false`) {
		t.Errorf("status = %d, body = %q, want 200 with passkeys false when none are configured", rec.Code, rec.Body.String())
	}
}

func TestServer_HandlerKeepsPasskeyManagementBehindTheSession(t *testing.T) {
	s := newRoutingTestServer()
	s.passkeyService = &mockPasskeyService{enabled: true}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/auth/passkeys", nil)
	req.Header.Set("X-API-Token", routingTestKey)
	s.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("GET /api/auth/passkeys with only an API key = %d, want 401", rec.Code)
	}
}
