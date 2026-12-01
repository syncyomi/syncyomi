package harness

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSyncServerCapabilities_ReadsFeaturesAndSuggestedParts(t *testing.T) {
	var token string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token = r.Header.Get("X-API-Token")
		if r.URL.Path != "/api/sync/v2/capabilities" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"version":2,"features":["parts"],"fullSync":{"parts":4}}`))
	}))
	t.Cleanup(api.Close)
	srv := &SyncServer{BaseURL: api.URL, APIKey: "key-1"}

	got, err := srv.Capabilities(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if token != "key-1" {
		t.Errorf("sent token %q, want key-1", token)
	}
	if !got.HasFeature("parts") || got.HasFeature("other") {
		t.Errorf("features = %v, want exactly parts", got.Features)
	}
	if got.SuggestedParts != 4 {
		t.Errorf("suggested parts = %d, want 4", got.SuggestedParts)
	}
}

func TestSyncServerCapabilities_ReportsARejectedKey(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(api.Close)
	srv := &SyncServer{BaseURL: api.URL}

	if _, err := srv.Capabilities(context.Background()); err == nil {
		t.Error("want an error for a 401, got none")
	}
}
