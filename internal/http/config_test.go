package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

const detectedAddress = "192.168.0.14"

func getConfigAsSession(t *testing.T, s Server) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	req.Header.Set("Cookie", authedSessionCookie(t, s))
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("got status %v, want %v", rec.Code, http.StatusOK)
	}
	return rec
}

func networkAddressesField(t *testing.T, rec *httptest.ResponseRecorder) json.RawMessage {
	t.Helper()
	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding %q: %v", rec.Body.String(), err)
	}
	field, ok := body["network_addresses"]
	if !ok {
		t.Fatalf("body %q has no network_addresses", rec.Body.String())
	}
	return field
}

func TestServer_ConfigListsTheNetworkAddresses(t *testing.T) {
	s := newRoutingTestServer()
	s.networkAddresses = func() ([]string, error) { return []string{detectedAddress, "10.0.0.5"}, nil }

	field := networkAddressesField(t, getConfigAsSession(t, s))

	var got []string
	if err := json.Unmarshal(field, &got); err != nil {
		t.Fatalf("network_addresses = %s, want an array of strings: %v", field, err)
	}
	if want := []string{detectedAddress, "10.0.0.5"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestServer_ConfigListsNoNetworkAddressesWhenNoneAreFound(t *testing.T) {
	s := newRoutingTestServer()
	s.networkAddresses = func() ([]string, error) { return nil, nil }

	field := networkAddressesField(t, getConfigAsSession(t, s))

	if string(field) != "[]" {
		t.Errorf("network_addresses = %s, want []", field)
	}
}

func TestServer_ConfigStillAnswersWhenTheAddressLookupFails(t *testing.T) {
	logs := &lockedBuffer{}
	s := newRoutingTestServer()
	s.log = zerolog.New(logs).Level(zerolog.DebugLevel)
	s.networkAddresses = func() ([]string, error) { return nil, errTest }

	field := networkAddressesField(t, getConfigAsSession(t, s))

	if string(field) != "[]" {
		t.Errorf("network_addresses = %s, want []", field)
	}
	if got := logs.String(); !strings.Contains(got, `"level":"debug"`) || !strings.Contains(got, errTest.Error()) {
		t.Errorf("log output = %q, want a debug entry with the lookup error", got)
	}
}

func TestServer_NetworkAddressesStayBehindTheSession(t *testing.T) {
	s := newRoutingTestServer()
	s.networkAddresses = func() ([]string, error) { return []string{detectedAddress}, nil }
	handler := s.Handler()
	requests := []struct {
		name string
		req  func() *http.Request
	}{
		{"config without a session", func() *http.Request { return httptest.NewRequest(http.MethodGet, "/api/config", nil) }},
		{"config with an API key", func() *http.Request {
			req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
			req.Header.Set("X-API-Token", routingTestKey)
			return req
		}},
		{"auth capabilities", func() *http.Request { return httptest.NewRequest(http.MethodGet, "/api/auth/capabilities", nil) }},
		{"auth validate", func() *http.Request { return httptest.NewRequest(http.MethodGet, "/api/auth/validate", nil) }},
		{"onboarding", func() *http.Request { return httptest.NewRequest(http.MethodGet, "/api/auth/onboard", nil) }},
		{"sync capabilities with an API key", func() *http.Request {
			req := httptest.NewRequest(http.MethodGet, "/api/sync/v2/capabilities", nil)
			req.Header.Set("X-API-Token", routingTestKey)
			return req
		}},
	}

	for _, tc := range requests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, tc.req())

			if body := rec.Body.String(); strings.Contains(body, "network_addresses") || strings.Contains(body, detectedAddress) {
				t.Errorf("status %d, body %q, want no network addresses", rec.Code, body)
			}
		})
	}
}

func TestServer_ConfigNamesTheDatabase(t *testing.T) {
	for configured, want := range map[string]string{"postgres": "postgres", "sqlite": "sqlite", "": "sqlite"} {
		s := newRoutingTestServer()
		s.config.Config.DatabaseType = configured

		var body map[string]any
		if err := json.Unmarshal(getConfigAsSession(t, s).Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}

		if got := body["database_type"]; got != want {
			t.Errorf("databaseType %q: got database_type %v, want %q", configured, got, want)
		}
	}
}

func TestServer_ConfigReportsThePublicURL(t *testing.T) {
	tests := []struct {
		name      string
		publicURL string
	}{
		{"set", "https://sync.example.com"},
		{"not set", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newRoutingTestServer()
			s.config.Config.PublicURL = tc.publicURL

			rec := getConfigAsSession(t, s)

			var body map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decoding %q: %v", rec.Body.String(), err)
			}
			var got string
			if err := json.Unmarshal(body["public_url"], &got); err != nil {
				t.Fatalf("public_url = %s, want a string: %v", body["public_url"], err)
			}
			if got != tc.publicURL {
				t.Errorf("public_url = %q, want %q", got, tc.publicURL)
			}
		})
	}
}
