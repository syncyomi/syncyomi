package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"github.com/SyncYomi/SyncYomi/internal/sync"
)

func TestSyncV2_capabilities(t *testing.T) {
	rec := httptest.NewRecorder()
	newRouter(&mockSyncService{}, 0).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v2/capabilities", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %v", rec.Code)
	}
	var caps map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &caps); err != nil || caps["version"] != float64(2) || caps["merge"] == "" {
		t.Errorf("caps = %v err = %v", caps, err)
	}
	if caps["deletions"] != "/api/sync/v2/deletions" || caps["snapshot"] != "/api/sync/v2/snapshot" {
		t.Errorf("routes not advertised: %v", caps)
	}
	features, _ := caps["features"].([]any)
	if want := []any{"parts", "items", "known-fields", "tracker-unlinks", "keeps-unstated-lists"}; !slices.Equal(features, want) {
		t.Errorf("features = %v, want %v", caps["features"], want)
	}
	knownFields, _ := caps["knownFields"].(map[string]any)
	kinds, _ := knownFields["kinds"].([]any)
	if want := []any{"manga", "chapter", "history"}; !slices.Equal(kinds, want) {
		t.Errorf("knownFields = %v, want kinds %v", caps["knownFields"], want)
	}
}

type unreadBody struct{ t *testing.T }

func (b unreadBody) Read([]byte) (int, error) {
	b.t.Error("the body was read although the header is malformed")
	return 0, io.EOF
}

func TestSyncV2_mergeRejectsAMalformedKnownFieldsHeaderBeforeReadingTheBody(t *testing.T) {
	mock := &mockSyncService{mergeResp: &sync.MergeResponse{Backup: &pb.Backup{}}}
	req := httptest.NewRequest(http.MethodPost, "/v2/merge", unreadBody{t})
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "d")
	req.Header.Set("X-Sync-Known-Fields", "manga=1-9")
	rec := httptest.NewRecorder()

	newRouter(mock, 0).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest || mock.mergeReq != nil {
		t.Errorf("status = %d merge ran = %v, want 400 and no merge", rec.Code, mock.mergeReq != nil)
	}
}

func knownFieldsRequest(t *testing.T, headers map[string][]string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v2/merge", bytes.NewReader(encodedBackup(t, "/m")))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "d")
	for name, values := range headers {
		for _, v := range values {
			req.Header.Add(name, v)
		}
	}
	return req
}

func TestSyncV2_mergePassesTheKnownFieldsOn(t *testing.T) {
	tests := []struct {
		name    string
		headers map[string][]string
	}{
		{name: "on a plain merge", headers: map[string][]string{"X-Sync-Known-Fields": {"manga=1-9,106,109;history=1,2"}}},
		{name: "on a merge in parts", headers: map[string][]string{"X-Sync-Known-Fields": {"manga=1-9,106,109;history=1,2"}, "X-Sync-Full": {"true"}, "X-Sync-Part": {"0/1"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mock := &mockSyncService{mergeResp: &sync.MergeResponse{Backup: &pb.Backup{}}}
			rec := httptest.NewRecorder()

			newRouter(mock, 0).ServeHTTP(rec, knownFieldsRequest(t, tc.headers))

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d (%s), want 200", rec.Code, rec.Body.String())
			}
			known := mock.mergeReq.KnownFields
			if len(known) != 2 || !known[merge.KindManga].Has(109) || known[merge.KindManga].Has(110) || !known[merge.KindHistory].Has(2) || known[merge.KindHistory].Has(3) {
				t.Errorf("known fields = %+v, want manga 1-9,106,109 and history 1,2", known)
			}
		})
	}
}

func TestSyncV2_mergeWithoutKnownFieldsHeaderDeclaresNothing(t *testing.T) {
	mock := &mockSyncService{mergeResp: &sync.MergeResponse{Backup: &pb.Backup{}}}
	rec := httptest.NewRecorder()

	newRouter(mock, 0).ServeHTTP(rec, knownFieldsRequest(t, nil))

	if rec.Code != http.StatusOK || mock.mergeReq.KnownFields != nil {
		t.Errorf("status = %d known fields = %+v, want 200 and none", rec.Code, mock.mergeReq.KnownFields)
	}
}

func TestSyncV2_mergeRejectsAMalformedKnownFieldsHeaderWithoutMerging(t *testing.T) {
	tests := []struct {
		name    string
		headers map[string][]string
		want    string
	}{
		{name: "garbage", headers: map[string][]string{"X-Sync-Known-Fields": {"everything"}}, want: "everything"},
		{name: "an empty value", headers: map[string][]string{"X-Sync-Known-Fields": {""}}, want: "empty"},
		{name: "an unknown kind", headers: map[string][]string{"X-Sync-Known-Fields": {"category=1-3"}}, want: "category"},
		{name: "a field the server reads left out", headers: map[string][]string{"X-Sync-Known-Fields": {"manga=1-9"}}, want: "manga must list field 106"},
		{name: "the header sent twice", headers: map[string][]string{"X-Sync-Known-Fields": {"manga=1-9,106,109", "history=1,2"}}, want: "once"},
		{name: "a malformed header on a merge in parts", headers: map[string][]string{"X-Sync-Known-Fields": {"history=1-"}, "X-Sync-Full": {"true"}, "X-Sync-Part": {"0/1"}}, want: "1-"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mock := &mockSyncService{mergeResp: &sync.MergeResponse{Backup: &pb.Backup{}}}
			rec := httptest.NewRecorder()

			newRouter(mock, 0).ServeHTTP(rec, knownFieldsRequest(t, tc.headers))

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("body %q: %v", rec.Body.String(), err)
			}
			if !strings.HasPrefix(body["message"], "invalid X-Sync-Known-Fields: ") || !strings.Contains(body["message"], tc.want) {
				t.Errorf("message = %q, want it to name the header and %q", body["message"], tc.want)
			}
			if mock.mergeReq != nil {
				t.Error("the merge ran although the header was rejected")
			}
		})
	}
}

func TestSyncV2_merge(t *testing.T) {
	okResp := &sync.MergeResponse{Backup: &pb.Backup{BackupManga: []*pb.BackupManga{{Source: 1, Url: "/r"}}}, Cursor: 7, Changed: true, FullRequested: true}

	tests := []struct {
		name       string
		headers    map[string]string
		body       []byte
		mock       *mockSyncService
		wantStatus int
	}{
		{name: "missing device id", headers: map[string]string{}, body: encodedBackup(t, "/m"), mock: &mockSyncService{mergeResp: okResp}, wantStatus: http.StatusBadRequest},
		{name: "bad cursor", headers: map[string]string{"X-Device-ID": "d", "X-Sync-Cursor": "x"}, body: encodedBackup(t, "/m"), mock: &mockSyncService{mergeResp: okResp}, wantStatus: http.StatusBadRequest},
		{name: "bad deleted categories", headers: map[string]string{"X-Device-ID": "d", "X-Sync-Deleted-Categories": "1,a"}, body: encodedBackup(t, "/m"), mock: &mockSyncService{mergeResp: okResp}, wantStatus: http.StatusBadRequest},
		{name: "empty body is an empty backup", headers: map[string]string{"X-Device-ID": "d"}, body: nil, mock: &mockSyncService{mergeResp: &sync.MergeResponse{Backup: &pb.Backup{}}}, wantStatus: http.StatusOK},
		{name: "invalid protobuf", headers: map[string]string{"X-Device-ID": "d"}, body: []byte{0xff, 0xff, 0xff}, mock: &mockSyncService{mergeResp: okResp}, wantStatus: http.StatusBadRequest},
		{name: "service error", headers: map[string]string{"X-Device-ID": "d"}, body: encodedBackup(t, "/m"), mock: &mockSyncService{mergeErr: errors.New("db")}, wantStatus: http.StatusInternalServerError},
		{name: "ok", headers: map[string]string{"X-Device-ID": "d", "X-Device-Name": "Phone", "X-Sync-Cursor": "3", "X-Sync-Full": "true", "X-Sync-Deleted-Categories": "10, 20"}, body: encodedBackup(t, "/m"), mock: &mockSyncService{mergeResp: okResp}, wantStatus: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v2/merge", bytes.NewReader(tt.body))
			req.Header.Set("X-API-Token", "key1")
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			newRouter(tt.mock, 0).ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %v, want %v (%s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantStatus != http.StatusOK || tt.name == "empty body is an empty backup" {
				return
			}
			h := rec.Header()
			if h.Get("X-Sync-Cursor") != "7" || h.Get("X-Sync-Changed") != "true" || h.Get("X-Sync-Full-Requested") != "true" || h.Get("ETag") != "seq=7" {
				t.Errorf("headers = %v", h)
			}
			got, err := backup.Decode(rec.Body.Bytes(), backup.NoLimit)
			if err != nil || len(got.BackupManga) != 1 || got.BackupManga[0].Url != "/r" {
				t.Errorf("body = %v err = %v", got, err)
			}
			req0 := tt.mock.mergeReq
			if req0.Device.ID != "d" || req0.Device.Name != "Phone" || req0.Cursor != 3 || !req0.Full || len(req0.DeletedCategories) != 2 || req0.DeletedCategories[1] != 20 || len(req0.Backup.BackupManga) != 1 {
				t.Errorf("request = %+v", req0)
			}
			if tt.mock.accessCalls != 1 || !tt.mock.accessWrite {
				t.Errorf("access recorded = %d write=%v", tt.mock.accessCalls, tt.mock.accessWrite)
			}
		})
	}
}

func TestSyncV2_mergeInflatedLimit(t *testing.T) {
	b := &pb.Backup{BackupManga: []*pb.BackupManga{{Source: 1, Url: "/m", Title: strings.Repeat("t", 4096)}}}
	raw, err := backup.Encode(b)
	if err != nil {
		t.Fatal(err)
	}
	nested, err := backup.EncodeGzip(b)
	if err != nil {
		t.Fatal(err)
	}
	inflated := int64(len(raw))

	tests := []struct {
		name       string
		limit      int64
		wantStatus int
		wantMerge  bool
	}{
		{name: "rejects a nested gzip body inflating past the limit", limit: inflated - 1, wantStatus: http.StatusRequestEntityTooLarge},
		{name: "accepts a nested gzip body inflating to the limit", limit: inflated, wantStatus: http.StatusOK, wantMerge: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockSyncService{mergeResp: &sync.MergeResponse{Backup: &pb.Backup{}}}
			req := httptest.NewRequest(http.MethodPost, "/v2/merge", bytes.NewReader(nested))
			req.Header.Set("X-API-Token", "key1")
			req.Header.Set("X-Device-ID", "d")
			rec := httptest.NewRecorder()

			newRouterWithInflatedLimit(mock, 0, tt.limit).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %v, want %v (%s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if merged := mock.mergeReq != nil; merged != tt.wantMerge {
				t.Errorf("merge called = %v, want %v", merged, tt.wantMerge)
			}
			if !tt.wantMerge && !strings.Contains(rec.Body.String(), "request body too large") {
				t.Errorf("body = %s", rec.Body.String())
			}
		})
	}
}

func TestSyncV2_deletions(t *testing.T) {
	type result struct {
		Acknowledged int `json:"acknowledged"`
		Applied      int `json:"applied"`
	}

	tests := []struct {
		name        string
		device      string
		body        string
		applied     int
		serviceErr  error
		wantStatus  int
		wantAck     int
		wantApplied int
		wantKinds   []merge.Kind
		wantKeys    []string
		wantAt      []int64
		wantNoCall  bool
	}{
		{
			name:        "a tracker unlink",
			device:      "d",
			body:        `{"items":[{"kind":"tracking","key":"1|/m\u001f3","at":1700000000}]}`,
			applied:     1,
			wantStatus:  http.StatusOK,
			wantAck:     1,
			wantApplied: 1,
			wantKinds:   []merge.Kind{merge.KindTracking},
			wantKeys:    []string{"1|/m\x1f3"},
		},
		{
			name:        "canonical items",
			device:      "d",
			body:        `{"items":[{"kind":"chapter","key":"1|/m\u001f/c"},{"kind":"source","key":"1"}]}`,
			applied:     1,
			wantStatus:  http.StatusOK,
			wantAck:     2,
			wantApplied: 1,
			wantKinds:   []merge.Kind{merge.KindChapter, merge.KindSource},
			wantKeys:    []string{"1|/m\x1f/c", "1"},
		},
		{
			name:        "client action time is passed through",
			device:      "d",
			body:        `{"items":[{"kind":"chapter","key":"c","at":1700000000}]}`,
			applied:     1,
			wantStatus:  http.StatusOK,
			wantAck:     1,
			wantApplied: 1,
			wantKinds:   []merge.Kind{merge.KindChapter},
			wantKeys:    []string{"c"},
			wantAt:      []int64{1700000000},
		},
		{
			name:        "explicit zero action time means the server clock",
			device:      "d",
			body:        `{"items":[{"kind":"chapter","key":"c","at":0}]}`,
			applied:     1,
			wantStatus:  http.StatusOK,
			wantAck:     1,
			wantApplied: 1,
			wantKinds:   []merge.Kind{merge.KindChapter},
			wantKeys:    []string{"c"},
			wantAt:      []int64{0},
		},
		{
			name:        "a key reported twice keeps the latest action time",
			device:      "d",
			body:        `{"items":[{"kind":"chapter","key":"c","at":1000},{"kind":"chapter","key":"c","at":3000}]}`,
			applied:     1,
			wantStatus:  http.StatusOK,
			wantAck:     2,
			wantApplied: 1,
			wantKinds:   []merge.Kind{merge.KindChapter},
			wantKeys:    []string{"c"},
			wantAt:      []int64{3000},
		},
		{
			name:        "the action time does not make two entries different keys",
			device:      "d",
			body:        `{"items":[{"kind":"chapter","key":"c","at":1000},{"kind":"chapter","key":"c"},{"kind":"chapter","key":"c","at":2000}]}`,
			applied:     1,
			wantStatus:  http.StatusOK,
			wantAck:     3,
			wantApplied: 1,
			wantKinds:   []merge.Kind{merge.KindChapter},
			wantKeys:    []string{"c"},
			wantAt:      []int64{2000},
		},
		{
			name:        "a fractional action time is truncated",
			device:      "d",
			body:        `{"items":[{"kind":"chapter","key":"c","at":1700000000.75}]}`,
			applied:     1,
			wantStatus:  http.StatusOK,
			wantAck:     1,
			wantApplied: 1,
			wantKinds:   []merge.Kind{merge.KindChapter},
			wantKeys:    []string{"c"},
			wantAt:      []int64{1700000000},
		},
		{
			name:        "an exponent action time is truncated",
			device:      "d",
			body:        `{"items":[{"kind":"chapter","key":"c","at":1.7e9}]}`,
			applied:     1,
			wantStatus:  http.StatusOK,
			wantAck:     1,
			wantApplied: 1,
			wantKinds:   []merge.Kind{merge.KindChapter},
			wantKeys:    []string{"c"},
			wantAt:      []int64{1700000000},
		},
		{
			name:        "a stringified action time is accepted",
			device:      "d",
			body:        `{"items":[{"kind":"chapter","key":"c","at":"1700000000"}]}`,
			applied:     1,
			wantStatus:  http.StatusOK,
			wantAck:     1,
			wantApplied: 1,
			wantKinds:   []merge.Kind{merge.KindChapter},
			wantKeys:    []string{"c"},
			wantAt:      []int64{1700000000},
		},
		{
			name:        "an unparseable action time is absent, not a 400",
			device:      "d",
			body:        `{"items":[{"kind":"chapter","key":"c","at":"yesterday"},{"kind":"manga","key":"1|/m","at":null},{"kind":"history","key":"h","at":{}}]}`,
			applied:     3,
			wantStatus:  http.StatusOK,
			wantAck:     3,
			wantApplied: 3,
			wantKinds:   []merge.Kind{merge.KindChapter, merge.KindManga, merge.KindHistory},
			wantKeys:    []string{"c", "1|/m", "h"},
			wantAt:      []int64{0, 0, 0},
		},
		{
			name:        "a negative action time is passed through",
			device:      "d",
			body:        `{"items":[{"kind":"chapter","key":"c","at":-5}]}`,
			applied:     1,
			wantStatus:  http.StatusOK,
			wantAck:     1,
			wantApplied: 1,
			wantKinds:   []merge.Kind{merge.KindChapter},
			wantKeys:    []string{"c"},
			wantAt:      []int64{-5},
		},
		{
			name:        "legacy shapes carry no action time",
			device:      "d",
			body:        `{"deletedChapters":["c"],"deletedCategories":[17]}`,
			applied:     2,
			wantStatus:  http.StatusOK,
			wantAck:     2,
			wantApplied: 2,
			wantKinds:   []merge.Kind{merge.KindChapter, merge.KindCategory},
			wantKeys:    []string{"c", "uid:17"},
			wantAt:      []int64{0, 0},
		},
		{
			name:        "history kind",
			device:      "d",
			body:        `{"items":[{"kind":"history","key":"1|/m\u001f/h"}]}`,
			applied:     1,
			wantStatus:  http.StatusOK,
			wantAck:     1,
			wantApplied: 1,
			wantKinds:   []merge.Kind{merge.KindHistory},
			wantKeys:    []string{"1|/m\x1f/h"},
		},
		{
			name:        "legacy deleted chapters",
			device:      "d",
			body:        `{"deletedChapters":["a","b"]}`,
			applied:     2,
			wantStatus:  http.StatusOK,
			wantAck:     2,
			wantApplied: 2,
			wantKinds:   []merge.Kind{merge.KindChapter, merge.KindChapter},
			wantKeys:    []string{"a", "b"},
		},
		{
			name:        "legacy deleted categories",
			device:      "d",
			body:        `{"deletedCategories":[17,18]}`,
			applied:     2,
			wantStatus:  http.StatusOK,
			wantAck:     2,
			wantApplied: 2,
			wantKinds:   []merge.Kind{merge.KindCategory, merge.KindCategory},
			wantKeys:    []string{"uid:17", "uid:18"},
		},
		{
			name:        "mixed shapes dedupe by kind and key",
			device:      "d",
			body:        `{"items":[{"kind":"category","key":"uid:17"},{"kind":"chapter","key":"c"}],"deletedCategories":[17,18],"deletedChapters":["c"]}`,
			applied:     3,
			wantStatus:  http.StatusOK,
			wantAck:     5,
			wantApplied: 3,
			wantKinds:   []merge.Kind{merge.KindCategory, merge.KindChapter, merge.KindCategory},
			wantKeys:    []string{"uid:17", "c", "uid:18"},
		},
		{
			name:        "unknown key is acknowledged but not applied",
			device:      "d",
			body:        `{"items":[{"kind":"manga","key":"9|/missing"}]}`,
			applied:     0,
			wantStatus:  http.StatusOK,
			wantAck:     1,
			wantApplied: 0,
			wantKinds:   []merge.Kind{merge.KindManga},
			wantKeys:    []string{"9|/missing"},
		},
		{
			name:        "empty body is a no-op",
			device:      "d",
			body:        ``,
			wantStatus:  http.StatusOK,
			wantAck:     0,
			wantApplied: 0,
			wantNoCall:  true,
		},
		{
			name:       "missing device id",
			body:       `{"deletedChapters":["a"]}`,
			wantStatus: http.StatusBadRequest,
			wantNoCall: true,
		},
		{
			name:       "a kind that is neither built-in nor a valid client-defined name is acknowledged but not applied",
			device:     "d",
			body:       `{"items":[{"kind":"NOPE","key":"k"}]}`,
			wantStatus: http.StatusOK,
			wantAck:    1,
			wantNoCall: true,
		},
		{
			name:        "a client-defined kind is accepted like a built-in one",
			device:      "d",
			body:        `{"items":[{"kind":"source_category","key":"uid:7","at":1700000000},{"kind":"note.v2-x","key":"k"}]}`,
			applied:     2,
			wantStatus:  http.StatusOK,
			wantAck:     2,
			wantApplied: 2,
			wantKinds:   []merge.Kind{"source_category", "note.v2-x"},
			wantKeys:    []string{"uid:7", "k"},
			wantAt:      []int64{1700000000, 0},
		},
		{
			name:       "an invalid client-defined kind is acknowledged but not applied",
			device:     "d",
			body:       `{"items":[{"kind":"Source Category","key":"k"},{"kind":"1abc","key":"k"},{"kind":"","key":"k"},{"kind":"Manga","key":"k"}]}`,
			wantStatus: http.StatusOK,
			wantAck:    4,
			wantNoCall: true,
		},
		{
			name:       "a key with a NUL byte is acknowledged but not applied",
			device:     "d",
			body:       `{"items":[{"kind":"note","key":"a\u0000b"}]}`,
			wantStatus: http.StatusOK,
			wantAck:    1,
			wantNoCall: true,
		},
		{
			name:       "a built-in kind with a NUL byte in its key is acknowledged but not applied",
			device:     "d",
			body:       `{"items":[{"kind":"manga","key":"1|/a\u0000b"}]}`,
			wantStatus: http.StatusOK,
			wantAck:    1,
			wantNoCall: true,
		},
		{
			name:       "empty key is acknowledged but not applied",
			device:     "d",
			body:       `{"items":[{"kind":"chapter","key":""}]}`,
			wantStatus: http.StatusOK,
			wantAck:    1,
			wantNoCall: true,
		},
		{
			name:       "empty legacy chapter key is acknowledged but not applied",
			device:     "d",
			body:       `{"deletedChapters":[""]}`,
			wantStatus: http.StatusOK,
			wantAck:    1,
			wantNoCall: true,
		},
		{
			name:       "key too long is acknowledged but not applied",
			device:     "d",
			body:       `{"items":[{"kind":"chapter","key":"` + strings.Repeat("x", 4097) + `"}]}`,
			wantStatus: http.StatusOK,
			wantAck:    1,
			wantNoCall: true,
		},
		{
			name:        "mixed valid and invalid still acknowledges every entry",
			device:      "d",
			body:        `{"items":[{"kind":"chapter","key":"c"},{"kind":"NOPE","key":"k"},{"kind":"manga","key":""},{"kind":"history","key":"` + strings.Repeat("x", 4097) + `"}]}`,
			applied:     1,
			wantStatus:  http.StatusOK,
			wantAck:     4,
			wantApplied: 1,
			wantKinds:   []merge.Kind{merge.KindChapter},
			wantKeys:    []string{"c"},
		},
		{
			name:       "malformed JSON",
			device:     "d",
			body:       `{"items":`,
			wantStatus: http.StatusBadRequest,
			wantNoCall: true,
		},
		{
			name:       "service error",
			device:     "d",
			body:       `{"deletedChapters":["a"]}`,
			serviceErr: errors.New("db"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockSyncService{deleteApplied: tt.applied, deleteErr: tt.serviceErr}
			req := httptest.NewRequest(http.MethodPost, "/v2/deletions", strings.NewReader(tt.body))
			req.Header.Set("X-API-Token", "key1")
			if tt.device != "" {
				req.Header.Set("X-Device-ID", tt.device)
				req.Header.Set("X-Device-Name", "Phone")
			}
			rec := httptest.NewRecorder()
			newRouter(mock, 0).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %v, want %v (%s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantNoCall && mock.deleteReq != nil {
				t.Errorf("service called with %v", mock.deleteReq)
			}
			if tt.wantStatus != http.StatusOK {
				return
			}
			var got result
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Acknowledged != tt.wantAck || got.Applied != tt.wantApplied {
				t.Errorf("response = %+v, want acknowledged=%d applied=%d", got, tt.wantAck, tt.wantApplied)
			}
			if tt.wantNoCall {
				return
			}
			if mock.deleteDevice != (domain.DeviceInfo{ID: "d", Name: "Phone"}) || mock.deleteAPIKey != "key1" {
				t.Errorf("device=%+v apikey=%q", mock.deleteDevice, mock.deleteAPIKey)
			}
			if len(mock.deleteReq) != len(tt.wantKinds) {
				t.Fatalf("submitted tombstones = %v", mock.deleteReq)
			}
			for i, tb := range mock.deleteReq {
				if tb.Kind != tt.wantKinds[i] || tb.Key != tt.wantKeys[i] {
					t.Errorf("tombstone[%d] = %+v, want {%s %s}", i, tb, tt.wantKinds[i], tt.wantKeys[i])
				}
				if tt.wantAt != nil && tb.At != tt.wantAt[i] {
					t.Errorf("tombstone[%d] at = %d, want %d", i, tb.At, tt.wantAt[i])
				}
			}
		})
	}
}

func postDeletions(t *testing.T, mock *mockSyncService, kind string, keys []string) *httptest.ResponseRecorder {
	t.Helper()
	var items []map[string]string
	for _, key := range keys {
		items = append(items, map[string]string{"kind": kind, "key": key})
	}
	body, err := json.Marshal(map[string]any{"items": items})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v2/deletions", bytes.NewReader(body))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "d")
	rec := httptest.NewRecorder()
	newRouter(mock, 0).ServeHTTP(rec, req)
	return rec
}

func TestSyncV2_deletionsKeyLimitsDependOnTheKind(t *testing.T) {
	tests := []struct {
		name        string
		kind        string
		keyLen      int
		wantApplied bool
	}{
		{"client key at 1024 bytes", "note", 1024, true},
		{"client key over 1024 bytes", "note", 1025, false},
		{"built-in key at 4096 bytes", "history", 4096, true},
		{"built-in key over 4096 bytes", "history", 4097, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockSyncService{deleteApplied: 1}

			rec := postDeletions(t, mock, tt.kind, []string{strings.Repeat("k", tt.keyLen)})

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
			}
			if called := len(mock.deleteReq) == 1; called != tt.wantApplied {
				t.Errorf("submitted tombstones = %d, want applied=%v", len(mock.deleteReq), tt.wantApplied)
			}
		})
	}
}

func TestSyncV2_mergeSaysWhyAnInvalidItemWasRejected(t *testing.T) {
	invalid := fmt.Errorf("%w: %w", sync.ErrBadPayload, &backup.InvalidItemError{Reason: `kind "note": the key is empty`})
	mock := &mockSyncService{mergeErr: invalid}
	req := httptest.NewRequest(http.MethodPost, "/v2/merge", bytes.NewReader(encodedBackup(t, "/m")))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "d")
	rec := httptest.NewRecorder()

	newRouter(mock, 0).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `kind \"note\": the key is empty`) {
		t.Errorf("status = %d body = %s, want a 400 carrying the reason", rec.Code, rec.Body.String())
	}
}

func TestSyncV2_deletionsAcceptsGzip(t *testing.T) {
	keys := []string{backup.ChapterKey("1|/m", "/c1"), backup.ChapterKey("1|/m", "/c2")}
	body, err := json.Marshal(map[string][]string{"deletedChapters": keys})
	if err != nil {
		t.Fatal(err)
	}
	mock := &mockSyncService{deleteApplied: 2}
	req := httptest.NewRequest(http.MethodPost, "/v2/deletions", bytes.NewReader(gzipBytes(t, body)))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "d")
	req.Header.Set("Content-Encoding", "gzip")
	rec := httptest.NewRecorder()
	newRouter(mock, 0).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || len(mock.deleteReq) != 2 ||
		mock.deleteReq[0].Kind != merge.KindChapter || mock.deleteReq[0].Key != keys[0] ||
		mock.deleteReq[1].Kind != merge.KindChapter || mock.deleteReq[1].Key != keys[1] {
		t.Errorf("status = %v req = %+v", rec.Code, mock.deleteReq)
	}
}

func TestSyncV2_mergeAcceptsGzip(t *testing.T) {
	mock := &mockSyncService{mergeResp: &sync.MergeResponse{Backup: &pb.Backup{}}}
	req := httptest.NewRequest(http.MethodPost, "/v2/merge", bytes.NewReader(gzipBytes(t, encodedBackup(t, "/m"))))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "d")
	req.Header.Set("Content-Encoding", "gzip")
	rec := httptest.NewRecorder()
	newRouter(mock, 0).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || len(mock.mergeReq.Backup.BackupManga) != 1 {
		t.Errorf("status = %v req = %+v", rec.Code, mock.mergeReq)
	}
}

func TestSyncV2_snapshot(t *testing.T) {
	snap := &sync.Snapshot{Data: []byte("full"), ETag: "seq=5", Cursor: 5}
	tests := []struct {
		name       string
		cursor     string
		mock       *mockSyncService
		wantStatus int
	}{
		{name: "no data", mock: &mockSyncService{snapshotErr: sync.ErrNoData}, wantStatus: http.StatusNotFound},
		{name: "bad cursor", cursor: "-1", mock: &mockSyncService{snapshot: snap}, wantStatus: http.StatusBadRequest},
		{name: "current cursor is 304", cursor: "5", mock: &mockSyncService{snapshot: snap}, wantStatus: http.StatusNotModified},
		{name: "older cursor gets data", cursor: "2", mock: &mockSyncService{snapshot: snap}, wantStatus: http.StatusOK},
		{name: "no cursor gets data", mock: &mockSyncService{snapshot: snap}, wantStatus: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/v2/snapshot", nil)
			req.Header.Set("X-API-Token", "key1")
			if tt.cursor != "" {
				req.Header.Set("X-Sync-Cursor", tt.cursor)
			}
			rec := httptest.NewRecorder()
			newRouter(tt.mock, 0).ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %v, want %v", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusOK && (rec.Body.String() != "full" || rec.Header().Get("X-Sync-Cursor") != "5") {
				t.Errorf("body = %q headers = %v", rec.Body.String(), rec.Header())
			}
		})
	}
}

func TestSyncV2_mergePassesTheKnownTrackersOn(t *testing.T) {
	tests := []struct {
		name       string
		headers    map[string][]string
		wantFields bool
	}{
		{name: "on a plain merge", headers: map[string][]string{"X-Sync-Known-Trackers": {"1-5,7,11"}}},
		{name: "next to known fields", headers: map[string][]string{"X-Sync-Known-Trackers": {"1-5,7,11"}, "X-Sync-Known-Fields": {"history=1,2"}}, wantFields: true},
		{name: "on a merge in parts", headers: map[string][]string{"X-Sync-Known-Trackers": {"1-5,7,11"}, "X-Sync-Full": {"true"}, "X-Sync-Part": {"0/1"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mock := &mockSyncService{mergeResp: &sync.MergeResponse{Backup: &pb.Backup{}}}
			rec := httptest.NewRecorder()

			newRouter(mock, 0).ServeHTTP(rec, knownFieldsRequest(t, tc.headers))

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d (%s), want 200", rec.Code, rec.Body.String())
			}
			known := mock.mergeReq.KnownTrackers
			if known == nil || !known.Has(5) || known.Has(6) || !known.Has(7) || !known.Has(11) || known.Has(9) {
				t.Errorf("known trackers = %+v, want 1-5, 7 and 11", known)
			}
			if got := mock.mergeReq.KnownFields != nil; got != tc.wantFields {
				t.Errorf("known fields passed = %v, want %v", got, tc.wantFields)
			}
		})
	}
}

func TestSyncV2_mergeWithoutKnownTrackersHeaderDeclaresNone(t *testing.T) {
	mock := &mockSyncService{mergeResp: &sync.MergeResponse{Backup: &pb.Backup{}}}
	rec := httptest.NewRecorder()

	newRouter(mock, 0).ServeHTTP(rec, knownFieldsRequest(t, map[string][]string{"X-Sync-Known-Fields": {"history=1,2"}}))

	if rec.Code != http.StatusOK || mock.mergeReq.KnownTrackers != nil {
		t.Errorf("status = %d known trackers = %+v, want 200 and none", rec.Code, mock.mergeReq.KnownTrackers)
	}
}

func TestSyncV2_mergeRejectsAMalformedKnownTrackersHeaderWithoutMerging(t *testing.T) {
	tests := []struct {
		name    string
		headers map[string][]string
		want    string
	}{
		{name: "garbage", headers: map[string][]string{"X-Sync-Known-Trackers": {"all"}}, want: "all"},
		{name: "an empty value", headers: map[string][]string{"X-Sync-Known-Trackers": {""}}, want: "empty"},
		{name: "tracker id zero", headers: map[string][]string{"X-Sync-Known-Trackers": {"0"}}, want: "tracker id"},
		{name: "the header sent twice", headers: map[string][]string{"X-Sync-Known-Trackers": {"1-5", "7"}}, want: "once"},
		{name: "a malformed header on a merge in parts", headers: map[string][]string{"X-Sync-Known-Trackers": {"1-"}, "X-Sync-Full": {"true"}, "X-Sync-Part": {"0/1"}}, want: "1-"},
		{name: "a malformed header next to valid known fields", headers: map[string][]string{"X-Sync-Known-Trackers": {"5-1"}, "X-Sync-Known-Fields": {"history=1,2"}}, want: "5-1"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mock := &mockSyncService{mergeResp: &sync.MergeResponse{Backup: &pb.Backup{}}}
			req := knownFieldsRequest(t, tc.headers)
			req.Body = io.NopCloser(unreadBody{t})
			rec := httptest.NewRecorder()

			newRouter(mock, 0).ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("body %q: %v", rec.Body.String(), err)
			}
			if !strings.HasPrefix(body["message"], "invalid X-Sync-Known-Trackers: ") || !strings.Contains(body["message"], tc.want) {
				t.Errorf("message = %q, want it to name the header and %q", body["message"], tc.want)
			}
			if mock.mergeReq != nil {
				t.Error("the merge ran although the header was rejected")
			}
		})
	}
}
