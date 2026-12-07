package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

type fakeAppearanceService struct {
	stored  domain.Appearance
	updates int
	err     error
}

func (f *fakeAppearanceService) Appearance(context.Context) (domain.Appearance, error) {
	return f.stored, f.err
}

func (f *fakeAppearanceService) UpdateAppearance(_ context.Context, update domain.AppearanceUpdate) (domain.Appearance, error) {
	if f.err != nil {
		return domain.Appearance{}, f.err
	}
	f.updates++
	if update.ColorTheme != nil {
		f.stored.ColorTheme = *update.ColorTheme
	}
	if update.Mode != nil {
		f.stored.Mode = *update.Mode
	}
	return f.stored, nil
}

func preferencesRequest(t *testing.T, s Server, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/preferences", strings.NewReader(body))
	req.Header.Set("Cookie", authedSessionCookie(t, s))
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func newPreferencesTestServer(stored domain.Appearance) (Server, *fakeAppearanceService) {
	fake := &fakeAppearanceService{stored: stored}
	s := newRoutingTestServer()
	s.appearanceService = fake
	return s, fake
}

func decodeAppearance(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding %q: %v", rec.Body.String(), err)
	}
	return body
}

func TestPreferences_GetAnswersTheStoredAppearance(t *testing.T) {
	s, _ := newPreferencesTestServer(domain.Appearance{ColorTheme: "sakura", Mode: "dark"})

	rec := preferencesRequest(t, s, http.MethodGet, "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("content type: got %q", got)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"color_theme":"sakura","mode":"dark"}` {
		t.Errorf("body: got %s", got)
	}
}

func TestPreferences_GetAnswersEmptyStringsForAFreshAccount(t *testing.T) {
	s, _ := newPreferencesTestServer(domain.Appearance{})

	rec := preferencesRequest(t, s, http.MethodGet, "")

	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != `{"color_theme":"","mode":""}` {
		t.Errorf("got %d %s, want 200 with both fields as empty strings", rec.Code, got)
	}
}

func TestPreferences_PutSavesTheFieldsThatArePresent(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"both fields", `{"color_theme":"nord","mode":"light"}`, `{"color_theme":"nord","mode":"light"}`},
		{"the theme alone", `{"color_theme":"nord"}`, `{"color_theme":"nord","mode":"dark"}`},
		{"the mode alone", `{"mode":"system"}`, `{"color_theme":"sakura","mode":"system"}`},
		{"a null field counts as absent", `{"color_theme":null,"mode":"system"}`, `{"color_theme":"sakura","mode":"system"}`},
		{"unknown fields are ignored", `{"mode":"light","font":"serif"}`, `{"color_theme":"sakura","mode":"light"}`},
		{"a theme of 32 characters", `{"color_theme":"abcdefghijklmnopqrstuvwxyz012345"}`, `{"color_theme":"abcdefghijklmnopqrstuvwxyz012345","mode":"dark"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, fake := newPreferencesTestServer(domain.Appearance{ColorTheme: "sakura", Mode: "dark"})

			rec := preferencesRequest(t, s, http.MethodPut, tt.body)

			if rec.Code != http.StatusOK {
				t.Fatalf("status: got %d (%s), want %d", rec.Code, rec.Body.String(), http.StatusOK)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tt.want {
				t.Errorf("body: got %s, want %s", got, tt.want)
			}
			if fake.updates != 1 {
				t.Errorf("saves: got %d, want 1", fake.updates)
			}
		})
	}
}

func TestPreferences_PutRejectsWhatItCannotSaveAndSavesNothing(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"a body with neither field", `{}`},
		{"a body with only unknown fields", `{"font":"serif"}`},
		{"a null body", `null`},
		{"an empty body", ``},
		{"malformed JSON", `{"mode":`},
		{"a body that is not an object", `["dark"]`},
		{"text after the object", `{"mode":"dark"} {"mode":"light"}`},
		{"a theme with an uppercase letter", `{"color_theme":"Sakura"}`},
		{"an empty theme", `{"color_theme":""}`},
		{"a theme with a space", `{"color_theme":"two words"}`},
		{"a theme of 33 characters", `{"color_theme":"abcdefghijklmnopqrstuvwxyz0123456"}`},
		{"a theme that is not a string", `{"color_theme":7}`},
		{"an unknown mode", `{"mode":"sepia"}`},
		{"an empty mode", `{"mode":""}`},
		{"a bad mode next to a good theme", `{"color_theme":"nord","mode":"sepia"}`},
		{"a body over 1 KiB", `{"mode":"dark","padding":"` + strings.Repeat("a", 1024) + `"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, fake := newPreferencesTestServer(domain.Appearance{ColorTheme: "sakura", Mode: "dark"})

			rec := preferencesRequest(t, s, http.MethodPut, tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status: got %d, want %d", rec.Code, http.StatusBadRequest)
			}
			body := decodeAppearance(t, rec)
			if message, _ := body["message"].(string); message == "" || body["status"] != float64(http.StatusBadRequest) {
				t.Errorf("error body: got %s, want a message and status 400", rec.Body.String())
			}
			if fake.updates != 0 || fake.stored != (domain.Appearance{ColorTheme: "sakura", Mode: "dark"}) {
				t.Errorf("saved %d times, stored %+v, want nothing saved", fake.updates, fake.stored)
			}
		})
	}
}

func TestPreferences_PutAcceptsABodyOfExactlyOneKiB(t *testing.T) {
	prefix := `{"mode":"dark","padding":"`
	body := prefix + strings.Repeat("a", 1024-len(prefix)-2) + `"}`
	if len(body) != 1024 {
		t.Fatalf("test body is %d bytes, want 1024", len(body))
	}
	s, _ := newPreferencesTestServer(domain.Appearance{})

	rec := preferencesRequest(t, s, http.MethodPut, body)

	if rec.Code != http.StatusOK {
		t.Errorf("status: got %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestPreferences_RequireASession(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			s, fake := newPreferencesTestServer(domain.Appearance{ColorTheme: "sakura"})
			req := httptest.NewRequest(method, "/api/preferences", strings.NewReader(`{"mode":"dark"}`))
			rec := httptest.NewRecorder()

			s.Handler().ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status: got %d, want %d", rec.Code, http.StatusUnauthorized)
			}
			if strings.Contains(rec.Body.String(), "sakura") || fake.updates != 0 {
				t.Errorf("a request without a session reached the service: %q", rec.Body.String())
			}
		})
	}
}

func TestPreferences_ReportAStorageFailureAsAServerError(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			s, fake := newPreferencesTestServer(domain.Appearance{})
			fake.err = errors.New("database is locked")

			rec := preferencesRequest(t, s, method, `{"mode":"dark"}`)

			if rec.Code != http.StatusInternalServerError {
				t.Errorf("status: got %d, want %d", rec.Code, http.StatusInternalServerError)
			}
			if strings.Contains(rec.Body.String(), "locked") {
				t.Errorf("the failure leaked to the client: %q", rec.Body.String())
			}
		})
	}
}
