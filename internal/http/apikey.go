package http

import (
	"context"
	"encoding/json"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
	"net/http"
)

type apikeyService interface {
	Get(ctx context.Context, key string) (*domain.APIKey, error)
	List(ctx context.Context) ([]domain.APIKey, error)
	Store(ctx context.Context, key *domain.APIKey) error
	Update(ctx context.Context, key *domain.APIKey) error
	Delete(ctx context.Context, key string) error
	ValidateAPIKey(ctx context.Context, token string) bool
}

type liveSyncs interface {
	ForgetKey(apiKey string)
}

type apikeyHandler struct {
	encoder encoder
	service apikeyService
	syncs   liveSyncs
}

func newAPIKeyHandler(encoder encoder, service apikeyService, syncs liveSyncs) *apikeyHandler {
	return &apikeyHandler{
		encoder: encoder,
		service: service,
		syncs:   syncs,
	}
}

func (h apikeyHandler) Routes(r chi.Router) {
	r.Get("/", h.list)
	r.Post("/", h.store)
	r.Delete("/{apikey}", h.delete)
}

func (h apikeyHandler) list(w http.ResponseWriter, r *http.Request) {
	keys, err := h.service.List(r.Context())
	if err != nil {
		h.encoder.Error(w, err)
		return
	}

	render.JSON(w, r, keys)
}

func (h apikeyHandler) store(w http.ResponseWriter, r *http.Request) {

	var (
		ctx  = r.Context()
		data domain.APIKey
	)

	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		// encode error
		h.encoder.StatusInternalError(w)
		return
	}

	if err := h.service.Store(ctx, &data); err != nil {
		// encode error
		h.encoder.StatusInternalError(w)
		return
	}

	h.encoder.StatusResponse(ctx, w, data, http.StatusCreated)
}

func (h apikeyHandler) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.service.Delete(r.Context(), chi.URLParam(r, "apikey")); err != nil {
		h.encoder.StatusInternalError(w)
		return
	}
	h.syncs.ForgetKey(chi.URLParam(r, "apikey"))
	h.encoder.NoContent(w)
}
