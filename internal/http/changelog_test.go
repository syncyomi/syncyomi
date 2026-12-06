package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/changelog"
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
	h := newChangelogHandler(encoder{}, "1.9.0", func() ([]changelog.Release, error) {
		return nil, http.ErrAbortHandler
	})
	rec := httptest.NewRecorder()

	h.get(rec, httptest.NewRequest(http.MethodGet, "/api/changelog", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status: got %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}
