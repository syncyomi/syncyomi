package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/go-chi/chi/v5"
)

const testIndexMarker = "syncyomi-index"

func TestValidRouteServesEveryAppPage(t *testing.T) {
	for _, route := range []string{"overview", "keys", "logs", "notifications", "settings", "whats-new", "login", "onboard"} {
		if !validRoute(route) {
			t.Errorf("validRoute(%q) = false, want true so a reload serves the app", route)
		}
	}
}

func TestHandlerServesTheIndexForEveryAppPage(t *testing.T) {
	mux := chi.NewRouter()
	registerHandler(mux, "dev", "/", fstest.MapFS{
		"index.html": {Data: []byte(`<base href="{{.BaseUrl}}">` + testIndexMarker)},
	})

	for _, path := range []string{"/overview", "/keys", "/logs", "/notifications", "/settings", "/whats-new", "/login", "/onboard"} {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))

		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), testIndexMarker) {
			t.Errorf("GET %s = %d %q, want 200 with the index page", path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestHandlerReportsAMissingFile(t *testing.T) {
	mux := chi.NewRouter()
	registerHandler(mux, "dev", "/", fstest.MapFS{
		"index.html": {Data: []byte(testIndexMarker)},
	})

	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/missing.txt", nil))

	if recorder.Code != http.StatusNotFound {
		t.Errorf("GET /missing.txt = %d, want 404", recorder.Code)
	}
}
