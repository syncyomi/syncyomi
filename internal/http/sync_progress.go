package http

import (
	"errors"
	"net/http"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
)

type syncProgressResponse struct {
	Syncs []domain.SyncProgress `json:"syncs"`
}

func (h syncHandler) syncProgress(w http.ResponseWriter, r *http.Request) {
	syncs, err := h.syncService.SyncProgress(r.Context(), chi.URLParam(r, "apikey"))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			h.encoder.StatusNotFound(r.Context(), w)
			return
		}
		h.log.Error().Err(err).Msg("failed to read the sync progress")
		h.encoder.StatusInternalError(w)
		return
	}
	if syncs == nil {
		syncs = []domain.SyncProgress{}
	}

	render.JSON(w, r, syncProgressResponse{Syncs: syncs})
}
