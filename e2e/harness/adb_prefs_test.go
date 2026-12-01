package harness

import (
	"strings"
	"testing"
)

func TestPrefsXML_TurnsSyncOnOnlyWithAHost(t *testing.T) {
	tests := []struct {
		name        string
		prefs       SyncPrefs
		wantService string
	}{
		{name: "a host", prefs: SyncPrefs{Host: "http://10.0.2.2:8790", APIKey: "k"}, wantService: `<int name="sync_service" value="1" />`},
		{name: "no host", prefs: SyncPrefs{}, wantService: `<int name="sync_service" value="0" />`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := prefsXML(tc.prefs)

			if !strings.Contains(got, tc.wantService) {
				t.Errorf("prefs do not contain %s:\n%s", tc.wantService, got)
			}
		})
	}
}
