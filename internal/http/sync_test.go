package http

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	snapshot       *sync.Snapshot
	snapshotErr    error
	putEtag        string
	putErr         error
	putData        []byte
	putIfMatch     string
	putDevice      domain.DeviceInfo
	mergeResp      *sync.MergeResponse
	mergeErr       error
	mergeReq       *sync.MergeRequest
	reportEventErr error

	deleteReq     []merge.Tombstone
	deleteDevice  domain.DeviceInfo
	deleteAPIKey  string
	deleteApplied int
	deleteErr     error

	suggestedParts    int
	suggestedPartsErr error
	suggestedPartsKey string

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
	renameKey   string
	renameID    int
	renameName  string
	renameCalls int
	status      *domain.SyncStatus
	restoreEtag *string

	mergePanics      bool
	observed         []domain.DeviceInfo
	observedFinished int
	logKey           string
	logQuery         domain.SyncLogQuery
	logPage          *domain.SyncLogPage

	progress    []domain.SyncProgress
	progressKey string

	clientKeys []string
}

func (m *mockSyncService) TrackSyncRequest(apiKey string, dev domain.DeviceInfo) *sync.RequestProgress {
	return sync.UntrackedRequest(m.ObserveSyncRequest(apiKey, dev))
}

func (m *mockSyncService) ForgetKey(string) {}

func (m *mockSyncService) SyncProgress(ctx context.Context, apiKey string) ([]domain.SyncProgress, error) {
	m.progressKey = apiKey
	if m.adminErr != nil {
		return nil, m.adminErr
	}
	return m.progress, nil
}

func (m *mockSyncService) Merge(ctx context.Context, req sync.MergeRequest) (*sync.MergeResponse, error) {
	m.mergeReq = &req
	m.clientKeys = append(m.clientKeys, req.APIKey)
	if m.mergePanics {
		panic("merge panicked")
	}
	if m.mergeErr != nil {
		return nil, m.mergeErr
	}
	return m.mergeResp, nil
}

func (m *mockSyncService) DeleteItems(ctx context.Context, apiKey string, dev domain.DeviceInfo, tombstones []merge.Tombstone) (int, error) {
	m.deleteReq, m.deleteDevice, m.deleteAPIKey = tombstones, dev, apiKey
	m.clientKeys = append(m.clientKeys, apiKey)
	if m.deleteErr != nil {
		return 0, m.deleteErr
	}
	return m.deleteApplied, nil
}

func (m *mockSyncService) SuggestedParts(ctx context.Context, apiKey string) (int, error) {
	m.suggestedPartsKey = apiKey
	m.clientKeys = append(m.clientKeys, apiKey)
	return m.suggestedParts, m.suggestedPartsErr
}

func (m *mockSyncService) Snapshot(ctx context.Context, apiKey string, cursor int64) (*sync.Snapshot, error) {
	m.clientKeys = append(m.clientKeys, apiKey)
	if m.snapshotErr != nil {
		return nil, m.snapshotErr
	}
	return m.snapshot, nil
}

func (m *mockSyncService) GetContent(ctx context.Context, apiKey string) (*sync.Snapshot, error) {
	return m.Snapshot(ctx, apiKey, 0)
}

func (m *mockSyncService) PutContent(ctx context.Context, apiKey string, dev domain.DeviceInfo, ifMatch string, data []byte) (string, error) {
	m.putData, m.putIfMatch, m.putDevice = data, ifMatch, dev
	m.clientKeys = append(m.clientKeys, apiKey)
	if m.putErr != nil {
		return "", m.putErr
	}
	return m.putEtag, nil
}

func (m *mockSyncService) ReportSyncEvent(ctx context.Context, apiKey string, event string, dev domain.DeviceInfo, detailMessage string) error {
	m.reportedDevice = dev
	m.clientKeys = append(m.clientKeys, apiKey)
	return m.reportEventErr
}

func (m *mockSyncService) RecordContentAccess(ctx context.Context, apiKey string, dev domain.DeviceInfo, write bool, protocol string) {
	m.accessDevice = dev
	m.clientKeys = append(m.clientKeys, apiKey)
	m.accessWrite = write
	m.accessProto = protocol
	m.accessCalls++
}

func (m *mockSyncService) ListHistory(ctx context.Context, apiKey string) ([]domain.SyncHistoryEntry, error) {
	return m.history, m.adminErr
}

func (m *mockSyncService) RestoreHistory(ctx context.Context, apiKey string, id int) (*string, error) {
	if m.adminErr != nil {
		return nil, m.adminErr
	}
	if m.restoreEtag == nil {
		return nil, domain.ErrNotFound
	}
	return m.restoreEtag, nil
}

func (m *mockSyncService) ListDevices(ctx context.Context, apiKey string) ([]domain.SyncDevice, error) {
	return m.devices, m.adminErr
}

func (m *mockSyncService) DeleteDevice(ctx context.Context, apiKey string, id int) error {
	if m.adminErr != nil {
		return m.adminErr
	}
	m.deletedID = id
	return nil
}

func (m *mockSyncService) RenameDevice(ctx context.Context, apiKey string, id int, name string) (*domain.SyncDevice, error) {
	m.renameCalls++
	m.renameKey, m.renameID, m.renameName = apiKey, id, name
	if m.adminErr != nil {
		return nil, m.adminErr
	}
	return &domain.SyncDevice{ID: id, DeviceID: "d1", DeviceName: "Phone", DisplayName: name, AppName: "TachiyomiSY", AppVersion: "1.12.0"}, nil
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

func (m *mockSyncService) Close() {}

func (m *mockSyncService) ObserveSyncRequest(apiKey string, dev domain.DeviceInfo) func() {
	m.observed = append(m.observed, dev)
	m.clientKeys = append(m.clientKeys, apiKey)
	return func() { m.observedFinished++ }
}

func (m *mockSyncService) ListSyncLog(ctx context.Context, apiKey string, query domain.SyncLogQuery) (*domain.SyncLogPage, error) {
	m.logKey, m.logQuery = apiKey, query
	if m.adminErr != nil {
		return nil, m.adminErr
	}
	return m.logPage, nil
}

func newRouter(mock *mockSyncService, maxBody int64) *chi.Mux {
	return newRouterWithInflatedLimit(mock, maxBody, 0)
}

func newRouterWithInflatedLimit(mock *mockSyncService, maxBody, maxInflated int64) *chi.Mux {
	r := chi.NewRouter()
	r.Route("/", func(r chi.Router) {
		newSyncHandler(encoder{}, zerolog.Nop(), mock, maxBody, maxInflated).Routes(r)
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
			newSyncHandler(encoder{}, zerolog.Nop(), mock, 0, 0).AdminRoutes(r)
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
			path string
			mock *mockSyncService
			want int
		}{
			{"/key1/devices/3", &mockSyncService{}, http.StatusNoContent},
			{"/key1/devices/abc", &mockSyncService{}, http.StatusBadRequest},
			{"/key1/devices/9", &mockSyncService{adminErr: domain.ErrNotFound}, http.StatusNotFound},
		} {
			rec := httptest.NewRecorder()
			newAdmin(tc.mock).ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, tc.path, nil))
			if rec.Code != tc.want {
				t.Errorf("%s = %v, want %v", tc.path, rec.Code, tc.want)
			}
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
		for _, tc := range []struct {
			path string
			mock *mockSyncService
			want int
		}{
			{"/key1/history/1/restore", &mockSyncService{}, http.StatusNotFound},
			{"/key1/history/abc/restore", &mockSyncService{}, http.StatusBadRequest},
			{"/key1/history/1/restore", &mockSyncService{restoreEtag: strPtr("seq=9")}, http.StatusOK},
			{"/key1/history/1/restore", &mockSyncService{adminErr: sync.ErrBadPayload}, http.StatusUnprocessableEntity},
		} {
			rec := httptest.NewRecorder()
			newAdmin(tc.mock).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, tc.path, nil))
			if rec.Code != tc.want {
				t.Errorf("%s = %v, want %v", tc.path, rec.Code, tc.want)
			}
		}
	})
}

func TestSyncHandler_restoreOversizedHistoryEntry(t *testing.T) {
	mock := &mockSyncService{adminErr: fmt.Errorf("%w: %w", sync.ErrBadPayload, backup.ErrTooLarge)}
	r := chi.NewRouter()
	newSyncHandler(encoder{}, zerolog.Nop(), mock, 0, 0).AdminRoutes(r)
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/key1/history/1/restore", nil))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %v, want 422", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "history entry is larger than the configured sync limit") {
		t.Errorf("body = %s", rec.Body.String())
	}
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

func TestSyncRoutes_UseTheKeySentInTheQuery(t *testing.T) {
	routes := []struct {
		method, path string
		body         func(t *testing.T) []byte
		wantCalls    int
	}{
		{http.MethodGet, "/content", nil, 2},
		{http.MethodPut, "/content", func(t *testing.T) []byte { return encodedBackup(t, "/a") }, 2},
		{http.MethodPost, "/event", func(*testing.T) []byte { return []byte(`{"event":"SYNC_STARTED"}`) }, 1},
		{http.MethodGet, "/v2/capabilities", nil, 2},
		{http.MethodPost, "/v2/merge", func(t *testing.T) []byte { return encodedBackup(t, "/a") }, 3},
		{http.MethodPost, "/v2/deletions", func(*testing.T) []byte { return []byte(`{"items":[{"kind":"manga","key":"m","at":1}]}`) }, 2},
		{http.MethodGet, "/v2/snapshot", nil, 3},
	}
	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			mock := &mockSyncService{mergeResp: &sync.MergeResponse{}, snapshot: &sync.Snapshot{Data: []byte("library")}}
			var body []byte
			if route.body != nil {
				body = route.body(t)
			}
			req := httptest.NewRequest(route.method, route.path+"?apikey=query-key", bytes.NewReader(body))
			req.Header.Set(headerDeviceID, "d1")
			rec := httptest.NewRecorder()

			newRouter(mock, 0).ServeHTTP(rec, req)

			if rec.Code >= http.StatusBadRequest {
				t.Fatalf("status = %v, want the request served", rec.Code)
			}
			if len(mock.clientKeys) != route.wantCalls {
				t.Errorf("service calls carrying a key = %d, want %d", len(mock.clientKeys), route.wantCalls)
			}
			for _, key := range mock.clientKeys {
				if key != "query-key" {
					t.Errorf("service called with keys %q, want every call filed under query-key", mock.clientKeys)
					break
				}
			}
		})
	}
}
