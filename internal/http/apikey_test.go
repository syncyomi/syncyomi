package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/go-chi/chi/v5"
)

type fakeKeyService struct {
	deleteErr error
}

func (f *fakeKeyService) Get(context.Context, string) (*domain.APIKey, error) { return nil, nil }
func (f *fakeKeyService) List(context.Context) ([]domain.APIKey, error)       { return nil, nil }
func (f *fakeKeyService) Store(context.Context, *domain.APIKey) error         { return nil }
func (f *fakeKeyService) Update(context.Context, *domain.APIKey) error        { return nil }
func (f *fakeKeyService) Delete(context.Context, string) error                { return f.deleteErr }
func (f *fakeKeyService) ValidateAPIKey(context.Context, string) bool         { return true }

type forgottenKeys struct {
	keys []string
}

func (f *forgottenKeys) ForgetKey(apiKey string) {
	f.keys = append(f.keys, apiKey)
}

func deleteKey(t *testing.T, service *fakeKeyService) (int, []string) {
	t.Helper()
	forgotten := &forgottenKeys{}
	router := chi.NewRouter()
	router.Route("/keys", newAPIKeyHandler(encoder{}, service, forgotten).Routes)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/keys/key1", nil))

	return rec.Code, forgotten.keys
}

func TestAPIKeyHandler_DeletingAKeyDropsItsLiveSyncs(t *testing.T) {
	status, forgotten := deleteKey(t, &fakeKeyService{})

	if status != http.StatusNoContent || !reflect.DeepEqual(forgotten, []string{"key1"}) {
		t.Errorf("delete = %d forgetting %v, want 204 and the live syncs of key1 dropped", status, forgotten)
	}
}

func TestAPIKeyHandler_AFailedDeleteKeepsTheLiveSyncs(t *testing.T) {
	status, forgotten := deleteKey(t, &fakeKeyService{deleteErr: errTest})

	if status != http.StatusInternalServerError || len(forgotten) != 0 {
		t.Errorf("delete = %d forgetting %v, want 500 and nothing dropped", status, forgotten)
	}
}
