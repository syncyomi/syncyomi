package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/config"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/r3labs/sse/v2"
	"github.com/rs/zerolog"
)

const changePasswordPath = "/.well-known/change-password"

func newRoutingTestServerWithBase(baseURL string) Server {
	s := newRoutingTestServer()
	cfg := &domain.Config{BaseURL: baseURL, SessionSecret: "test-secret"}
	s.config = &config.AppConfig{Config: cfg}
	s.cookieStore = newCookieStore(cfg)
	s.log = zerolog.Nop()
	s.sse = sse.New()
	return s
}

func TestServer_ChangePasswordURLRedirectsToSettings(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
		want    string
	}{
		{"root base", "/", "/settings"},
		{"empty base", "", "/settings"},
		{"sub-directory base", "/syncyomi/", "/syncyomi/settings"},
		{"base without trailing slash", "/syncyomi", "/syncyomi/settings"},
		{"base without leading slash", "syncyomi/", "/syncyomi/settings"},
		{"nested base", "/apps/syncyomi/", "/apps/syncyomi/settings"},
		{"base that looks like another host", "//evil.example/", "/evil.example/settings"},
		{"base with a backslash a browser reads as another host", `/\evil.example/`, "/settings"},
	}

	for _, tt := range tests {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			t.Run(tt.name+" "+method, func(t *testing.T) {
				handler := newRoutingTestServerWithBase(tt.baseURL).Handler()
				req := httptest.NewRequest(method, changePasswordPath, nil)
				rec := httptest.NewRecorder()

				handler.ServeHTTP(rec, req)

				if rec.Code != http.StatusFound {
					t.Fatalf("got status %v, want %v", rec.Code, http.StatusFound)
				}
				if got := rec.Header().Get("Location"); got != tt.want {
					t.Errorf("got Location %q, want %q", got, tt.want)
				}
			})
		}
	}
}

func TestServer_ChangePasswordURLNeedsNoSession(t *testing.T) {
	handler := newRoutingTestServer().Handler()
	req := httptest.NewRequest(http.MethodGet, changePasswordPath, nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Errorf("got status %v without a session, want %v", rec.Code, http.StatusFound)
	}
}

func TestServer_ChangePasswordURLIgnoresRequestInput(t *testing.T) {
	handler := newRoutingTestServerWithBase("/syncyomi/").Handler()
	req := httptest.NewRequest(http.MethodGet, changePasswordPath+"?next=https://evil.example/&redirect=//evil.example", nil)
	req.Header.Set("Host", "evil.example")
	req.Header.Set("X-Forwarded-Host", "evil.example")
	req.Header.Set("Referer", "https://evil.example/")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if got, want := rec.Header().Get("Location"), "/syncyomi/settings"; got != want {
		t.Errorf("got Location %q, want %q", got, want)
	}
}

func TestServer_ChangePasswordURLHeadHasNoBody(t *testing.T) {
	handler := newRoutingTestServer().Handler()
	req := httptest.NewRequest(http.MethodHead, changePasswordPath, nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Body.Len() != 0 {
		t.Errorf("got a %d byte body for HEAD, want none", rec.Body.Len())
	}
}

func TestServer_ChangePasswordURLRejectsOtherMethods(t *testing.T) {
	handler := newRoutingTestServer().Handler()

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			req := httptest.NewRequest(method, changePasswordPath, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("got status %v, want %v", rec.Code, http.StatusMethodNotAllowed)
			}
			if got := rec.Header().Get("Location"); got != "" {
				t.Errorf("got Location %q, want none", got)
			}
		})
	}
}
