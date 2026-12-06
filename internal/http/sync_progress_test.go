package http

import (
	"bytes"
	"context"
	"encoding/json"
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
		Parts: &domain.SyncProgressParts{Done: 2, Total: 8}, Bytes: domain.SyncProgressBytes{Received: 26 << 20, Expected: 70 << 20},
		BytesReceived: 40 << 20, UploadedItems: 1200, SentItems: 3, StartedAt: started, LastActivityAt: started.Add(12 * time.Second),
	}
	phone := domain.SyncProgress{
		DeviceID: "phone-1", DeviceName: "Pixel", Kind: domain.SyncLogKindDelta, Stage: domain.SyncStageWaiting,
		StartedAt: started.Add(time.Second), LastActivityAt: started.Add(2 * time.Second),
	}
	const tabletJSON = `{"device_id":"tab-1","device_name":"Galaxy Tab S9","kind":"full","stage":"receiving","parts":{"done":2,"total":8},
		"bytes":{"received":27262976,"expected":73400320},"bytes_received":41943040,"uploaded_items":1200,"sent_items":3,
		"started_at":"2026-12-07T14:25:00Z","last_activity_at":"2026-12-07T14:25:12Z"}`
	const phoneJSON = `{"device_id":"phone-1","device_name":"Pixel","kind":"delta","stage":"waiting","parts":null,
		"bytes":{"received":0,"expected":0},"bytes_received":0,"uploaded_items":0,"sent_items":0,
		"started_at":"2026-12-07T14:25:01Z","last_activity_at":"2026-12-07T14:25:02Z"}`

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

func TestSyncV2_mergeTellsTheTrackerWhatIsBeingUploaded(t *testing.T) {
	body := encodedBackup(t, "/m")
	mock := &mockSyncService{mergeResp: &sync.MergeResponse{Backup: nil}}

	partRequest(t, mock, map[string]string{"X-Sync-Full": "true", "X-Sync-Part": "2/4"})

	want := sync.UploadInfo{Full: true, Part: &sync.Part{Index: 2, Count: 4}, ExpectedBytes: int64(len(body))}
	got := mock.tracked
	if got == nil || got.Full != want.Full || got.Part == nil || *got.Part != *want.Part || got.ExpectedBytes != want.ExpectedBytes {
		t.Errorf("tracked upload = %+v, want %+v with part %+v", got, want, want.Part)
	}
	if mock.trackedDevice.ID != "d" {
		t.Errorf("tracked device = %+v, want d", mock.trackedDevice)
	}
}

type observedBody struct {
	io.Reader
	afterFirstRead func()
}

func (b *observedBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p[:min(len(p), 1<<10)])
	if b.afterFirstRead != nil {
		b.afterFirstRead()
		b.afterFirstRead = nil
	}
	return n, err
}

func TestSyncV2_mergeShowsItsProgressWhileItRuns(t *testing.T) {
	router, svc, _ := newRealSyncRouter(t)
	ctx := context.Background()
	body := encodedBackup(t, "/m")
	var during []domain.SyncProgress
	observed := &observedBody{Reader: bytes.NewReader(body), afterFirstRead: func() { during, _ = svc.SyncProgress(ctx, "key1") }}
	req := httptest.NewRequest(http.MethodPost, "/v2/merge", observed)
	req.ContentLength = int64(len(body))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "phone")
	req.Header.Set("X-Device-Name", "Pixel")
	req.Header.Set("X-Sync-Full", "true")
	req.Header.Set("X-Sync-Part", "0/1")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	if len(during) != 1 || during[0].Stage != domain.SyncStageReceiving || during[0].Kind != domain.SyncLogKindFull ||
		during[0].Bytes.Expected != int64(len(body)) || during[0].Parts == nil || *during[0].Parts != (domain.SyncProgressParts{Total: 1}) {
		t.Errorf("progress during the upload = %+v, want a full sync receiving its only part of %d bytes", during, len(body))
	}
	after, err := svc.SyncProgress(ctx, "key1")
	if err != nil || len(after) != 1 {
		t.Fatalf("progress after the request = %+v, %v, want the open sync", after, err)
	}
	if got := after[0]; got.Stage != domain.SyncStageWaiting || *got.Parts != (domain.SyncProgressParts{Done: 1, Total: 1}) || got.BytesReceived != int64(len(body)) {
		t.Errorf("progress after the request = %+v parts %+v, want waiting with its part done and %d bytes", got, got.Parts, len(body))
	}
}

func TestSyncV2_aRejectedMergeDoesNotCountItsPart(t *testing.T) {
	router, svc, _ := newRealSyncRouter(t)
	req := httptest.NewRequest(http.MethodPost, "/v2/merge", strings.NewReader("not a backup"))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "phone")
	req.Header.Set("X-Sync-Full", "true")
	req.Header.Set("X-Sync-Part", "0/2")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	after, err := svc.SyncProgress(context.Background(), "key1")
	if err != nil || len(after) != 1 || after[0].Stage != domain.SyncStageWaiting || *after[0].Parts != (domain.SyncProgressParts{Total: 2}) {
		t.Errorf("progress = %+v, %v, want the sync waiting with no part done", after, err)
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
