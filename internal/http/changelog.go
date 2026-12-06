package http

import (
	"net/http"

	"github.com/SyncYomi/SyncYomi/internal/changelog"
	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
)

type changelogResponse struct {
	CurrentVersion string              `json:"current_version"`
	Releases       []changelog.Release `json:"releases"`
}

type changelogHandler struct {
	encoder  encoder
	log      zerolog.Logger
	version  string
	releases func() ([]changelog.Release, error)
}

func newChangelogHandler(encoder encoder, log zerolog.Logger, version string, releases func() ([]changelog.Release, error)) *changelogHandler {
	return &changelogHandler{encoder: encoder, log: log, version: version, releases: releases}
}

func (h changelogHandler) Routes(r chi.Router) {
	r.Get("/", h.get)
}

func (h changelogHandler) get(w http.ResponseWriter, r *http.Request) {
	releases, err := h.releases()
	if err != nil {
		h.log.Error().Err(err).Msg("Changelog: could not read the release history")
		h.encoder.StatusInternalError(w)
		return
	}

	h.encoder.StatusResponse(r.Context(), w, changelogResponse{CurrentVersion: h.version, Releases: releases}, http.StatusOK)
}
