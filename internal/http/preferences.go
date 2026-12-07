package http

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
)

const maxPreferencesBodyBytes = 1 << 10

type appearanceService interface {
	Appearance(ctx context.Context) (domain.Appearance, error)
	UpdateAppearance(ctx context.Context, update domain.AppearanceUpdate) (domain.Appearance, error)
}

type preferencesHandler struct {
	encoder encoder
	log     zerolog.Logger
	service appearanceService
}

func newPreferencesHandler(encoder encoder, log zerolog.Logger, service appearanceService) *preferencesHandler {
	return &preferencesHandler{encoder: encoder, log: log, service: service}
}

func (h preferencesHandler) Routes(r chi.Router) {
	r.Get("/", h.get)
	r.Put("/", h.update)
}

func (h preferencesHandler) get(w http.ResponseWriter, r *http.Request) {
	appearance, err := h.service.Appearance(r.Context())
	if err != nil {
		h.log.Error().Err(err).Msg("Preferences: could not read the appearance")
		h.encoder.StatusInternalError(w)
		return
	}

	h.encoder.StatusResponse(r.Context(), w, appearance, http.StatusOK)
}

func (h preferencesHandler) update(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPreferencesBodyBytes))
	if err != nil {
		h.badRequest(r.Context(), w, "request body could not be read or is larger than 1 KiB")
		return
	}

	var update domain.AppearanceUpdate
	if err := json.Unmarshal(body, &update); err != nil {
		h.badRequest(r.Context(), w, "request body must be a JSON object")
		return
	}
	if err := update.Validate(); err != nil {
		h.badRequest(r.Context(), w, err.Error())
		return
	}

	appearance, err := h.service.UpdateAppearance(r.Context(), update)
	if err != nil {
		h.log.Error().Err(err).Msg("Preferences: could not save the appearance")
		h.encoder.StatusInternalError(w)
		return
	}

	h.encoder.StatusResponse(r.Context(), w, appearance, http.StatusOK)
}

func (h preferencesHandler) badRequest(ctx context.Context, w http.ResponseWriter, message string) {
	h.encoder.StatusResponse(ctx, w, errorResponse{Message: message, Status: http.StatusBadRequest}, http.StatusBadRequest)
}
