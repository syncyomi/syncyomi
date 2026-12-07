package http

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/sync"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/render"
	"github.com/rs/zerolog"
)

type syncService = sync.Service

type syncHandler struct {
	encoder          encoder
	log              zerolog.Logger
	syncService      syncService
	maxBodyBytes     int64
	maxInflatedBytes int64
}

func newSyncHandler(encoder encoder, log zerolog.Logger, syncService syncService, maxBodyBytes, maxInflatedBytes int64) *syncHandler {
	return &syncHandler{
		encoder:          encoder,
		log:              log.With().Str("handler", "sync").Logger(),
		syncService:      syncService,
		maxBodyBytes:     maxBodyBytes,
		maxInflatedBytes: maxInflatedBytes,
	}
}

type syncEventRequest struct {
	Event      string `json:"event"`
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Message    string `json:"message"`
}

func (h syncHandler) Routes(r chi.Router) {
	compress := middleware.Compress(5, "application/octet-stream")
	r.With(compress).Get("/content", h.getContent)
	r.Put("/content", h.putContent)
	r.Post("/event", h.reportEvent)

	r.Route("/v2", func(r chi.Router) {
		r.Get("/capabilities", h.capabilities)
		r.With(compress).Post("/deletions", h.deletions)
		r.With(compress).Post("/merge", h.merge)
		r.With(compress).Get("/snapshot", h.snapshot)
	})
}

func (h syncHandler) AdminRoutes(r chi.Router) {
	r.Get("/{apikey}/status", h.getStatus)
	r.Get("/{apikey}/devices", h.listDevices)
	r.Delete("/{apikey}/devices/{id}", h.deleteDevice)
	r.Patch("/{apikey}/devices/{id}", h.renameDevice)
	r.Get("/{apikey}/history", h.listHistory)
	r.Get("/{apikey}/history/{id}/download", h.downloadHistory)
	r.Post("/{apikey}/history/{id}/restore", h.restoreHistory)
	r.Get("/{apikey}/log", h.listSyncLog)
	r.Get("/{apikey}/progress", h.syncProgress)
}

func deviceFromRequest(r *http.Request) domain.DeviceInfo {
	return domain.DeviceInfo{
		ID:         r.Header.Get(headerDeviceID),
		Name:       r.Header.Get("X-Device-Name"),
		AppName:    domain.CleanDeviceLabel(r.Header.Get(headerAppName)),
		AppVersion: domain.CleanDeviceLabel(r.Header.Get(headerAppVersion)),
	}
}

func deprecated(w http.ResponseWriter) {
	w.Header().Set("Deprecation", "true")
	w.Header().Set("Link", `<https://github.com/SyncYomi/SyncYomi/blob/develop/docs/sync-protocol-v2.md>; rel="deprecation"`)
}

func (h syncHandler) getContent(w http.ResponseWriter, r *http.Request) {
	apiKey := r.Header.Get("X-API-Token")
	deprecated(w)

	snap, err := h.syncService.GetContent(r.Context(), apiKey)
	if err != nil {
		if errors.Is(err, sync.ErrNoData) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		h.log.Error().Err(err).Msg("failed to read sync data")
		h.encoder.StatusInternalError(w)
		return
	}

	h.syncService.RecordContentAccess(r.Context(), apiKey, deviceFromRequest(r), false, sync.ProtocolV1)

	if etag := r.Header.Get("If-None-Match"); etag != "" && etag == snap.ETag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("ETag", snap.ETag)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(snap.Data)))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(snap.Data); err != nil {
		h.log.Debug().Err(err).Msg("failed to write sync data response")
	}
}

func (h syncHandler) putContent(w http.ResponseWriter, r *http.Request) {
	apiKey := r.Header.Get("X-API-Token")
	deprecated(w)

	requestData, ok := h.readBody(w, r)
	if !ok {
		return
	}

	etag, err := h.syncService.PutContent(r.Context(), apiKey, deviceFromRequest(r), r.Header.Get("If-Match"), requestData)
	if err != nil {
		if errors.Is(err, sync.ErrPreconditionFailed) {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		if clientGone(err) {
			h.log.Debug().Err(err).Msg("upload abandoned: client left while queued")
			return
		}
		h.log.Error().Err(err).Msg("failed to store sync data")
		h.encoder.StatusInternalError(w)
		return
	}

	h.syncService.RecordContentAccess(r.Context(), apiKey, deviceFromRequest(r), true, sync.ProtocolV1)

	w.Header().Set("ETag", etag)
	w.WriteHeader(http.StatusOK)
}

var errBodyTooLarge = errors.New("request body too large")

func (h syncHandler) bodyTooLarge(w http.ResponseWriter, r *http.Request) {
	h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": errBodyTooLarge.Error()}, http.StatusRequestEntityTooLarge)
}

func (h syncHandler) readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	var body io.Reader = r.Body
	if h.maxBodyBytes > 0 {
		r.Body = http.MaxBytesReader(w, r.Body, h.maxBodyBytes)
		body = r.Body
	}

	if r.Header.Get("Content-Encoding") == "gzip" {
		gz, err := gzip.NewReader(body)
		if err != nil {
			h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": err.Error()}, http.StatusBadRequest)
			return nil, false
		}
		defer gz.Close()
		body = gz
		if h.maxBodyBytes > 0 {
			body = io.LimitReader(gz, h.maxBodyBytes+1)
		}
	}

	data, err := io.ReadAll(body)
	if err == nil && h.maxBodyBytes > 0 && int64(len(data)) > h.maxBodyBytes {
		err = errBodyTooLarge
	}
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) || errors.Is(err, errBodyTooLarge) {
			h.bodyTooLarge(w, r)
			return nil, false
		}
		h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": err.Error()}, http.StatusBadRequest)
		return nil, false
	}
	return data, true
}

func (h syncHandler) reportEvent(w http.ResponseWriter, r *http.Request) {
	apiKey := r.Header.Get("X-API-Token")
	if apiKey == "" {
		apiKey = r.URL.Query().Get("apikey")
	}
	if apiKey == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var body syncEventRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": "invalid JSON body"}, http.StatusBadRequest)
		return
	}
	if body.Event == "" {
		h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": "event is required"}, http.StatusBadRequest)
		return
	}

	dev := deviceFromRequest(r)
	if dev.ID == "" {
		dev.ID = body.DeviceID
	}
	if dev.Name == "" {
		dev.Name = body.DeviceName
	}

	if err := h.syncService.ReportSyncEvent(r.Context(), apiKey, body.Event, dev, body.Message); err != nil {
		if errors.Is(err, sync.ErrInvalidSyncEvent) {
			h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": "invalid sync event"}, http.StatusBadRequest)
			return
		}
		h.log.Error().Err(err).Msg("failed to report sync event")
		h.encoder.StatusInternalError(w)
		return
	}

	h.encoder.NoContent(w)
}

func (h syncHandler) getStatus(w http.ResponseWriter, r *http.Request) {
	status, err := h.syncService.GetStatus(r.Context(), chi.URLParam(r, "apikey"))
	if err != nil {
		h.log.Error().Err(err).Msg("failed to read sync status")
		h.encoder.StatusInternalError(w)
		return
	}
	if status == nil {
		h.encoder.StatusNotFound(r.Context(), w)
		return
	}

	render.JSON(w, r, status)
}

func (h syncHandler) listDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := h.syncService.ListDevices(r.Context(), chi.URLParam(r, "apikey"))
	if err != nil {
		h.log.Error().Err(err).Msg("failed to list devices")
		h.encoder.StatusInternalError(w)
		return
	}

	render.JSON(w, r, devices)
}

func (h syncHandler) listHistory(w http.ResponseWriter, r *http.Request) {
	history, err := h.syncService.ListHistory(r.Context(), chi.URLParam(r, "apikey"))
	if err != nil {
		h.log.Error().Err(err).Msg("failed to list sync history")
		h.encoder.StatusInternalError(w)
		return
	}

	render.JSON(w, r, history)
}

func (h syncHandler) deleteDevice(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": "invalid device id"}, http.StatusBadRequest)
		return
	}

	if err := h.syncService.DeleteDevice(r.Context(), chi.URLParam(r, "apikey"), id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			h.encoder.StatusNotFound(r.Context(), w)
			return
		}
		h.log.Error().Err(err).Msg("failed to delete device")
		h.encoder.StatusInternalError(w)
		return
	}

	h.encoder.NoContent(w)
}

type renameDeviceRequest struct {
	Name *string `json:"name"`
}

func (h syncHandler) renameDevice(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": "invalid device id"}, http.StatusBadRequest)
		return
	}

	var body renameDeviceRequest
	if !decodeBody(w, r, &body) {
		return
	}
	if body.Name == nil {
		h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": "name is required"}, http.StatusBadRequest)
		return
	}
	name, err := domain.NormalizeDisplayName(*body.Name)
	if err != nil {
		h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": "name must be at most 64 characters without control characters"}, http.StatusBadRequest)
		return
	}

	device, err := h.syncService.RenameDevice(r.Context(), chi.URLParam(r, "apikey"), id, name)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			h.encoder.StatusNotFound(r.Context(), w)
			return
		}
		h.log.Error().Err(err).Msg("failed to rename device")
		h.encoder.StatusInternalError(w)
		return
	}

	render.JSON(w, r, device)
}

func (h syncHandler) downloadHistory(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": "invalid history id"}, http.StatusBadRequest)
		return
	}

	data, err := h.syncService.GetHistoryData(r.Context(), chi.URLParam(r, "apikey"), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			h.encoder.StatusNotFound(r.Context(), w)
			return
		}
		h.log.Error().Err(err).Msg("failed to read sync history data")
		h.encoder.StatusInternalError(w)
		return
	}

	ext := ".bin"
	if len(data) > 2 && data[0] == 0x1f && data[1] == 0x8b {
		ext = ".tachibk"
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="sync-history-`+strconv.Itoa(id)+ext+`"`)
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(data); err != nil {
		h.log.Debug().Err(err).Msg("failed to write history download")
	}
}

func (h syncHandler) restoreHistory(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": "invalid history id"}, http.StatusBadRequest)
		return
	}

	etag, err := h.syncService.RestoreHistory(r.Context(), chi.URLParam(r, "apikey"), id)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			h.encoder.StatusNotFound(r.Context(), w)
		case errors.Is(err, backup.ErrTooLarge):
			h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": "history entry is larger than the configured sync limit"}, http.StatusUnprocessableEntity)
		case errors.Is(err, sync.ErrBadPayload):
			h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": "history entry is not a valid backup"}, http.StatusUnprocessableEntity)
		default:
			h.log.Error().Err(err).Msg("failed to restore sync history")
			h.encoder.StatusInternalError(w)
		}
		return
	}

	render.JSON(w, r, map[string]string{"etag": *etag})
}
