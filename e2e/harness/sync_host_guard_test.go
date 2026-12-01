package harness

import (
	"strconv"
	"testing"
)

func TestSyncHostFromPrefs(t *testing.T) {
	tests := []struct {
		name string
		xml  string
		want string
	}{
		{name: "the seeded host", xml: prefsXML(SyncPrefs{Host: "http://10.0.2.2:8790", APIKey: "k"}), want: "http://10.0.2.2:8790"},
		{name: "a host among other preferences", xml: `<map><string name="a">x</string><string name="sync_client_host">https://example.org</string><string name="sync_client_api_key">k</string></map>`, want: "https://example.org"},
		{name: "an empty host", xml: `<map><string name="sync_client_host"></string></map>`, want: ""},
		{name: "a self-closed empty host", xml: `<map><string name="sync_client_host" /></map>`, want: ""},
		{name: "no host preference", xml: `<map><string name="sync_client_api_key">k</string></map>`, want: ""},
		{name: "an escaped host", xml: `<map><string name="sync_client_host">http://h/?a=1&amp;b=2</string></map>`, want: "http://h/?a=1&b=2"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := SyncHostFromPrefs(tc.xml); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCheckSyncHost(t *testing.T) {
	local := []string{"http://10.0.2.2:8790"}
	tests := []struct {
		name    string
		host    string
		allowed []string
		wantErr bool
	}{
		{name: "the local server", host: "http://10.0.2.2:8790", allowed: local},
		{name: "one of several local servers", host: "http://10.0.2.2:8791", allowed: []string{"http://10.0.2.2:8790", "http://10.0.2.2:8791"}},
		{name: "an https host", host: "https://10.0.2.2:8790", allowed: local, wantErr: true},
		{name: "another address", host: "http://192.168.1.20:8790", allowed: local, wantErr: true},
		{name: "a public host", host: "https://sync.example.org", allowed: local, wantErr: true},
		{name: "an empty host", host: "", allowed: local, wantErr: true},
		{name: "a trailing slash", host: "http://10.0.2.2:8790/", allowed: local, wantErr: true},
		{name: "a trailing path", host: "http://10.0.2.2:8790/api", allowed: local, wantErr: true},
		{name: "another port", host: "http://10.0.2.2:8791", allowed: local, wantErr: true},
		{name: "a host that only starts like the local one", host: "http://10.0.2.2:87901", allowed: local, wantErr: true},
		{name: "no allowed host", host: "http://10.0.2.2:8790", allowed: nil, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckSyncHost(tc.host, tc.allowed)

			if (err != nil) != tc.wantErr {
				t.Errorf("error = %v, want error %v", err, tc.wantErr)
			}
		})
	}
}

func TestCheckSyncPrefs(t *testing.T) {
	local := []string{"http://10.0.2.2:8790"}
	withService := func(host string, service int) string {
		return `<map><string name="sync_client_host">` + host + `</string><int name="sync_service" value="` + strconv.Itoa(service) + `" /></map>`
	}
	tests := []struct {
		name    string
		xml     string
		wantErr bool
	}{
		{name: "syncyomi on the local server", xml: prefsXML(SyncPrefs{Host: "http://10.0.2.2:8790", APIKey: "k"})},
		{name: "google drive with the local host", xml: withService("http://10.0.2.2:8790", 2), wantErr: true},
		{name: "sync off with the local host", xml: withService("http://10.0.2.2:8790", 0), wantErr: true},
		{name: "no service preference", xml: `<map><string name="sync_client_host">http://10.0.2.2:8790</string></map>`, wantErr: true},
		{name: "syncyomi on another host", xml: withService("https://sync.example.org", 1), wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckSyncPrefs(tc.xml, local)

			if (err != nil) != tc.wantErr {
				t.Errorf("error = %v, want error %v", err, tc.wantErr)
			}
		})
	}
}
