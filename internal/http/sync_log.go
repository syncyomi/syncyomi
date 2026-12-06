package http

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
)

type countingBody struct {
	io.ReadCloser
	n int64
}

func (c *countingBody) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	c.n += int64(n)
	return n, err
}

type syncLogQueryError struct{ problem string }

func (e *syncLogQueryError) Error() string { return e.problem }

func parseSyncLogQuery(values url.Values) (domain.SyncLogQuery, error) {
	query := domain.SyncLogQuery{Limit: domain.SyncLogDefaultPageSize, Filter: domain.SyncLogFilterAll}

	if raw := values.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > domain.SyncLogMaxPageSize {
			return query, &syncLogQueryError{"limit must be a number from 1 to " + strconv.Itoa(domain.SyncLogMaxPageSize)}
		}
		query.Limit = limit
	}

	if raw := values.Get("before"); raw != "" {
		before, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || before < 1 {
			return query, &syncLogQueryError{"before must be an entry id"}
		}
		query.Before = before
	}

	switch filter := domain.SyncLogFilter(values.Get("filter")); filter {
	case "":
	case domain.SyncLogFilterAll, domain.SyncLogFilterChanges, domain.SyncLogFilterFailed:
		query.Filter = filter
	default:
		return query, &syncLogQueryError{"filter must be all, changes or failed"}
	}

	return query, nil
}

func (h syncHandler) listSyncLog(w http.ResponseWriter, r *http.Request) {
	query, err := parseSyncLogQuery(r.URL.Query())
	if err != nil {
		h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": err.Error()}, http.StatusBadRequest)
		return
	}

	page, err := h.syncService.ListSyncLog(r.Context(), chi.URLParam(r, "apikey"), query)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			h.encoder.StatusNotFound(r.Context(), w)
			return
		}
		h.log.Error().Err(err).Msg("failed to list the sync history")
		h.encoder.StatusInternalError(w)
		return
	}

	render.JSON(w, r, page)
}
