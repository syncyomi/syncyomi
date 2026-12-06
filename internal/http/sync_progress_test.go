package http

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/sync"
)

func getSyncProgress(mock *mockSyncService, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	newAdminRouter(mock).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func sameJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var gotJSON, wantJSON any
	if err := json.Unmarshal(got, &gotJSON); err != nil {
		t.Fatalf("body is not JSON: %v (%s)", err, got)
	}
	if err := json.Unmarshal([]byte(want), &wantJSON); err != nil {
		t.Fatal(err)
	}
	gotNorm, _ := json.Marshal(gotJSON)
	wantNorm, _ := json.Marshal(wantJSON)
	if !bytes.Equal(gotNorm, wantNorm) {
		t.Errorf("body = %s\nwant %s", gotNorm, wantNorm)
	}
}

func TestSyncHandler_syncProgress(t *testing.T) {
	started := time.Date(2026, 12, 7, 14, 25, 0, 0, time.UTC)
	tablet := domain.SyncProgress{
		DeviceID: "tab-1", DeviceName: "Galaxy Tab S9", Kind: domain.SyncLogKindFull, Stage: domain.SyncStageReceiving,
		Parts: &domain.SyncProgressParts{Done: 2, Total: 8}, Upload: domain.SyncProgressUpload{Received: 26 << 20, Expected: 70 << 20},
		BytesReceived: 40 << 20, UploadedItems: 1200, SentItems: 3, StartedAt: started,
	}
	phone := domain.SyncProgress{
		DeviceID: "phone-1", DeviceName: "Pixel", Kind: domain.SyncLogKindDelta, Stage: domain.SyncStageWaiting,
		StartedAt: started.Add(time.Second),
	}
	const tabletJSON = `{"device_id":"tab-1","device_name":"Galaxy Tab S9","kind":"full","stage":"receiving","parts":{"done":2,"total":8},
		"upload":{"received":27262976,"expected":73400320},"bytes_received":41943040,"uploaded_items":1200,"sent_items":3,
		"started_at":"2026-12-07T14:25:00Z"}`
	const phoneJSON = `{"device_id":"phone-1","device_name":"Pixel","kind":"delta","stage":"waiting","parts":null,
		"upload":{"received":0,"expected":0},"bytes_received":0,"uploaded_items":0,"sent_items":0,
		"started_at":"2026-12-07T14:25:01Z"}`

	tests := []struct {
		name  string
		syncs []domain.SyncProgress
		want  string
	}{
		{"one sync", []domain.SyncProgress{tablet}, `{"syncs":[` + tabletJSON + `]}`},
		{"two syncs", []domain.SyncProgress{tablet, phone}, `{"syncs":[` + tabletJSON + `,` + phoneJSON + `]}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mock := &mockSyncService{progress: tc.syncs}

			rec := getSyncProgress(mock, "/key1/progress")

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
			}
			sameJSON(t, rec.Body.Bytes(), tc.want)
			if mock.progressKey != "key1" {
				t.Errorf("service asked for %q, want key1", mock.progressKey)
			}
		})
	}
}

func TestSyncHandler_syncProgressIsAnEmptyListWhenIdle(t *testing.T) {
	rec := getSyncProgress(&mockSyncService{progress: []domain.SyncProgress{}}, "/key1/progress")

	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != `{"syncs":[]}` {
		t.Errorf("status %d body %s, want 200 with an empty list", rec.Code, got)
	}
}

func TestSyncHandler_syncProgressUnknownKeyIs404(t *testing.T) {
	rec := getSyncProgress(&mockSyncService{adminErr: domain.ErrNotFound}, "/nope/progress")

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestSyncHandler_syncProgressFailureIs500(t *testing.T) {
	rec := getSyncProgress(&mockSyncService{adminErr: assertErr{}}, "/key1/progress")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
}

func TestServer_HandlerSyncProgressNeedsASession(t *testing.T) {
	s := newRoutingTestServer()
	s.syncService = &mockSyncService{progress: []domain.SyncProgress{}}
	handler := s.Handler()
	const target = "/api/sync/admin/" + routingTestKey + "/progress"

	requests := map[string]func() *http.Request{
		"no credentials": func() *http.Request { return httptest.NewRequest(http.MethodGet, target, nil) },
		"api token header": func() *http.Request {
			req := httptest.NewRequest(http.MethodGet, target, nil)
			req.Header.Set("X-API-Token", routingTestKey)
			return req
		},
		"api token query": func() *http.Request {
			return httptest.NewRequest(http.MethodGet, target+"?apikey="+routingTestKey, nil)
		},
	}
	for name, request := range requests {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, request())
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401", rec.Code)
			}
		})
	}

	t.Run("session", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("Cookie", authedSessionCookie(t, s))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
	})
}

type observedBody struct {
	io.Reader
	afterFirstRead func()
	failAfter      error
}

func (b *observedBody) Read(p []byte) (int, error) {
	if b.afterFirstRead == nil && b.failAfter != nil {
		return 0, b.failAfter
	}
	n, err := b.Reader.Read(p[:min(len(p), 16)])
	if b.afterFirstRead != nil {
		b.afterFirstRead()
		b.afterFirstRead = nil
	}
	return n, err
}

type observedWriter struct {
	*httptest.ResponseRecorder
	beforeWrite func()
	writeErr    error
}

func (w *observedWriter) Write(p []byte) (int, error) {
	if w.beforeWrite != nil {
		w.beforeWrite()
	}
	if w.writeErr != nil {
		return 0, w.writeErr
	}
	return w.ResponseRecorder.Write(p)
}

func partUpload(body io.Reader, part string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/v2/merge", body)
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "phone")
	req.Header.Set("X-Device-Name", "Pixel")
	req.Header.Set("X-Sync-Full", "true")
	req.Header.Set("X-Sync-Part", part)
	return req
}

func progressOf(t *testing.T, svc sync.Service) domain.SyncProgress {
	t.Helper()
	open, err := svc.SyncProgress(context.Background(), "key1")
	if err != nil || len(open) != 1 {
		t.Fatalf("SyncProgress() = %+v, %v, want the one open sync", open, err)
	}
	return open[0]
}

func TestSyncV2_mergeShowsEveryStageWhileItRuns(t *testing.T) {
	router, svc, store := newRealSyncRouter(t)
	body := encodedBackup(t, "/m")
	var receiving, merging, sending domain.SyncProgress
	upload := &observedBody{Reader: bytes.NewReader(body), afterFirstRead: func() { receiving = progressOf(t, svc) }}
	store.armWith(func() { merging = progressOf(t, svc) })
	rec := &observedWriter{ResponseRecorder: httptest.NewRecorder(), beforeWrite: func() { sending = progressOf(t, svc) }}
	req := partUpload(upload, "0/1")
	req.ContentLength = int64(len(body))

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if receiving.Stage != domain.SyncStageReceiving || receiving.Kind != domain.SyncLogKindFull || receiving.Upload.Expected != int64(len(body)) ||
		receiving.Parts == nil || *receiving.Parts != (domain.SyncProgressParts{Total: 1}) {
		t.Errorf("during the upload = %+v, want a full sync receiving its only part of %d bytes", receiving, len(body))
	}
	if merging.Stage != domain.SyncStageMerging || merging.Upload.Received != int64(len(body)) {
		t.Errorf("during the merge = %+v, want merging with the whole body received", merging)
	}
	if sending.Stage != domain.SyncStageSending || sending.BytesReceived != int64(len(body)) {
		t.Errorf("during the answer = %+v, want sending with the upload accepted", sending)
	}
	after := progressOf(t, svc)
	if after.Stage != domain.SyncStageWaiting || *after.Parts != (domain.SyncProgressParts{Done: 1, Total: 1}) || after.Upload != (domain.SyncProgressUpload{}) {
		t.Errorf("after the request = %+v parts %+v, want waiting with its part done and nothing in flight", after, after.Parts)
	}
}

func TestSyncV2_aGzipUploadExpectsItsCompressedLength(t *testing.T) {
	router, svc, _ := newRealSyncRouter(t)
	var packed bytes.Buffer
	gz := gzip.NewWriter(&packed)
	_, _ = gz.Write(encodedBackup(t, "/m"))
	_ = gz.Close()
	size := int64(packed.Len())
	var during domain.SyncProgress
	req := partUpload(&observedBody{Reader: bytes.NewReader(packed.Bytes()), afterFirstRead: func() { during = progressOf(t, svc) }}, "0/1")
	req.ContentLength = size
	req.Header.Set("Content-Encoding", "gzip")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if during.Stage != domain.SyncStageReceiving || during.Upload.Expected != size {
		t.Errorf("upload during the request = %+v (%s), want the %d compressed bytes expected", during.Upload, during.Stage, size)
	}
	if after := progressOf(t, svc); after.BytesReceived != size {
		t.Errorf("bytes received = %d, want the %d bytes that arrived", after.BytesReceived, size)
	}
}

func TestSyncV2_aChunkedUploadHasNoExpectedLength(t *testing.T) {
	router, svc, _ := newRealSyncRouter(t)
	var during domain.SyncProgress
	req := partUpload(&observedBody{Reader: bytes.NewReader(encodedBackup(t, "/m")), afterFirstRead: func() { during = progressOf(t, svc) }}, "0/1")
	req.ContentLength = -1
	req.TransferEncoding = []string{"chunked"}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if during.Stage != domain.SyncStageReceiving || during.Upload.Expected != 0 {
		t.Errorf("upload during the request = %+v (%s), want an unknown length", during.Upload, during.Stage)
	}
	if after := progressOf(t, svc); after.BytesReceived != int64(len(encodedBackup(t, "/m"))) {
		t.Errorf("bytes received = %d, want the whole chunked body", after.BytesReceived)
	}
}

func TestSyncV2_aClientThatLeavesMidUploadIsDetached(t *testing.T) {
	router, svc, _ := newRealSyncRouter(t)
	upload := &observedBody{Reader: bytes.NewReader(encodedBackup(t, "/m")), afterFirstRead: func() {}, failAfter: io.ErrUnexpectedEOF}
	req := partUpload(upload, "0/2")
	req.ContentLength = 4096

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	after := progressOf(t, svc)
	if after.Stage != domain.SyncStageWaiting || after.Upload != (domain.SyncProgressUpload{}) || *after.Parts != (domain.SyncProgressParts{Total: 2}) || after.BytesReceived != 0 {
		t.Errorf("progress = %+v parts %+v, want waiting with nothing in flight, no part done and no bytes accepted", after, after.Parts)
	}
}

func TestSyncV2_aClientThatLeavesMidResponseDoesNotCountItsPart(t *testing.T) {
	router, svc, _ := newRealSyncRouter(t)
	rec := &observedWriter{ResponseRecorder: httptest.NewRecorder(), writeErr: errors.New("broken pipe")}

	router.ServeHTTP(rec, partUpload(bytes.NewReader(encodedBackup(t, "/m")), "0/1"))

	after := progressOf(t, svc)
	if after.Stage != domain.SyncStageWaiting || *after.Parts != (domain.SyncProgressParts{Total: 1}) {
		t.Errorf("progress = %+v parts %+v, want waiting with the unanswered part not counted", after, after.Parts)
	}
}

func TestSyncV2_aRejectedMergeDoesNotCountItsPart(t *testing.T) {
	router, svc, _ := newRealSyncRouter(t)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, partUpload(strings.NewReader("not a backup"), "0/2"))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	after := progressOf(t, svc)
	if after.Stage != domain.SyncStageWaiting || *after.Parts != (domain.SyncProgressParts{Total: 2}) {
		t.Errorf("progress = %+v, want the sync waiting with no part done", after)
	}
}

func TestSyncV2_aBadHeaderStillEndsTheRequest(t *testing.T) {
	mock := &mockSyncService{}

	rec := partRequest(t, mock, map[string]string{"X-Sync-Part": "0/2"})

	if rec.Code != http.StatusBadRequest || len(mock.observed) != 1 || mock.observedFinished != 1 {
		t.Errorf("status %d, observed %d, finished %d, want a 400 whose one request was ended", rec.Code, len(mock.observed), mock.observedFinished)
	}
}

func TestSyncHandler_theOldMethodIsNotTracked(t *testing.T) {
	router, svc, _ := newRealSyncRouter(t)
	req := httptest.NewRequest(http.MethodPut, "/content", bytes.NewReader(encodedBackup(t, "/m")))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "old-phone")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if open, err := svc.SyncProgress(context.Background(), "key1"); err != nil || len(open) != 0 {
		t.Errorf("progress = %+v, %v, want nothing for a v1 upload", open, err)
	}
}
