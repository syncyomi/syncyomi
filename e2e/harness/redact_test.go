package harness

import (
	"strings"
	"testing"
)

func TestRedactSyncAPIKey(t *testing.T) {
	tests := []struct {
		name string
		xml  string
		want string
	}{
		{
			name: "replaces the key and keeps the rest",
			xml:  `<map><string name="sync_client_host">http://10.0.2.2:8790</string><string name="sync_client_api_key">s3cret-key</string><int name="sync_service" value="1" /></map>`,
			want: `<map><string name="sync_client_host">http://10.0.2.2:8790</string><string name="sync_client_api_key">[redacted]</string><int name="sync_service" value="1" /></map>`,
		},
		{
			name: "replaces a key that spans lines",
			xml:  "<map>\n    <string name=\"sync_client_api_key\">a\nb</string>\n</map>",
			want: "<map>\n    <string name=\"sync_client_api_key\">[redacted]</string>\n</map>",
		},
		{
			name: "leaves an empty key empty",
			xml:  `<map><string name="sync_client_api_key"></string></map>`,
			want: `<map><string name="sync_client_api_key"></string></map>`,
		},
		{
			name: "leaves a document without the key alone",
			xml:  `<map><string name="other">v</string></map>`,
			want: `<map><string name="other">v</string></map>`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := RedactSyncAPIKey(tc.xml)

			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			if strings.Contains(got, "s3cret-key") {
				t.Errorf("the key survived: %q", got)
			}
		})
	}
}
