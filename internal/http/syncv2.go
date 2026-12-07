package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"github.com/SyncYomi/SyncYomi/internal/sync"
	"github.com/go-chi/render"
)

const (
	headerDeviceID          = "X-Device-ID"
	headerAppName           = "X-App-Name"
	headerAppVersion        = "X-App-Version"
	headerCursor            = "X-Sync-Cursor"
	headerFull              = "X-Sync-Full"
	headerFullRequested     = "X-Sync-Full-Requested"
	headerChanged           = "X-Sync-Changed"
	headerPart              = "X-Sync-Part"
	headerDeletedCategories = "X-Sync-Deleted-Categories"
	headerKnownFields       = "X-Sync-Known-Fields"
	headerKnownTrackers     = "X-Sync-Known-Trackers"
	maxDeviceIDLen          = 128
)

const (
	uploadReportBytes    = 64 << 10
	uploadReportInterval = 250 * time.Millisecond
)

type countingBody struct {
	io.ReadCloser
	n          int64
	report     func(total int64)
	now        func() time.Time
	reported   int64
	reportedAt time.Time
}

func newCountingBody(body io.ReadCloser, now func() time.Time, report func(total int64)) *countingBody {
	return &countingBody{ReadCloser: body, report: report, now: now, reportedAt: now()}
}

func (c *countingBody) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	c.n += int64(n)
	if c.n != c.reported {
		c.reportProgress(err != nil)
	}
	return n, err
}

func (c *countingBody) reportProgress(last bool) {
	now := c.now()
	if !last && c.n-c.reported < uploadReportBytes && now.Sub(c.reportedAt) < uploadReportInterval {
		return
	}
	c.reported, c.reportedAt = c.n, now
	c.report(c.n)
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
	defer h.syncService.ObserveSyncRequest(r.Header.Get("X-API-Token"), deviceFromRequest(r))()
	parts, err := h.syncService.SuggestedParts(r.Context(), r.Header.Get("X-API-Token"))
	if err != nil {
		if clientGone(err) {
			return
		}
		h.log.Error().Err(err).Msg("capabilities failed")
		h.encoder.StatusInternalError(w)
		return
	}
	render.JSON(w, r, map[string]any{
		"version":     2,
		"merge":       "/api/sync/v2/merge",
		"snapshot":    "/api/sync/v2/snapshot",
		"deletions":   "/api/sync/v2/deletions",
		"features":    []string{sync.FeatureParts, sync.FeatureItems, sync.FeatureKnownFields, sync.FeatureKnownTrackers},
		"fullSync":    map[string]int{"parts": parts},
		"knownFields": map[string][]string{"kinds": backup.KnownFieldKinds()},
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

	progress := h.syncService.TrackSyncRequest(r.Header.Get("X-API-Token"), dev)
	defer progress.End()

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

	full := strings.EqualFold(r.Header.Get(headerFull), "true")
	part, err := parsePart(r.Header, full)
	if err != nil {
		bad(err.Error())
		return
	}

	known, err := parseKnownFields(r.Header)
	if err != nil {
		bad(err.Error())
		return
	}

	knownTrackers, err := parseKnownTrackers(r.Header)
	if err != nil {
		bad(err.Error())
		return
	}

	progress.Receiving(sync.UploadInfo{Full: full, Part: part, ExpectedBytes: r.ContentLength})
	received := newCountingBody(r.Body, time.Now, progress.Received)
	r.Body = received
	data, ok := h.readBody(w, r)
	if !ok {
		return
	}
	progress.Merging()
	b, err := backup.Decode(data, h.maxInflatedBytes)
	if err != nil {
		if errors.Is(err, backup.ErrTooLarge) {
			h.bodyTooLarge(w, r)
			return
		}
		bad("body is not a valid backup")
		return
	}

	resp, err := h.syncService.Merge(ctx, sync.MergeRequest{
		APIKey:            r.Header.Get("X-API-Token"),
		Device:            dev,
		Cursor:            cursor,
		Full:              full,
		Part:              part,
		Backup:            b,
		DeletedCategories: deleted,
		KnownFields:       known,
		KnownTrackers:     knownTrackers,
		BodyBytes:         received.n,
	})
	if err != nil {
		if errors.Is(err, sync.ErrMangaOutsidePart) {
			bad("a manga in the body is outside the part declared in " + headerPart)
			return
		}
		var invalid *backup.InvalidItemError
		if errors.As(err, &invalid) {
			bad(invalid.Error())
			return
		}
		if errors.Is(err, sync.ErrBadPayload) {
			bad("body is not a valid backup")
			return
		}
		if clientGone(err) {
			return
		}
		h.encoder.StatusInternalError(w)
		return
	}

	progress.Sending()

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
	if resp.Part != nil {
		w.Header().Set(headerPart, resp.Part.String())
	}
	w.Header().Set("ETag", "seq="+strconv.FormatInt(resp.Cursor, 10))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(out)))
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(out); err != nil {
		h.log.Debug().Err(err).Msg("failed to write merge response")
		return
	}
	progress.Answered()
}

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
	defer h.syncService.ObserveSyncRequest(r.Header.Get("X-API-Token"), dev)()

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
		if !merge.ValidKey(kind, key) {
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
		var err error
		applied, err = h.syncService.DeleteItems(ctx, r.Header.Get("X-API-Token"), dev, tombstones)
		if err != nil {
			if clientGone(err) {
				h.log.Debug().Err(err).Msg("deletions abandoned: client left while queued")
				return
			}
			h.log.Error().Err(err).Msg("deletions failed")
			h.encoder.StatusInternalError(w)
			return
		}
	}

	render.JSON(w, r, map[string]int{"acknowledged": acknowledged, "applied": applied})
}

func (h syncHandler) snapshot(w http.ResponseWriter, r *http.Request) {
	defer h.syncService.ObserveSyncRequest(r.Header.Get("X-API-Token"), deviceFromRequest(r))()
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

var (
	errInvalidPartHeader = errors.New("invalid " + headerPart)
	errPartWithoutFull   = errors.New(headerPart + " requires " + headerFull + ": true")
)

func parsePart(header http.Header, full bool) (*sync.Part, error) {
	values, present := header[headerPart]
	if !present {
		return nil, nil
	}
	if !full {
		return nil, errPartWithoutFull
	}
	part, err := sync.ParsePart(values[0])
	if err != nil {
		return nil, errInvalidPartHeader
	}
	return &part, nil
}

func parseKnownFields(header http.Header) (backup.KnownFields, error) {
	values, present := header[headerKnownFields]
	if !present {
		return nil, nil
	}
	if len(values) != 1 {
		return nil, fmt.Errorf("invalid %s: send the header once", headerKnownFields)
	}
	known, err := backup.ParseKnownFields(values[0])
	if err != nil {
		return nil, fmt.Errorf("invalid %s: %v", headerKnownFields, err)
	}
	return known, nil
}

func parseKnownTrackers(header http.Header) (*backup.TrackerSet, error) {
	values, present := header[headerKnownTrackers]
	if !present {
		return nil, nil
	}
	if len(values) != 1 {
		return nil, fmt.Errorf("invalid %s: send the header once", headerKnownTrackers)
	}
	known, err := backup.ParseKnownTrackers(values[0])
	if err != nil {
		return nil, fmt.Errorf("invalid %s: %v", headerKnownTrackers, err)
	}
	return known, nil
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
