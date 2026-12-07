package http

import (
	"context"
	"github.com/SyncYomi/SyncYomi/pkg/version"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
	"net/http"
	"time"
)

type updateService interface {
	CheckUpdates(ctx context.Context)
	GetLatestRelease(ctx context.Context) *version.Release
	LastChecked() time.Time
}

type updateHandler struct {
	encoder encoder
	service updateService
}

func newUpdateHandler(encoder encoder, service updateService) *updateHandler {
	return &updateHandler{
		encoder: encoder,
		service: service,
	}
}

func (h updateHandler) Routes(r chi.Router) {
	r.Get("/latest", h.getLatest)
	r.Get("/check", h.checkUpdates)
	r.Get("/status", h.getStatus)
}

type updateStatusResponse struct {
	CheckedAt *time.Time `json:"checked_at"`
}

func (h updateHandler) getStatus(w http.ResponseWriter, r *http.Request) {
	var status updateStatusResponse
	if checkedAt := h.service.LastChecked(); !checkedAt.IsZero() {
		checkedAt = checkedAt.UTC()
		status.CheckedAt = &checkedAt
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, status)
}

func (h updateHandler) getLatest(w http.ResponseWriter, r *http.Request) {
	latest := h.service.GetLatestRelease(r.Context())
	if latest != nil {
		render.Status(r, http.StatusOK)
		render.JSON(w, r, latest)
		return
	}

	render.NoContent(w, r)
}

func (h updateHandler) checkUpdates(w http.ResponseWriter, r *http.Request) {
	h.service.CheckUpdates(r.Context())

	render.NoContent(w, r)
}
