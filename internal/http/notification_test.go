package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

type fakeNotificationService struct {
	storeErr  error
	updateErr error
	deleteErr error
	saved     []domain.Notification
}

func (f *fakeNotificationService) Find(context.Context, domain.NotificationQueryParams) ([]domain.Notification, int, error) {
	return f.saved, len(f.saved), nil
}

func (f *fakeNotificationService) FindByID(context.Context, int) (*domain.Notification, error) {
	return nil, nil
}

func (f *fakeNotificationService) Store(_ context.Context, n domain.Notification) (*domain.Notification, error) {
	if f.storeErr == nil {
		f.saved = append(f.saved, n)
	}
	return nil, f.storeErr
}

func (f *fakeNotificationService) Update(_ context.Context, n domain.Notification) (*domain.Notification, error) {
	if f.updateErr == nil {
		f.saved = []domain.Notification{n}
	}
	return nil, f.updateErr
}

func (f *fakeNotificationService) Delete(context.Context, int) error {
	return f.deleteErr
}

func (f *fakeNotificationService) Test(context.Context, domain.Notification) error {
	return nil
}

func assertErrorResponse(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status: got %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	var body errorResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	if body.Message != errTest.Error() {
		t.Errorf("message: got %q, want %q", body.Message, errTest.Error())
	}
}

func TestNotificationHandler_storeReturnsServiceError(t *testing.T) {
	h := newNotificationHandler(encoder{}, &fakeNotificationService{storeErr: errTest})
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"n","type":"WEBHOOK"}`))
	rec := httptest.NewRecorder()

	h.store(rec, req)

	assertErrorResponse(t, rec)
}

func TestNotificationHandler_updateReturnsServiceError(t *testing.T) {
	h := newNotificationHandler(encoder{}, &fakeNotificationService{updateErr: errTest})
	req := httptest.NewRequest(http.MethodPut, "/1", strings.NewReader(`{"id":1,"name":"n","type":"WEBHOOK"}`))
	rec := httptest.NewRecorder()

	h.update(rec, req)

	assertErrorResponse(t, rec)
}

func TestNotificationHandler_deleteReturnsServiceError(t *testing.T) {
	h := newNotificationHandler(encoder{}, &fakeNotificationService{deleteErr: errTest})
	req := httptest.NewRequest(http.MethodDelete, "/1", nil)
	rec := httptest.NewRecorder()

	h.delete(rec, req)

	assertErrorResponse(t, rec)
}

func listedQuietRoutine(t *testing.T, h *notificationHandler) []any {
	t.Helper()
	rec := httptest.NewRecorder()

	h.list(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	var listed []map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&listed); err != nil {
		t.Fatalf("decode list %q: %v", rec.Body.String(), err)
	}
	quiet := make([]any, 0, len(listed))
	for _, target := range listed {
		quiet = append(quiet, target["quiet_routine"])
	}
	return quiet
}

func TestNotificationHandler_QuietRoutineRoundTrips(t *testing.T) {
	h := newNotificationHandler(encoder{}, &fakeNotificationService{})

	h.store(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"n","type":"WEBHOOK","quiet_routine":true}`)))

	if got := listedQuietRoutine(t, h); len(got) != 1 || got[0] != true {
		t.Errorf("quiet_routine after storing it on = %v, want [true]", got)
	}

	h.update(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/1", strings.NewReader(`{"id":1,"name":"n","type":"WEBHOOK"}`)))

	if got := listedQuietRoutine(t, h); len(got) != 1 || got[0] != false {
		t.Errorf("quiet_routine after an update that leaves it out = %v, want [false]", got)
	}
}
