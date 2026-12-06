package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/sync"
	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
)

func TestSyncHandler_appHeadersAreSanitised(t *testing.T) {
	tests := []struct {
		name       string
		appName    string
		appVersion string
		wantName   string
		wantVers   string
	}{
		{name: "plain", appName: "TachiyomiSY", appVersion: "1.12.0", wantName: "TachiyomiSY", wantVers: "1.12.0"},
		{name: "trimmed", appName: "  TachiyomiSY \t", appVersion: " 1.12.0 ", wantName: "TachiyomiSY", wantVers: "1.12.0"},
		{name: "control characters dropped", appName: "Tachi\x07yomi\x00SY", appVersion: "1.\r\n12", wantName: "TachiyomiSY", wantVers: "1.12"},
		{name: "only whitespace is empty", appName: "   ", appVersion: "\x01\x02", wantName: "", wantVers: ""},
		{name: "text direction overrides dropped", appName: "Tachi\u202eyomi", appVersion: "\u20661.12\u2028", wantName: "Tachiyomi", wantVers: "1.12"},
		{name: "invisible only is empty", appName: "\u200b\u200d", appVersion: "\ufeff", wantName: "", wantVers: ""},
		{name: "cut to 64 runes", appName: strings.Repeat("é", 70), appVersion: strings.Repeat("9", 100), wantName: strings.Repeat("é", 64), wantVers: strings.Repeat("9", 64)},
		{name: "invalid utf-8 dropped", appName: "Tachi\xffyomi", appVersion: "1\xc3", wantName: "Tachiyomi", wantVers: "1"},
		{name: "absent", wantName: "", wantVers: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockSyncService{putEtag: "seq=1"}
			req := httptest.NewRequest(http.MethodPut, "/content", bytes.NewReader([]byte("x")))
			req.Header.Set("X-API-Token", "key1")
			req.Header.Set("X-Device-ID", "dev-1")
			if tt.appName != "" {
				req.Header["X-App-Name"] = []string{tt.appName}
			}
			if tt.appVersion != "" {
				req.Header["X-App-Version"] = []string{tt.appVersion}
			}

			newRouter(mock, 0).ServeHTTP(httptest.NewRecorder(), req)

			if mock.putDevice.AppName != tt.wantName || mock.putDevice.AppVersion != tt.wantVers {
				t.Errorf("device = %q %q, want %q %q", mock.putDevice.AppName, mock.putDevice.AppVersion, tt.wantName, tt.wantVers)
			}
		})
	}
}

func TestSyncHandler_appHeadersReachEveryDeviceWrite(t *testing.T) {
	want := domain.DeviceInfo{ID: "dev-1", Name: "Phone", AppName: "TachiyomiSY", AppVersion: "1.12.0"}
	withHeaders := func(req *http.Request) *http.Request {
		req.Header.Set("X-API-Token", "key1")
		req.Header.Set("X-Device-ID", "dev-1")
		req.Header.Set("X-Device-Name", "Phone")
		req.Header.Set("X-App-Name", " TachiyomiSY ")
		req.Header.Set("X-App-Version", "1.12.0")
		return req
	}

	t.Run("v1 get", func(t *testing.T) {
		mock := &mockSyncService{snapshot: &sync.Snapshot{Data: []byte("x"), ETag: "e"}}
		newRouter(mock, 0).ServeHTTP(httptest.NewRecorder(), withHeaders(httptest.NewRequest(http.MethodGet, "/content", nil)))
		if mock.accessDevice != want {
			t.Errorf("device = %+v, want %+v", mock.accessDevice, want)
		}
	})

	t.Run("v1 put", func(t *testing.T) {
		mock := &mockSyncService{putEtag: "seq=1"}
		newRouter(mock, 0).ServeHTTP(httptest.NewRecorder(), withHeaders(httptest.NewRequest(http.MethodPut, "/content", bytes.NewReader([]byte("x")))))
		if mock.putDevice != want || mock.accessDevice != want {
			t.Errorf("put = %+v access = %+v, want %+v", mock.putDevice, mock.accessDevice, want)
		}
	})

	t.Run("v2 merge", func(t *testing.T) {
		mock := &mockSyncService{mergeResp: &sync.MergeResponse{Backup: &pb.Backup{}}}
		rec := httptest.NewRecorder()
		newRouter(mock, 0).ServeHTTP(rec, withHeaders(httptest.NewRequest(http.MethodPost, "/v2/merge", bytes.NewReader(encodedBackup(t, "/m")))))
		if rec.Code != http.StatusOK || mock.mergeReq.Device != want || mock.accessDevice != want {
			t.Errorf("status = %d merge = %+v access = %+v, want %+v", rec.Code, mock.mergeReq, mock.accessDevice, want)
		}
	})

	t.Run("event", func(t *testing.T) {
		mock := &mockSyncService{}
		req := withHeaders(httptest.NewRequest(http.MethodPost, "/event", strings.NewReader(`{"event":"SYNC_SUCCESS"}`)))
		rec := httptest.NewRecorder()
		newRouter(mock, 0).ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent || mock.reportedDevice != want {
			t.Errorf("status = %d device = %+v, want %+v", rec.Code, mock.reportedDevice, want)
		}
	})
}

func TestSyncHandler_oldClientsSendNoAppHeaders(t *testing.T) {
	mock := &mockSyncService{putEtag: "seq=1"}
	req := httptest.NewRequest(http.MethodPut, "/content", bytes.NewReader([]byte("x")))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "dev-1")
	req.Header.Set("X-Device-Name", "Phone")

	newRouter(mock, 0).ServeHTTP(httptest.NewRecorder(), req)

	if want := (domain.DeviceInfo{ID: "dev-1", Name: "Phone"}); mock.putDevice != want {
		t.Errorf("device = %+v, want %+v", mock.putDevice, want)
	}
}

func newAdminRouter(mock *mockSyncService) *chi.Mux {
	r := chi.NewRouter()
	r.Route("/", func(r chi.Router) {
		newSyncHandler(encoder{}, zerolog.Nop(), mock, 0, 0).AdminRoutes(r)
	})
	return r
}

func patchDevice(mock *mockSyncService, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	newAdminRouter(mock).ServeHTTP(rec, req)
	return rec
}

func TestSyncHandler_renameDevice(t *testing.T) {
	t.Run("renames and returns the device", func(t *testing.T) {
		mock := &mockSyncService{}

		rec := patchDevice(mock, "/key1/devices/3", `{"name":"  Kitchen tablet  "}`)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body %q", rec.Code, rec.Body.String())
		}
		if mock.renameKey != "key1" || mock.renameID != 3 || mock.renameName != "Kitchen tablet" {
			t.Errorf("service got key=%q id=%d name=%q", mock.renameKey, mock.renameID, mock.renameName)
		}
		var got map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		for key, want := range map[string]any{"id": float64(3), "device_id": "d1", "device_name": "Phone", "display_name": "Kitchen tablet", "app_name": "TachiyomiSY", "app_version": "1.12.0"} {
			if got[key] != want {
				t.Errorf("%s = %v, want %v", key, got[key], want)
			}
		}
	})

	t.Run("empty name clears", func(t *testing.T) {
		mock := &mockSyncService{}

		rec := patchDevice(mock, "/key1/devices/3", `{"name":"   "}`)

		if rec.Code != http.StatusOK || mock.renameCalls != 1 || mock.renameName != "" {
			t.Errorf("status = %d calls = %d name = %q, want 200 and one call with an empty name", rec.Code, mock.renameCalls, mock.renameName)
		}
	})

	t.Run("accepts exactly 64 characters", func(t *testing.T) {
		mock := &mockSyncService{}

		rec := patchDevice(mock, "/key1/devices/3", `{"name":"`+strings.Repeat("é", 64)+`"}`)

		if rec.Code != http.StatusOK || mock.renameName != strings.Repeat("é", 64) {
			t.Errorf("status = %d name len = %d", rec.Code, len([]rune(mock.renameName)))
		}
	})

	rejected := []struct {
		name string
		path string
		body string
		want int
	}{
		{"malformed json", "/key1/devices/3", `{"name":`, http.StatusBadRequest},
		{"not an object", "/key1/devices/3", `"Kitchen"`, http.StatusBadRequest},
		{"missing name", "/key1/devices/3", `{}`, http.StatusBadRequest},
		{"null name", "/key1/devices/3", `{"name":null}`, http.StatusBadRequest},
		{"non-string name", "/key1/devices/3", `{"name":5}`, http.StatusBadRequest},
		{"too long", "/key1/devices/3", `{"name":"` + strings.Repeat("a", 65) + `"}`, http.StatusBadRequest},
		{"control character", "/key1/devices/3", `{"name":"Kit\u0007chen"}`, http.StatusBadRequest},
		{"text direction override", "/key1/devices/3", `{"name":"Kit\u202echen"}`, http.StatusBadRequest},
		{"invisible only", "/key1/devices/3", `{"name":"\u200b"}`, http.StatusBadRequest},
		{"newline", "/key1/devices/3", `{"name":"Kit\nchen"}`, http.StatusBadRequest},
		{"non-numeric id", "/key1/devices/abc", `{"name":"Kitchen"}`, http.StatusBadRequest},
		{"body too large", "/key1/devices/3", `{"name":"` + strings.Repeat("a", 8192) + `"}`, http.StatusRequestEntityTooLarge},
	}
	for _, tt := range rejected {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockSyncService{}

			rec := patchDevice(mock, tt.path, tt.body)

			if rec.Code != tt.want || mock.renameCalls != 0 {
				t.Errorf("status = %d calls = %d, want %d and no service call", rec.Code, mock.renameCalls, tt.want)
			}
		})
	}

	t.Run("unknown key or device is 404", func(t *testing.T) {
		rec := patchDevice(&mockSyncService{adminErr: domain.ErrNotFound}, "/key1/devices/9", `{"name":"Kitchen"}`)

		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("service failure is 500", func(t *testing.T) {
		rec := patchDevice(&mockSyncService{adminErr: assertErr{}}, "/key1/devices/9", `{"name":"Kitchen"}`)

		if rec.Code != http.StatusInternalServerError {
			t.Errorf("status = %d, want 500", rec.Code)
		}
	})
}

type assertErr struct{}

func (assertErr) Error() string { return "boom" }

func TestSyncHandler_listDevicesIncludesNamingFields(t *testing.T) {
	mock := &mockSyncService{devices: []domain.SyncDevice{{ID: 1, DeviceID: "d1", DeviceName: "Phone", DisplayName: "Kitchen", AppName: "Mihon", AppVersion: "0.19.0"}, {ID: 2, DeviceID: "d2"}}}

	rec := httptest.NewRecorder()
	newAdminRouter(mock).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/key1/devices", nil))

	var got []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != 2 {
		t.Fatalf("body = %q err = %v", rec.Body.String(), err)
	}
	for key, want := range map[string]any{"device_name": "Phone", "display_name": "Kitchen", "app_name": "Mihon", "app_version": "0.19.0"} {
		if got[0][key] != want {
			t.Errorf("%s = %v, want %v", key, got[0][key], want)
		}
	}
	for _, key := range []string{"display_name", "app_name", "app_version"} {
		if v, ok := got[1][key]; !ok || v != "" {
			t.Errorf("unset %s = %v (present %v), want an empty string", key, v, ok)
		}
	}
}

func TestServer_HandlerRenameDeviceNeedsASession(t *testing.T) {
	s := newRoutingTestServer()
	handler := s.Handler()

	t.Run("no credentials", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/api/sync/admin/key1/devices/1", strings.NewReader(`{"name":"x"}`)))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("session", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, "/api/sync/admin/key1/devices/1", strings.NewReader(`{"name":"x"}`))
		req.Header.Set("Cookie", authedSessionCookie(t, s))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
	})
}
