package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/sync"
)

func partRequest(t *testing.T, mock *mockSyncService, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v2/merge", bytes.NewReader(encodedBackup(t, "/m")))
	req.Header.Set("X-API-Token", "key1")
	req.Header.Set("X-Device-ID", "d")
	for k, v := range headers {
		req.Header[k] = []string{v}
	}
	rec := httptest.NewRecorder()
	newRouter(mock, 0).ServeHTTP(rec, req)
	return rec
}

func TestSyncV2_mergePartHeader(t *testing.T) {
	tests := []struct {
		name     string
		headers  map[string]string
		wantPart *sync.Part
		wantBad  bool
	}{
		{name: "first of one", headers: map[string]string{"X-Sync-Full": "true", "X-Sync-Part": "0/1"}, wantPart: &sync.Part{Index: 0, Count: 1}},
		{name: "middle part", headers: map[string]string{"X-Sync-Full": "true", "X-Sync-Part": "2/4"}, wantPart: &sync.Part{Index: 2, Count: 4}},
		{name: "last part of the maximum", headers: map[string]string{"X-Sync-Full": "TRUE", "X-Sync-Part": "1023/1024"}, wantPart: &sync.Part{Index: 1023, Count: 1024}},
		{name: "no part header", headers: map[string]string{"X-Sync-Full": "true"}},
		{name: "no part header and no full", headers: map[string]string{}},
		{name: "not numbers", headers: map[string]string{"X-Sync-Full": "true", "X-Sync-Part": "a/b"}, wantBad: true},
		{name: "no slash", headers: map[string]string{"X-Sync-Full": "true", "X-Sync-Part": "1"}, wantBad: true},
		{name: "empty value", headers: map[string]string{"X-Sync-Full": "true", "X-Sync-Part": ""}, wantBad: true},
		{name: "index equal to count", headers: map[string]string{"X-Sync-Full": "true", "X-Sync-Part": "4/4"}, wantBad: true},
		{name: "index above count", headers: map[string]string{"X-Sync-Full": "true", "X-Sync-Part": "9/4"}, wantBad: true},
		{name: "count zero", headers: map[string]string{"X-Sync-Full": "true", "X-Sync-Part": "0/0"}, wantBad: true},
		{name: "count 1025", headers: map[string]string{"X-Sync-Full": "true", "X-Sync-Part": "0/1025"}, wantBad: true},
		{name: "negative index", headers: map[string]string{"X-Sync-Full": "true", "X-Sync-Part": "-1/4"}, wantBad: true},
		{name: "part without X-Sync-Full", headers: map[string]string{"X-Sync-Part": "0/2"}, wantBad: true},
		{name: "part with X-Sync-Full false", headers: map[string]string{"X-Sync-Full": "false", "X-Sync-Part": "0/2"}, wantBad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockSyncService{mergeResp: &sync.MergeResponse{Backup: &pb.Backup{}}}

			rec := partRequest(t, mock, tt.headers)

			if tt.wantBad {
				if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "X-Sync-Part") {
					t.Errorf("status = %d body = %s, want 400 naming X-Sync-Part", rec.Code, rec.Body.String())
				}
				if mock.mergeReq != nil {
					t.Error("merge called, want the request rejected before it")
				}
				return
			}
			if rec.Code != http.StatusOK || mock.mergeReq == nil {
				t.Fatalf("status = %d merge called = %v", rec.Code, mock.mergeReq != nil)
			}
			if got := mock.mergeReq.Part; (got == nil) != (tt.wantPart == nil) || got != nil && *got != *tt.wantPart {
				t.Errorf("merge part = %v, want %v", got, tt.wantPart)
			}
		})
	}
}

func TestSyncV2_mergeEchoesThePartOnlyWhenTheServerAnsweredInPartMode(t *testing.T) {
	part := sync.Part{Index: 1, Count: 3}
	tests := []struct {
		name string
		resp *sync.MergeResponse
		want string
	}{
		{name: "part answer", resp: &sync.MergeResponse{Backup: &pb.Backup{}, Part: &part}, want: "1/3"},
		{name: "answer without a part", resp: &sync.MergeResponse{Backup: &pb.Backup{}}, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := partRequest(t, &mockSyncService{mergeResp: tt.resp}, map[string]string{"X-Sync-Full": "true", "X-Sync-Part": "1/3"})

			values, present := rec.Header()["X-Sync-Part"]
			if tt.want == "" && present || tt.want != "" && (len(values) != 1 || values[0] != tt.want) {
				t.Errorf("X-Sync-Part = %v, want %q", values, tt.want)
			}
		})
	}
}

func TestSyncV2_mergeNamesTheOutsidePartMangaInTheBadRequest(t *testing.T) {
	outside := fmt.Errorf("merge: %w", sync.ErrMangaOutsidePart)
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "manga outside the part", err: outside, want: "outside"},
		{name: "any other bad payload", err: sync.ErrBadPayload, want: "body is not a valid backup"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := partRequest(t, &mockSyncService{mergeErr: tt.err}, map[string]string{"X-Sync-Full": "true", "X-Sync-Part": "0/2"})

			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("status = %d body = %s, want 400 containing %q", rec.Code, rec.Body.String(), tt.want)
			}
		})
	}
}

func TestSyncV2_capabilitiesAdvertisePartsAndTheSuggestedCount(t *testing.T) {
	for _, parts := range []int{1, 2, 39, 1024} {
		t.Run(fmt.Sprintf("%d parts", parts), func(t *testing.T) {
			mock := &mockSyncService{suggestedParts: parts}
			req := httptest.NewRequest(http.MethodGet, "/v2/capabilities", nil)
			req.Header.Set("X-API-Token", "key1")
			rec := httptest.NewRecorder()

			newRouter(mock, 0).ServeHTTP(rec, req)

			var caps map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &caps); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("status = %d err = %v body = %s", rec.Code, err, rec.Body.String())
			}
			features, _ := caps["features"].([]any)
			fullSync, _ := caps["fullSync"].(map[string]any)
			if !slices.Equal(features, []any{sync.FeatureParts, sync.FeatureItems, sync.FeatureKnownFields, sync.FeatureTrackerUnlinks, sync.FeatureKeepsUnstatedLists}) || fullSync["parts"] != float64(parts) {
				t.Errorf("features = %v fullSync = %v, want [%s %s %s %s %s] and parts = %d", caps["features"], caps["fullSync"], sync.FeatureParts, sync.FeatureItems, sync.FeatureKnownFields, sync.FeatureTrackerUnlinks, sync.FeatureKeepsUnstatedLists, parts)
			}
			if caps["version"] != float64(2) || caps["merge"] != "/api/sync/v2/merge" || caps["snapshot"] != "/api/sync/v2/snapshot" || caps["deletions"] != "/api/sync/v2/deletions" {
				t.Errorf("existing capabilities lost: %v", caps)
			}
			if mock.suggestedPartsKey != "key1" {
				t.Errorf("parts suggested for key %q, want the X-API-Token key1", mock.suggestedPartsKey)
			}
		})
	}
}

func TestSyncV2_capabilitiesFailWhenThePartsCannotBeSuggested(t *testing.T) {
	rec := httptest.NewRecorder()

	newRouter(&mockSyncService{suggestedPartsErr: errors.New("db")}, 0).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v2/capabilities", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
}
