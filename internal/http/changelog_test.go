package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/changelog"
	"github.com/rs/zerolog"
)

func TestChangelog_ServesTheEmbeddedHistoryToASession(t *testing.T) {
	s := newRoutingTestServer()
	s.version = "1.9.0"
	req := httptest.NewRequest(http.MethodGet, "/api/changelog", nil)
	req.Header.Set("Cookie", authedSessionCookie(t, s))
	rec := httptest.NewRecorder()

	s.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("content type: got %q", got)
	}
	var body changelogResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body.String(), err)
	}
	if body.CurrentVersion != "1.9.0" {
		t.Errorf("current_version: got %q, want 1.9.0", body.CurrentVersion)
	}
	want, err := changelog.Releases()
	if err != nil {
		t.Fatal(err)
	}
	if len(body.Releases) != len(want) || len(body.Releases) == 0 {
		t.Fatalf("got %d releases, want %d", len(body.Releases), len(want))
	}
	if body.Releases[0].Version != want[0].Version || len(body.Releases[0].Entries) != len(want[0].Entries) {
		t.Errorf("first release: got %+v, want %+v", body.Releases[0], want[0])
	}
}

func TestChangelog_RejectsRequestsWithoutASession(t *testing.T) {
	s := newRoutingTestServer()
	req := httptest.NewRequest(http.MethodGet, "/api/changelog", nil)
	rec := httptest.NewRecorder()

	s.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status: got %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestChangelog_ReportsAnUnreadableHistoryAsAServerError(t *testing.T) {
	var logged bytes.Buffer
	h := newChangelogHandler(encoder{}, zerolog.New(&logged), "1.9.0", func() ([]changelog.Release, error) {
		return nil, errors.New("corrupt history")
	})
	rec := httptest.NewRecorder()

	h.get(rec, httptest.NewRequest(http.MethodGet, "/api/changelog", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status: got %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if !strings.Contains(logged.String(), "corrupt history") {
		t.Errorf("the failure was not logged: %q", logged.String())
	}
	if strings.Contains(rec.Body.String(), "corrupt history") {
		t.Errorf("the failure leaked to the client: %q", rec.Body.String())
	}
}
