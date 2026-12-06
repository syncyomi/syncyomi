package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizePublicURL(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{name: "unset", raw: "", want: ""},
		{name: "blank", raw: "   ", want: ""},
		{name: "https address", raw: "https://sync.example.com", want: "https://sync.example.com"},
		{name: "trailing slash and spaces", raw: " https://sync.example.com/ ", want: "https://sync.example.com"},
		{name: "http address with a port", raw: "http://192.168.1.5:8282", want: "http://192.168.1.5:8282"},
		{name: "address under a path", raw: "https://example.com/SyncYomi/", want: "https://example.com/SyncYomi"},
		{name: "upper-case scheme", raw: "HTTPS://sync.example.com", want: "https://sync.example.com"},
		{name: "missing scheme", raw: "sync.example.com", wantErr: true},
		{name: "relative path", raw: "/SyncYomi/", wantErr: true},
		{name: "other scheme", raw: "ftp://sync.example.com", wantErr: true},
		{name: "javascript scheme", raw: "javascript:alert(1)", wantErr: true},
		{name: "scheme without a host", raw: "https://", wantErr: true},
		{name: "credentials", raw: "https://user:secret@sync.example.com", wantErr: true},
		{name: "query", raw: "https://sync.example.com/?next=1", wantErr: true},
		{name: "fragment", raw: "https://sync.example.com/#keys", wantErr: true},
		{name: "unparsable", raw: "https://sync.example.com:port", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizePublicURL(tc.raw)

			if (err != nil) != tc.wantErr {
				t.Fatalf("normalizePublicURL(%q): got err %v, wantErr %v", tc.raw, err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("normalizePublicURL(%q): got %q, want %q", tc.raw, got, tc.want)
			}
			if err != nil && strings.Contains(err.Error(), "secret") {
				t.Errorf("error %q repeats the credentials", err)
			}
		})
	}
}

func TestNew_publicURL(t *testing.T) {
	t.Run("has no public URL by default", func(t *testing.T) {
		dir := t.TempDir()
		writeConfigFile(t, dir, "host = \"127.0.0.1\"\nsessionSecret = \"abc\"\n")

		c, _ := loadConfig(t, dir)

		if c.Config.PublicURL != "" || c.PublicURLErr != nil {
			t.Errorf("public URL = %q, err = %v, want neither", c.Config.PublicURL, c.PublicURLErr)
		}
	})

	t.Run("reads and tidies the public URL", func(t *testing.T) {
		dir := t.TempDir()
		writeConfigFile(t, dir, "host = \"127.0.0.1\"\nsessionSecret = \"abc\"\npublicUrl = \"https://sync.example.com/\"\n")

		c, _ := loadConfig(t, dir)

		if c.Config.PublicURL != "https://sync.example.com" || c.PublicURLErr != nil {
			t.Errorf("public URL = %q, err = %v, want https://sync.example.com", c.Config.PublicURL, c.PublicURLErr)
		}
	})

	t.Run("starts without a public URL and says why when the value cannot work", func(t *testing.T) {
		dir := t.TempDir()
		writeConfigFile(t, dir, "host = \"127.0.0.1\"\nsessionSecret = \"abc\"\npublicUrl = \"sync.example.com\"\n")

		c, _ := loadConfig(t, dir)

		if c.Config.PublicURL != "" {
			t.Errorf("public URL = %q, want none", c.Config.PublicURL)
		}
		if c.PublicURLErr == nil || !strings.Contains(c.PublicURLErr.Error(), "publicUrl") ||
			!strings.Contains(c.PublicURLErr.Error(), filepath.Join(dir, "config.toml")) {
			t.Errorf("PublicURLErr = %v, want the config file and the setting named", c.PublicURLErr)
		}
	})

	t.Run("documents the setting in a generated config", func(t *testing.T) {
		dir := t.TempDir()

		loadConfig(t, dir)

		if generated := readConfigFile(t, filepath.Join(dir, "config.toml")); !strings.Contains(generated, "#publicUrl = \"\"") {
			t.Errorf("generated config does not document publicUrl:\n%s", generated)
		}
	})
}
