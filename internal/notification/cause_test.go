package notification

import (
	"encoding/json"
	"os"
	"testing"
)

type failureCase struct {
	Name   string `json:"name"`
	Detail string `json:"detail"`
	Kind   string `json:"kind"`
}

func failureCases(t *testing.T) []failureCase {
	t.Helper()

	raw, err := os.ReadFile("../../web/src/components/keys/syncFailure.cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []failureCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	if len(cases) == 0 {
		t.Fatal("fixture holds no cases")
	}

	return cases
}

func TestFailureKind_AgreesWithTheWebUI(t *testing.T) {
	for _, tc := range failureCases(t) {
		t.Run(tc.Name, func(t *testing.T) {
			got := failureKind(tc.Detail)

			if string(got) != tc.Kind {
				t.Errorf("failureKind(%q): got %q, want %q", tc.Detail, got, tc.Kind)
			}
		})
	}
}

func TestFailureCause(t *testing.T) {
	tests := []struct {
		kind string
		want string
	}{
		{"too-large", "The upload was bigger than the upload size limit."},
		{"damaged-upload", "The upload arrived incomplete."},
		{"unreadable-backup", "The server could not read the upload."},
		{"rejected-request", "The app sent a request this server does not accept."},
		{"blocked", "A proxy or firewall turned the sync away."},
		{"gateway", "The reverse proxy could not reach SyncYomi."},
		{"server-error", "The server ran into an error."},
		{"out-of-memory", "The device ran out of memory preparing the library."},
		{"capabilities", "The app could not ask the server what it supports."},
		{"older-push", "The upload with the older sync method did not go through."},
		{"older-download", "The download with the older sync method did not go through."},
		{"redirect", "The server address in the app redirects elsewhere."},
		{"invalid-header", "The API key or device name has a character that cannot be sent."},
		{"unknown", ""},
	}
	details := map[string]string{}
	for _, tc := range failureCases(t) {
		details[tc.Kind] = tc.Detail
	}

	for _, tc := range tests {
		t.Run(tc.kind, func(t *testing.T) {
			detail, covered := details[tc.kind]
			if !covered {
				t.Fatalf("fixture has no case of kind %q", tc.kind)
			}

			got := failureCause(detail)

			if got != tc.want {
				t.Errorf("failureCause(%q): got %q, want %q", detail, got, tc.want)
			}
		})
	}
}
