package http

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"github.com/SyncYomi/SyncYomi/internal/sync"
	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
)

type mockSyncService struct {
	// v1
	snapshot    *sync.Snapshot
	snapshotErr error
	putEtag     string
	putErr      error
	putData     []byte
	putIfMatch  string
	putDevice   domain.DeviceInfo
	// v2
	mergeResp      *sync.MergeResponse
	mergeErr       error
	mergeReq       *sync.MergeRequest
	reportEventErr error

	deleteReq     []merge.Tombstone
	deleteDevice  domain.DeviceInfo
	deleteAPIKey  string
	deleteApplied int
	deleteErr     error

	reportedDevice domain.DeviceInfo
	accessDevice   domain.DeviceInfo
	accessWrite    bool
	accessProto    string
	accessCalls    int

	adminErr    error
	history     []domain.SyncHistoryEntry
	historyData []byte
	devices     []domain.SyncDevice
	deletedID   int
	// deletedDeviceID is the device_id the handler handed DeleteDevice
	deletedDeviceID string
	status          *domain.SyncStatus
	restoreEtag     *string
	// restoreIfMatch is the If-Match header the restore handler forwarded
	restoreIfMatch string
	contentEtag    string

	// the context each method was handed, sampled at call time: a handler cancels its
	// detached context when it returns, so a test cannot inspect the live context later
	mergeCtx        ctxSnapshot
	deleteItemsCtx  ctxSnapshot
	snapshotCtx     ctxSnapshot
	getContentCtx   ctxSnapshot
	putCtx          ctxSnapshot
	restoreCtx      ctxSnapshot
	deleteDeviceCtx ctxSnapshot
}

// ctxSnapshot is how one service method saw its context: called, the error at call time and
// whether it carried a deadline.
type ctxSnapshot struct {
	called   bool
	err      error
	deadline bool
}

func snapshotCtx(ctx context.Context) ctxSnapshot {
	if ctx == nil {
		return ctxSnapshot{}
	}
	_, hasDeadline := ctx.Deadline()
	return ctxSnapshot{called: true, err: ctx.Err(), deadline: hasDeadline}
}

func (m *mockSyncService) Merge(ctx context.Context, req sync.MergeRequest) (*sync.MergeResponse, error) {
	m.mergeCtx = snapshotCtx(ctx)
	m.mergeReq = &req
	if m.mergeErr != nil {
		return nil, m.mergeErr
	}
	return m.mergeResp, nil
}

func (m *mockSyncService) DeleteItems(ctx context.Context, apiKey string, dev domain.DeviceInfo, tombstones []merge.Tombstone) (int, error) {
	m.deleteItemsCtx = snapshotCtx(ctx)
	m.deleteReq, m.deleteDevice, m.deleteAPIKey = tombstones, dev, apiKey
	if m.deleteErr != nil {
		return 0, m.deleteErr
	}
	return m.deleteApplied, nil
}

func (m *mockSyncService) Snapshot(ctx context.Context, apiKey string, cursor int64) (*sync.Snapshot, error) {
	m.snapshotCtx = snapshotCtx(ctx)
	if m.snapshotErr != nil {
		return nil, m.snapshotErr
	}
	return m.snapshot, nil
}

func (m *mockSyncService) GetContent(ctx context.Context, apiKey string) (*sync.Snapshot, error) {
	m.getContentCtx = snapshotCtx(ctx)
	return m.Snapshot(ctx, apiKey, 0)
}

func (m *mockSyncService) PutContent(ctx context.Context, apiKey string, dev domain.DeviceInfo, ifMatch string, data []byte) (string, error) {
	m.putCtx = snapshotCtx(ctx)
	m.putData, m.putIfMatch, m.putDevice = data, ifMatch, dev
	if m.putErr != nil {
		return "", m.putErr
	}
	return m.putEtag, nil
}

func (m *mockSyncService) ReportSyncEvent(ctx context.Context, apiKey string, event string, dev domain.DeviceInfo, detailMessage string) error {
	m.reportedDevice = dev
	return m.reportEventErr
}

func (m *mockSyncService) RecordContentAccess(ctx context.Context, apiKey string, dev domain.DeviceInfo, write bool, protocol string) {
	m.accessDevice = dev
	m.accessWrite = write
	m.accessProto = protocol
	m.accessCalls++
}

func (m *mockSyncService) ListHistory(ctx context.Context, apiKey string) ([]domain.SyncHistoryEntry, error) {
	return m.history, m.adminErr
}

func (m *mockSyncService) RestoreHistory(ctx context.Context, apiKey string, id int, ifMatch string) (*string, error) {
	m.restoreCtx = snapshotCtx(ctx)
	m.restoreIfMatch = ifMatch
	if m.adminErr != nil {
		return nil, m.adminErr
	}
	if m.restoreEtag == nil {
		return nil, domain.ErrNotFound
	}
	return m.restoreEtag, nil
}

func (m *mockSyncService) ContentETag(ctx context.Context, apiKey string) (string, error) {
	if m.adminErr != nil {
		return "", m.adminErr
	}
	return m.contentEtag, nil
}

func (m *mockSyncService) ListDevices(ctx context.Context, apiKey string) ([]domain.SyncDevice, error) {
	return m.devices, m.adminErr
}

func (m *mockSyncService) DeleteDevice(ctx context.Context, apiKey string, id int, deviceID string) error {
	m.deleteDeviceCtx = snapshotCtx(ctx)
	if m.adminErr != nil {
		return m.adminErr
	}
	m.deletedID = id
	m.deletedDeviceID = deviceID
	return nil
}

func (m *mockSyncService) GetHistoryData(ctx context.Context, apiKey string, id int) ([]byte, error) {
	if m.adminErr != nil {
		return nil, m.adminErr
	}
	if m.historyData == nil {
		return nil, domain.ErrNotFound
	}
	return m.historyData, nil
}

func (m *mockSyncService) GetStatus(ctx context.Context, apiKey string) (*domain.SyncStatus, error) {
	return m.status, m.adminErr
}

func (m *mockSyncService) Flush() {}

func newRouter(mock *mockSyncService, maxBody int64) *chi.Mux {
	r := chi.NewRouter()
	r.Route("/", func(r chi.Router) {
		newSyncHandler(encoder{}, zerolog.Nop(), mock, maxBody).Routes(r)
	})
	return r
}

func encodedBackup(t *testing.T, urls ...string) []byte {
	t.Helper()
	b := &pb.Backup{}
	for _, u := range urls {
		b.BackupManga = append(b.BackupManga, &pb.BackupManga{Source: 1, Url: u})
	}
	data, err := backup.Encode(b)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestSyncHandler_getContent(t *testing.T) {
	tests := []struct {
		name        string
		ifNoneMatch string
		mock        *mockSyncService
		wantStatus  int
		wantETag    string
		wantBody    string
	}{
		{name: "no data returns 404", mock: &mockSyncService{snapshotErr: sync.ErrNoData}, wantStatus: http.StatusNotFound},
		{name: "returns data and etag", mock: &mockSyncService{snapshot: &sync.Snapshot{Data: []byte("sync-payload"), ETag: "seq=1"}}, wantStatus: http.StatusOK, wantETag: "seq=1", wantBody: "sync-payload"},
		{name: "304 when If-None-Match matches", ifNoneMatch: "seq=1", mock: &mockSyncService{snapshot: &sync.Snapshot{Data: []byte("x"), ETag: "seq=1"}}, wantStatus: http.StatusNotModified},
		{name: "200 when If-None-Match differs", ifNoneMatch: "uuid=old", mock: &mockSyncService{snapshot: &sync.Snapshot{Data: []byte("x"), ETag: "seq=1"}}, wantStatus: http.StatusOK, wantETag: "seq=1"},
		{name: "500 on error", mock: &mockSyncService{snapshotErr: errors.New("db")}, wantStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/content", nil)
			req.Header.Set("X-API-Token", "key1")
			if tt.ifNoneMatch != "" {
				req.Header.Set("If-None-Match", tt.ifNoneMatch)
			}
			rec := httptest.NewRecorder()
			newRouter(tt.mock, 0).ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %v, want %v", rec.Code, tt.wantStatus)
			}
			if tt.wantETag != "" && rec.Header().Get("ETag") != tt.wantETag {
				t.Errorf("ETag = %q, want %q", rec.Header().Get("ETag"), tt.wantETag)
			}
			if tt.wantBody != "" && rec.Body.String() != tt.wantBody {
				t.Errorf("body = %q, want %q", rec.Body.String(), tt.wantBody)
			}
			if rec.Header().Get("Deprecation") != "true" {
				t.Error("v1 response lacks Deprecation header")
			}
		})
	}
}

func TestSyncHandler_putContent(t *testing.T) {
	tests := []struct {
		name       string
		ifMatch    string
		mock       *mockSyncService
		wantStatus int
		wantETag   string
	}{
		{name: "put returns new etag", mock: &mockSyncService{putEtag: "uuid=abc"}, wantStatus: http.StatusOK, wantETag: "uuid=abc"},
		{name: "412 on etag mismatch", ifMatch: "uuid=stale", mock: &mockSyncService{putErr: sync.ErrPreconditionFailed}, wantStatus: http.StatusPreconditionFailed},
		{name: "500 on error", mock: &mockSyncService{putErr: errors.New("db")}, wantStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, "/content", bytes.NewReader([]byte("payload")))
			req.Header.Set("X-API-Token", "key1")
			if tt.ifMatch != "" {
				req.Header.Set("If-Match", tt.ifMatch)
			}
			rec := httptest.NewRecorder()
			newRouter(tt.mock, 0).ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %v, want %v", rec.Code, tt.wantStatus)
			}
			if rec.Header().Get("ETag") != tt.wantETag {
				t.Errorf("ETag = %q, want %q", rec.Header().Get("ETag"), tt.wantETag)
			}
			if tt.ifMatch != "" && tt.mock.putIfMatch != tt.ifMatch {
				t.Errorf("If-Match passed = %q", tt.mock.putIfMatch)
			}
		})
	}
}

func TestSyncHandler_putContentBodyLimit(t *testing.T) {
	r := newRouter(&mockSyncService{putEtag: "seq=1"}, 16)

	send := func(body []byte, gzipped bool) int {
		req := httptest.NewRequest(http.MethodPut, "/content", bytes.NewReader(body))
		req.Header.Set("X-API-Token", "key1")
		if gzipped {
			req.Header.Set("Content-Encoding", "gzip")
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}
	if got := send(make([]byte, 16), false); got != http.StatusOK {
		t.Errorf("under limit = %d", got)
	}
	if got := send(make([]byte, 17), false); got != http.StatusRequestEntityTooLarge {
		t.Errorf("over limit = %d", got)
	}
	if got := send(gzipBytes(t, make([]byte, 1024)), true); got != http.StatusRequestEntityTooLarge {
		t.Errorf("inflated over limit = %d", got)
	}
}

func TestSyncHandler_putContentGzip(t *testing.T) {
	mock := &mockSyncService{putEtag: "seq=1"}
	req := httptest.NewRequest(http.MethodPut, "/content", bytes.NewReader(gzipBytes(t, []byte("plain-payload"))))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("Content-Encoding", "gzip")
	rec := httptest.NewRecorder()
	newRouter(mock, 0).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %v", rec.Code)
	}
	if !bytes.Equal(mock.putData, []byte("plain-payload")) {
		t.Errorf("stored = %q", mock.putData)
	}
}

func TestSyncHandler_deviceHeaders(t *testing.T) {
	mock := &mockSyncService{putEtag: "seq=1"}
	r := newRouter(mock, 0)

	req := httptest.NewRequest(http.MethodPut, "/content", bytes.NewReader([]byte("x")))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "dev-1")
	req.Header.Set("X-Device-Name", "Phone")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %v", rec.Code)
	}
	want := domain.DeviceInfo{ID: "dev-1", Name: "Phone"}
	if mock.putDevice != want || mock.accessDevice != want || !mock.accessWrite {
		t.Errorf("device put=%+v access=%+v write=%v", mock.putDevice, mock.accessDevice, mock.accessWrite)
	}

	body, _ := json.Marshal(map[string]string{"event": "SYNC_SUCCESS", "device_id": "dev-2", "device_name": "Tablet"})
	req = httptest.NewRequest(http.MethodPost, "/event", bytes.NewReader(body))
	req.Header.Set("X-API-Token", "key1")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("event status = %v", rec.Code)
	}
	if mock.reportedDevice != (domain.DeviceInfo{ID: "dev-2", Name: "Tablet"}) {
		t.Errorf("event device = %+v", mock.reportedDevice)
	}
}

func TestSyncHandler_reportEvent(t *testing.T) {
	tests := []struct {
		name       string
		apiKeyIn   string
		body       any
		mock       *mockSyncService
		wantStatus int
		wantBody   string
	}{
		{name: "401 when no API key", body: map[string]string{"event": "SYNC_STARTED"}, mock: &mockSyncService{}, wantStatus: http.StatusUnauthorized},
		{name: "400 when invalid JSON", apiKeyIn: "header", body: "not json", mock: &mockSyncService{}, wantStatus: http.StatusBadRequest},
		{name: "400 when event missing", apiKeyIn: "header", body: map[string]string{}, mock: &mockSyncService{}, wantStatus: http.StatusBadRequest, wantBody: "event is required"},
		{name: "400 when invalid event", apiKeyIn: "header", body: map[string]string{"event": "INVALID_EVENT"}, mock: &mockSyncService{reportEventErr: sync.ErrInvalidSyncEvent}, wantStatus: http.StatusBadRequest, wantBody: "invalid sync event"},
		{name: "204 with header API key", apiKeyIn: "header", body: map[string]string{"event": "SYNC_STARTED"}, mock: &mockSyncService{}, wantStatus: http.StatusNoContent},
		{name: "204 with query API key", apiKeyIn: "query", body: map[string]string{"event": "SYNC_SUCCESS", "device_name": "My Phone"}, mock: &mockSyncService{}, wantStatus: http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var bodyBytes []byte
			switch b := tt.body.(type) {
			case string:
				bodyBytes = []byte(b)
			default:
				bodyBytes, _ = json.Marshal(b)
			}
			req := httptest.NewRequest(http.MethodPost, "/event", bytes.NewReader(bodyBytes))
			req.Header.Set("Content-Type", "application/json")
			switch tt.apiKeyIn {
			case "header":
				req.Header.Set("X-API-Token", "key1")
			case "query":
				req.URL.RawQuery = "apikey=key1"
			}
			rec := httptest.NewRecorder()
			newRouter(tt.mock, 0).ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %v, want %v", rec.Code, tt.wantStatus)
			}
			if tt.wantBody != "" && !bytes.Contains(rec.Body.Bytes(), []byte(tt.wantBody)) {
				t.Errorf("body %q does not contain %q", rec.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestSyncHandler_adminRoutes(t *testing.T) {
	newAdmin := func(mock *mockSyncService) *chi.Mux {
		r := chi.NewRouter()
		r.Route("/", func(r chi.Router) {
			newSyncHandler(encoder{}, zerolog.Nop(), mock, 0).AdminRoutes(r)
		})
		return r
	}

	t.Run("status 404 when unknown", func(t *testing.T) {
		rec := httptest.NewRecorder()
		newAdmin(&mockSyncService{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/key1/status", nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %v", rec.Code)
		}
	})

	t.Run("status returns json", func(t *testing.T) {
		rec := httptest.NewRecorder()
		newAdmin(&mockSyncService{status: &domain.SyncStatus{LastStatus: "success", DataSize: 42}}).
			ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/key1/status", nil))
		var got domain.SyncStatus
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.LastStatus != "success" || got.DataSize != 42 {
			t.Errorf("status = %v body = %+v err = %v", rec.Code, got, err)
		}
	})

	t.Run("devices and history return arrays", func(t *testing.T) {
		mock := &mockSyncService{devices: []domain.SyncDevice{{DeviceID: "d1"}}, history: []domain.SyncHistoryEntry{{ID: 7}}}
		for _, path := range []string{"/key1/devices", "/key1/history"} {
			rec := httptest.NewRecorder()
			newAdmin(mock).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK || !bytes.HasPrefix(bytes.TrimSpace(rec.Body.Bytes()), []byte("[")) {
				t.Errorf("%s = %v %q", path, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("delete device", func(t *testing.T) {
		for _, tc := range []struct {
			path     string
			mock     *mockSyncService
			want     int
			wantBody string
		}{
			{"/key1/devices/3", &mockSyncService{}, http.StatusBadRequest, "device_id is required"},
			{"/key1/devices/3?device_id=", &mockSyncService{}, http.StatusBadRequest, "device_id is required"},
			{"/key1/devices/abc?device_id=d1", &mockSyncService{}, http.StatusBadRequest, "invalid device id"},
			{"/key1/devices/3?device_id=d1", &mockSyncService{}, http.StatusNoContent, ""},
			{"/key1/devices/9?device_id=d1", &mockSyncService{adminErr: domain.ErrNotFound}, http.StatusNotFound, "no device with this id and device_id"},
		} {
			rec := httptest.NewRecorder()
			newAdmin(tc.mock).ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, tc.path, nil))
			if rec.Code != tc.want {
				t.Errorf("%s = %v, want %v", tc.path, rec.Code, tc.want)
			}
			if tc.want == http.StatusNoContent && tc.mock.deletedDeviceID != "d1" {
				t.Errorf("%s deleted device_id = %q, want d1", tc.path, tc.mock.deletedDeviceID)
			}
			// every refusal carries a message: the UI shows it instead of a generic restore error
			if tc.wantBody != "" && !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Errorf("%s body = %q, want it to contain %q", tc.path, rec.Body.String(), tc.wantBody)
			}
		}
	})

	t.Run("content etag", func(t *testing.T) {
		rec := httptest.NewRecorder()
		newAdmin(&mockSyncService{contentEtag: "seq=9"}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/key1/content-etag", nil))
		var got map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got["etag"] != "seq=9" {
			t.Errorf("content-etag = %v body = %q err = %v", rec.Code, rec.Body.String(), err)
		}
	})

	t.Run("download history", func(t *testing.T) {
		gz := gzipBytes(t, []byte("backup"))
		for _, tc := range []struct {
			path     string
			mock     *mockSyncService
			want     int
			wantName string
		}{
			{"/key1/history/1/download", &mockSyncService{historyData: gz}, http.StatusOK, `filename="sync-history-1.tachibk"`},
			{"/key1/history/1/download", &mockSyncService{historyData: []byte("raw")}, http.StatusOK, `filename="sync-history-1.bin"`},
			{"/key1/history/2/download", &mockSyncService{}, http.StatusNotFound, ""},
			{"/key1/history/abc/download", &mockSyncService{}, http.StatusBadRequest, ""},
		} {
			rec := httptest.NewRecorder()
			newAdmin(tc.mock).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != tc.want {
				t.Errorf("%s = %v, want %v", tc.path, rec.Code, tc.want)
			}
			if tc.wantName != "" && !strings.Contains(rec.Header().Get("Content-Disposition"), tc.wantName) {
				t.Errorf("%s disposition = %q, want %q", tc.path, rec.Header().Get("Content-Disposition"), tc.wantName)
			}
			if tc.want == http.StatusOK && !bytes.Equal(rec.Body.Bytes(), tc.mock.historyData) {
				t.Errorf("%s body mismatch", tc.path)
			}
		}
	})

	t.Run("restore", func(t *testing.T) {
		const etag = "seq=8"
		for _, tc := range []struct {
			path     string
			ifMatch  string
			mock     *mockSyncService
			want     int
			wantFwd  string
			wantBody string
		}{
			{"/key1/history/1/restore", "", &mockSyncService{}, http.StatusBadRequest, "", "If-Match"},
			{"/key1/history/1/restore", etag, &mockSyncService{}, http.StatusNotFound, "", "unknown history entry"},
			{"/key1/history/abc/restore", etag, &mockSyncService{}, http.StatusBadRequest, "", "invalid history id"},
			{"/key1/history/1/restore", etag, &mockSyncService{restoreEtag: strPtr("seq=9")}, http.StatusOK, etag, ""},
			{"/key1/history/1/restore", etag, &mockSyncService{adminErr: sync.ErrPreconditionFailed}, http.StatusPreconditionFailed, "", "sync data changed"},
			{"/key1/history/1/restore", etag, &mockSyncService{adminErr: sync.ErrBadPayload}, http.StatusUnprocessableEntity, "", "not a valid backup"},
		} {
			req := httptest.NewRequest(http.MethodPost, tc.path, nil)
			if tc.ifMatch != "" {
				req.Header.Set("If-Match", tc.ifMatch)
			}
			rec := httptest.NewRecorder()
			newAdmin(tc.mock).ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Errorf("%s = %v, want %v", tc.path, rec.Code, tc.want)
			}
			if tc.wantFwd != "" && tc.mock.restoreIfMatch != tc.wantFwd {
				t.Errorf("%s forwarded If-Match = %q, want %q", tc.path, tc.mock.restoreIfMatch, tc.wantFwd)
			}
			if tc.wantBody != "" && !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Errorf("%s body = %q, want it to contain %q", tc.path, rec.Body.String(), tc.wantBody)
			}
		}
	})
}

func gzipBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func strPtr(s string) *string { return &s }
