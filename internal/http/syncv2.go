package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"github.com/SyncYomi/SyncYomi/internal/sync"
	"github.com/go-chi/render"
)

const (
	headerDeviceID          = "X-Device-ID"
	headerCursor            = "X-Sync-Cursor"
	headerFull              = "X-Sync-Full"
	headerFullRequested     = "X-Sync-Full-Requested"
	headerChanged           = "X-Sync-Changed"
	headerDeletedCategories = "X-Sync-Deleted-Categories"
	maxDeviceIDLen          = 128
	maxDeletionKeyLen       = 4096
)

// detachedWriteContext is the context of a write that outlives the request. Once the body
// has been read, a client or proxy that hangs up must not roll the write back: the render
// cache alone can take long enough for a mobile client to give up, and a merge that is
// cancelled mid-transaction is retried from scratch forever. The request values are kept
// (context.WithoutCancel), and the write stays bounded by requestTimeout.
func detachedWriteContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), requestTimeout)
}

type deletionsRequest struct {
	Items             []deletionItem `json:"items"`
	DeletedChapters   []string       `json:"deletedChapters"`
	DeletedCategories []int64        `json:"deletedCategories"`
}

type deletionItem struct {
	Kind string      `json:"kind"`
	Key  string      `json:"key"`
	At   unixSeconds `json:"at"`
}

type deletionKey struct {
	kind merge.Kind
	key  string
}

type unixSeconds int64

func (u *unixSeconds) UnmarshalJSON(data []byte) error {
	*u = 0
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		return nil
	}
	if raw[0] == '"' {
		s, err := strconv.Unquote(raw)
		if err != nil {
			return nil
		}
		raw = strings.TrimSpace(s)
	}
	if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
		*u = unixSeconds(v)
		return nil
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil && f >= float64(math.MinInt64) && f < float64(math.MaxInt64) {
		*u = unixSeconds(int64(f))
	}
	return nil
}

func (h syncHandler) capabilities(w http.ResponseWriter, r *http.Request) {
	render.JSON(w, r, map[string]any{
		"version":   2,
		"merge":     "/api/sync/v2/merge",
		"snapshot":  "/api/sync/v2/snapshot",
		"deletions": "/api/sync/v2/deletions",
	})
}

func (h syncHandler) merge(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	bad := func(msg string) {
		h.encoder.StatusResponse(ctx, w, map[string]string{"message": msg}, http.StatusBadRequest)
	}

	dev := deviceFromRequest(r)
	if dev.ID == "" || len(dev.ID) > maxDeviceIDLen {
		bad("missing or invalid " + headerDeviceID)
		return
	}

	cursor, err := parseCursor(r.Header.Get(headerCursor))
	if err != nil {
		bad("invalid " + headerCursor)
		return
	}

	deleted, err := parseDeletedCategories(r.Header.Get(headerDeletedCategories))
	if err != nil {
		bad("invalid " + headerDeletedCategories)
		return
	}

	// an empty body is a valid (empty) backup: "nothing changed on my side"
	data, ok := h.readBody(w, r)
	if !ok {
		return
	}
	b, err := backup.Decode(data)
	if err != nil {
		bad("body is not a valid backup")
		return
	}

	// the body is decoded, so the merge must survive a client that gives up mid-request
	writeCtx, cancel := detachedWriteContext(ctx)
	defer cancel()

	resp, err := h.syncService.Merge(writeCtx, sync.MergeRequest{
		APIKey:            r.Header.Get("X-API-Token"),
		Device:            dev,
		Cursor:            cursor,
		Full:              strings.EqualFold(r.Header.Get(headerFull), "true"),
		Backup:            b,
		DeletedCategories: deleted,
	})
	if err != nil {
		if errors.Is(err, sync.ErrBadPayload) {
			bad("body is not a valid backup")
			return
		}
		h.log.Error().Err(err).Msg("merge failed")
		h.encoder.StatusInternalError(w)
		return
	}

	out, err := backup.Encode(resp.Backup)
	if err != nil {
		h.log.Error().Err(err).Msg("failed to encode merge response")
		h.encoder.StatusInternalError(w)
		return
	}

	h.syncService.RecordContentAccess(ctx, r.Header.Get("X-API-Token"), dev, true, sync.ProtocolV2)

	w.Header().Set(headerCursor, strconv.FormatInt(resp.Cursor, 10))
	w.Header().Set(headerChanged, strconv.FormatBool(resp.Changed))
	if resp.FullRequested {
		w.Header().Set(headerFullRequested, "true")
	}
	w.Header().Set("ETag", "seq="+strconv.FormatInt(resp.Cursor, 10))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(out)))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(out); err != nil {
		h.log.Debug().Err(err).Msg("failed to write merge response")
	}
}

// deletions reports the accepted entry count, duplicates included, because legacy clients compare it with their pending queue length.
func (h syncHandler) deletions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	bad := func(msg string) {
		h.encoder.StatusResponse(ctx, w, map[string]string{"message": msg}, http.StatusBadRequest)
	}

	dev := deviceFromRequest(r)
	if dev.ID == "" || len(dev.ID) > maxDeviceIDLen {
		bad("missing or invalid " + headerDeviceID)
		return
	}

	data, ok := h.readBody(w, r)
	if !ok {
		return
	}
	var body deletionsRequest
	if len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &body); err != nil {
			bad("invalid JSON body")
			return
		}
	}

	tombstones := make([]merge.Tombstone, 0, len(body.Items)+len(body.DeletedChapters)+len(body.DeletedCategories))
	seen := make(map[deletionKey]int, cap(tombstones))
	acknowledged := 0
	add := func(kind merge.Kind, key string, at int64) {
		acknowledged++
		if key == "" || len(key) > maxDeletionKeyLen {
			return
		}
		if i, dup := seen[deletionKey{kind, key}]; dup {
			if at > tombstones[i].At {
				tombstones[i].At = at
			}
			return
		}
		seen[deletionKey{kind, key}] = len(tombstones)
		tombstones = append(tombstones, merge.Tombstone{Kind: kind, Key: key, At: at})
	}

	for _, it := range body.Items {
		kind, known := merge.ParseKind(it.Kind)
		if !known {
			// an entry we cannot apply is still acknowledged: a 200 means every key was
			// processed, so a newer client can clear an entry an older server does not know
			acknowledged++
			continue
		}
		add(kind, it.Key, int64(it.At))
	}
	for _, key := range body.DeletedChapters {
		add(merge.KindChapter, key, 0)
	}
	for _, uid := range body.DeletedCategories {
		add(merge.KindCategory, "uid:"+strconv.FormatInt(uid, 10), 0)
	}

	applied := 0
	if len(tombstones) > 0 {
		writeCtx, cancel := detachedWriteContext(ctx)
		defer cancel()
		var err error
		applied, err = h.syncService.DeleteItems(writeCtx, r.Header.Get("X-API-Token"), dev, tombstones)
		if err != nil {
			h.log.Error().Err(err).Msg("deletions failed")
			h.encoder.StatusInternalError(w)
			return
		}
	}

	render.JSON(w, r, map[string]int{"acknowledged": acknowledged, "applied": applied})
}

func (h syncHandler) snapshot(w http.ResponseWriter, r *http.Request) {
	cursor, err := parseCursor(r.Header.Get(headerCursor))
	if err != nil {
		h.encoder.StatusResponse(r.Context(), w, map[string]string{"message": "invalid " + headerCursor}, http.StatusBadRequest)
		return
	}

	snap, err := h.syncService.Snapshot(r.Context(), r.Header.Get("X-API-Token"), cursor)
	if err != nil {
		if errors.Is(err, sync.ErrNoData) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		h.log.Error().Err(err).Msg("snapshot failed")
		h.encoder.StatusInternalError(w)
		return
	}

	h.syncService.RecordContentAccess(r.Context(), r.Header.Get("X-API-Token"), deviceFromRequest(r), false, sync.ProtocolV2)

	w.Header().Set(headerCursor, strconv.FormatInt(snap.Cursor, 10))
	w.Header().Set("ETag", snap.ETag)
	if cursor != 0 && cursor == snap.Cursor {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(snap.Data)))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(snap.Data); err != nil {
		h.log.Debug().Err(err).Msg("failed to write snapshot response")
	}
}

func parseCursor(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v < 0 {
		return 0, errors.New("invalid cursor")
	}
	return v, nil
}

func parseDeletedCategories(s string) ([]int64, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	out := make([]int64, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		v, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}
