package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/pkg/version"
	"github.com/go-chi/chi/v5"
)

type stubUpdateService struct {
	checkedAt time.Time
}

func (stubUpdateService) CheckUpdates(context.Context) {}

func (stubUpdateService) GetLatestRelease(context.Context) *version.Release { return nil }

func (s stubUpdateService) LastChecked() time.Time { return s.checkedAt }

func updateStatusBody(t *testing.T, service updateService) string {
	t.Helper()
	router := chi.NewRouter()
	router.Route("/updates", newUpdateHandler(encoder{}, service).Routes)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/updates/status", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d", rec.Code, http.StatusOK)
	}
	return strings.TrimSpace(rec.Body.String())
}

func TestUpdateStatus_ReportsWhenTheServerLastChecked(t *testing.T) {
	checkedAt := time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)

	got := updateStatusBody(t, stubUpdateService{checkedAt: checkedAt})

	if want := `{"checked_at":"2026-12-07T09:30:00Z"}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestUpdateStatus_ReportsNoCheckBeforeTheFirstOne(t *testing.T) {
	got := updateStatusBody(t, stubUpdateService{})

	if want := `{"checked_at":null}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
