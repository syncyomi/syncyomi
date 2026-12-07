package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/sync"
)

func getSyncLog(mock *mockSyncService, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	newAdminRouter(mock).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestSyncHandler_listSyncLog(t *testing.T) {
	started := time.Date(2026, 12, 7, 14, 25, 0, 0, time.UTC)
	next := int64(41)
	mock := &mockSyncService{logPage: &domain.SyncLogPage{
		Entries: []domain.SyncLogEntry{{
			ID: 42, DeviceID: "d1", DeviceName: "Kitchen tablet", Protocol: "v2", Kind: domain.SyncLogKindDelta, Status: domain.SyncLogStatusSuccess,
			StartedAt: started, FinishedAt: started.Add(8 * time.Millisecond), DurationMS: 8,
			UploadedItems: 15, SentItems: 2, BytesReceived: 2048, Changes: domain.SyncChanges{ChaptersChanged: 12, ChaptersRead: 12, MangaAdded: 2},
		}},
		NextBefore: &next,
	}}

	rec := getSyncLog(mock, "/key1/log")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	want := `{"entries":[{"id":42,"device_id":"d1","device_name":"Kitchen tablet","protocol":"v2","kind":"delta","status":"success","message":"",
		"started_at":"2026-12-07T14:25:00Z","finished_at":"2026-12-07T14:25:00.008Z","duration_ms":8,"uploaded_items":15,"sent_items":2,"bytes_received":2048,
		"changes":{"manga_added":2,"manga_changed":0,"manga_removed":0,"chapters_added":0,"chapters_changed":12,"chapters_removed":0,"chapters_read":12,
		"categories_added":0,"categories_changed":0,"categories_removed":0,"categories_renamed":0,"history_changed":0,"other_changed":0}}],"next_before":41}`
	var gotJSON, wantJSON any
	if err := json.Unmarshal(rec.Body.Bytes(), &gotJSON); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(want), &wantJSON); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(gotJSON)
	wanted, _ := json.Marshal(wantJSON)
	if !bytes.Equal(got, wanted) {
		t.Errorf("body = %s\nwant %s", got, wanted)
	}
	if wantQuery := (domain.SyncLogQuery{Limit: 25, Filter: domain.SyncLogFilterAll}); mock.logKey != "key1" || mock.logQuery != wantQuery {
		t.Errorf("service asked for %q %+v, want key1 %+v", mock.logKey, mock.logQuery, wantQuery)
	}
}

func TestSyncHandler_listSyncLogWithoutMoreRowsHasANullCursor(t *testing.T) {
	mock := &mockSyncService{logPage: &domain.SyncLogPage{Entries: []domain.SyncLogEntry{}}}

	rec := getSyncLog(mock, "/key1/log")

	if got := strings.TrimSpace(rec.Body.String()); got != `{"entries":[],"next_before":null}` {
		t.Errorf("body = %s, want an empty page with a null cursor", got)
	}
}

func TestSyncHandler_listSyncLogPassesPagingAndFilter(t *testing.T) {
	tests := []struct {
		query string
		want  domain.SyncLogQuery
	}{
		{"?limit=1", domain.SyncLogQuery{Limit: 1, Filter: domain.SyncLogFilterAll}},
		{"?limit=100&before=41", domain.SyncLogQuery{Limit: 100, Before: 41, Filter: domain.SyncLogFilterAll}},
		{"?filter=all", domain.SyncLogQuery{Limit: 25, Filter: domain.SyncLogFilterAll}},
		{"?filter=changes", domain.SyncLogQuery{Limit: 25, Filter: domain.SyncLogFilterChanges}},
		{"?filter=failed&before=7&limit=10", domain.SyncLogQuery{Limit: 10, Before: 7, Filter: domain.SyncLogFilterFailed}},
	}
	for _, tc := range tests {
		t.Run(tc.query, func(t *testing.T) {
			mock := &mockSyncService{logPage: &domain.SyncLogPage{Entries: []domain.SyncLogEntry{}}}

			rec := getSyncLog(mock, "/key1/log"+tc.query)

			if rec.Code != http.StatusOK || mock.logQuery != tc.want {
				t.Errorf("status %d, query %+v, want 200 and %+v", rec.Code, mock.logQuery, tc.want)
			}
		})
	}
}

func TestSyncHandler_listSyncLogRejectsBadParameters(t *testing.T) {
	for _, query := range []string{
		"?limit=0", "?limit=101", "?limit=-1", "?limit=abc", "?limit=1.5",
		"?before=0", "?before=-3", "?before=abc",
		"?filter=everything", "?filter=FAILED",
	} {
		t.Run(query, func(t *testing.T) {
			mock := &mockSyncService{logPage: &domain.SyncLogPage{}}

			rec := getSyncLog(mock, "/key1/log"+query)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", rec.Code)
			}
			if mock.logKey != "" {
				t.Error("the service was asked although the request was invalid")
			}
		})
	}
}

func TestSyncHandler_listSyncLogOfAnUnknownKeyIs404(t *testing.T) {
	rec := getSyncLog(&mockSyncService{adminErr: domain.ErrNotFound}, "/nobody/log")

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

func TestSyncHandler_listSyncLogFailureIs500(t *testing.T) {
	rec := getSyncLog(&mockSyncService{adminErr: assertErr{}}, "/key1/log")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
}

func TestServer_HandlerSyncLogNeedsASession(t *testing.T) {
	s := newRoutingTestServer()
	s.syncService = &mockSyncService{logPage: &domain.SyncLogPage{Entries: []domain.SyncLogEntry{}}}
	handler := s.Handler()
	const target = "/api/sync/admin/" + routingTestKey + "/log"

	t.Run("no credentials", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("api token header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("X-API-Token", routingTestKey)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("api token query", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target+"?apikey="+routingTestKey, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})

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

func TestSyncHandler_v2RequestsAreObservedAndOldMethodRequestsAreNot(t *testing.T) {
	phone := domain.DeviceInfo{ID: "dev-1", Name: "Phone"}
	tests := []struct {
		name   string
		method string
		path   string
		body   []byte
		want   []domain.DeviceInfo
	}{
		{"capabilities", http.MethodGet, "/v2/capabilities", nil, []domain.DeviceInfo{phone}},
		{"merge", http.MethodPost, "/v2/merge", encodedBackup(t, "/m"), []domain.DeviceInfo{phone}},
		{"deletions", http.MethodPost, "/v2/deletions", []byte(`{}`), []domain.DeviceInfo{phone}},
		{"snapshot", http.MethodGet, "/v2/snapshot", nil, []domain.DeviceInfo{phone}},
		{"old download", http.MethodGet, "/content", nil, nil},
		{"old upload", http.MethodPut, "/content", []byte("x"), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mock := &mockSyncService{
				snapshot: &sync.Snapshot{Data: []byte("x"), ETag: "seq=1", Cursor: 1}, putEtag: "uuid=1", suggestedParts: 1,
				mergeResp: &sync.MergeResponse{Backup: mustDecode(t, encodedBackup(t, "/m")), Cursor: 1},
			}
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewReader(tc.body))
			req.Header.Set("X-API-Token", "key1")
			req.Header.Set("X-Device-ID", "dev-1")
			req.Header.Set("X-Device-Name", "Phone")

			rec := httptest.NewRecorder()
			newRouter(mock, 0).ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
			}
			if len(mock.observed) != len(tc.want) || (len(tc.want) == 1 && mock.observed[0] != tc.want[0]) {
				t.Errorf("observed = %+v, want %+v", mock.observed, tc.want)
			}
			if mock.observedFinished != len(tc.want) {
				t.Errorf("finished observations = %d, want %d: a request must end when its handler returns", mock.observedFinished, len(tc.want))
			}
		})
	}
}

func TestSyncHandler_mergeReportsTheBytesItReceived(t *testing.T) {
	body := encodedBackup(t, "/m")
	mock := &mockSyncService{mergeResp: &sync.MergeResponse{Backup: mustDecode(t, body), Cursor: 1}}
	req := httptest.NewRequest(http.MethodPost, "/v2/merge", bytes.NewReader(body))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "dev-1")

	newRouter(mock, 0).ServeHTTP(httptest.NewRecorder(), req)

	if mock.mergeReq == nil || mock.mergeReq.BodyBytes != int64(len(body)) {
		t.Errorf("merge request = %+v, want %d body bytes", mock.mergeReq, len(body))
	}
}

func TestSyncHandler_aPanickingRequestStillEndsItsObservation(t *testing.T) {
	mock := &mockSyncService{mergePanics: true}
	req := httptest.NewRequest(http.MethodPost, "/v2/merge", bytes.NewReader(encodedBackup(t, "/m")))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "dev-1")

	func() {
		defer func() { _ = recover() }()
		newRouter(mock, 0).ServeHTTP(httptest.NewRecorder(), req)
	}()

	if len(mock.observed) != 1 || mock.observedFinished != 1 {
		t.Errorf("observed %d, finished %d, want the one request ended despite the panic", len(mock.observed), mock.observedFinished)
	}
}
