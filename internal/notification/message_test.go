package notification

import (
	"strings"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

func TestCompose(t *testing.T) {
	pixel := &domain.NotificationDevice{Name: "Pixel 9"}
	phone := &domain.NotificationKey{Name: "phone"}

	tests := []struct {
		name        string
		payload     domain.NotificationPayload
		wantTitle   string
		wantSummary string
	}{
		{
			name:        "sync started",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventSyncStarted, Device: pixel, Key: phone},
			wantTitle:   "Sync started",
			wantSummary: "Pixel 9 started syncing to phone.",
		},
		{
			name:        "sync completed",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventSyncSuccess, Device: pixel, Key: phone},
			wantTitle:   "Sync completed",
			wantSummary: "Pixel 9 finished syncing to phone.",
		},
		{
			name:        "sync completed in a known time",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventSyncSuccess, Device: pixel, Key: phone, Sync: &domain.NotificationSync{DurationMS: 3200}},
			wantTitle:   "Sync completed",
			wantSummary: "Pixel 9 finished syncing to phone in 3.2 s.",
		},
		{
			name:        "sync completed in a known time without a key name",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventSyncSuccess, Device: pixel, Sync: &domain.NotificationSync{DurationMS: 65000}},
			wantTitle:   "Sync completed",
			wantSummary: "Pixel 9 finished syncing in 1 min 5 s.",
		},
		{
			name:        "sync failed after a known time",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventSyncFailed, Device: pixel, Key: phone, Sync: &domain.NotificationSync{DurationMS: 3200}},
			wantTitle:   "Sync failed",
			wantSummary: "Pixel 9 could not sync to phone.",
		},
		{
			name:        "sync error after a known time",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventSyncError, Device: pixel, Key: phone, Sync: &domain.NotificationSync{DurationMS: 3200}},
			wantTitle:   "Sync error",
			wantSummary: "Pixel 9 ran into an error while syncing to phone.",
		},
		{
			name:        "sync cancelled after a known time",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventSyncCancelled, Device: pixel, Key: phone, Sync: &domain.NotificationSync{DurationMS: 3200}},
			wantTitle:   "Sync cancelled",
			wantSummary: "Pixel 9 cancelled the sync to phone.",
		},
		{
			name:        "sync failed",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventSyncFailed, Device: pixel, Key: phone},
			wantTitle:   "Sync failed",
			wantSummary: "Pixel 9 could not sync to phone.",
		},
		{
			name:        "sync error",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventSyncError, Device: pixel, Key: phone},
			wantTitle:   "Sync error",
			wantSummary: "Pixel 9 ran into an error while syncing to phone.",
		},
		{
			name:        "sync cancelled",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventSyncCancelled, Device: pixel, Key: phone},
			wantTitle:   "Sync cancelled",
			wantSummary: "Pixel 9 cancelled the sync to phone.",
		},
		{
			name:        "device without a name",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventSyncSuccess, Device: &domain.NotificationDevice{ID: "dev-1"}, Key: phone},
			wantTitle:   "Sync completed",
			wantSummary: "A device finished syncing to phone.",
		},
		{
			name:        "unknown device and key",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventSyncFailed},
			wantTitle:   "Sync failed",
			wantSummary: "A device could not sync.",
		},
		{
			name: "update available",
			payload: domain.NotificationPayload{
				Event:  domain.NotificationEventAppUpdateAvailable,
				Update: &domain.NotificationUpdate{CurrentVersion: "1.8.1", NewVersion: "v1.9.0"},
			},
			wantTitle:   "Update available",
			wantSummary: "SyncYomi 1.9.0 is available, you run 1.8.1.",
		},
		{
			name: "update without the running version",
			payload: domain.NotificationPayload{
				Event:  domain.NotificationEventAppUpdateAvailable,
				Update: &domain.NotificationUpdate{NewVersion: "1.9.0"},
			},
			wantTitle:   "Update available",
			wantSummary: "SyncYomi 1.9.0 is available.",
		},
		{
			name:        "password changed",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventPasswordChanged},
			wantTitle:   "Password changed",
			wantSummary: "The web UI password was changed.",
		},
		{
			name:        "passkey added",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventPasskeyAdded, Passkey: &domain.NotificationPasskey{Name: "Laptop"}},
			wantTitle:   "Passkey added",
			wantSummary: "A passkey named Laptop was added for the web UI.",
		},
		{
			name: "login blocked",
			payload: domain.NotificationPayload{
				Event:      domain.NotificationEventLoginBlocked,
				LoginBlock: &domain.NotificationLoginBlock{Address: "203.0.113.7", Duration: 15 * time.Minute},
			},
			wantTitle:   "Login blocked",
			wantSummary: "203.0.113.7 is blocked for 15 minutes after too many failed logins.",
		},
		{
			name:        "login blocked without an address",
			payload:     domain.NotificationPayload{Event: domain.NotificationEventLoginBlocked},
			wantTitle:   "Login blocked",
			wantSummary: "An address was blocked after too many failed logins.",
		},
		{
			name: "names made of spaces count as unknown",
			payload: domain.NotificationPayload{
				Event:  domain.NotificationEventSyncSuccess,
				Device: &domain.NotificationDevice{Name: "  "},
				Key:    &domain.NotificationKey{Name: " \t"},
			},
			wantTitle:   "Sync completed",
			wantSummary: "A device finished syncing.",
		},
		{
			name: "login blocked for a part of a minute",
			payload: domain.NotificationPayload{
				Event:      domain.NotificationEventLoginBlocked,
				LoginBlock: &domain.NotificationLoginBlock{Address: "203.0.113.7", Duration: 30 * time.Second},
			},
			wantTitle:   "Login blocked",
			wantSummary: "203.0.113.7 is blocked for 1 minute after too many failed logins.",
		},
		{
			name: "login blocked for an unknown time",
			payload: domain.NotificationPayload{
				Event:      domain.NotificationEventLoginBlocked,
				LoginBlock: &domain.NotificationLoginBlock{Address: "203.0.113.7"},
			},
			wantTitle:   "Login blocked",
			wantSummary: "203.0.113.7 was blocked after too many failed logins.",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			title, summary := compose(tc.payload, plainWording())

			if title != tc.wantTitle {
				t.Errorf("title: got %q, want %q", title, tc.wantTitle)
			}
			if summary != tc.wantSummary {
				t.Errorf("summary: got %q, want %q", summary, tc.wantSummary)
			}
			if strings.ContainsAny(title+summary, "*!") {
				t.Errorf("%q / %q: want plain text without markup or exclamation marks", title, summary)
			}
		})
	}
}

func TestOptions_Link(t *testing.T) {
	tests := []struct {
		name  string
		opts  Options
		event domain.NotificationEvent
		want  string
	}{
		{"no public URL", Options{BaseURL: "/"}, domain.NotificationEventSyncSuccess, ""},
		{"sync events open the keys page", Options{PublicURL: "https://sync.example.com", BaseURL: "/"}, domain.NotificationEventSyncFailed, "https://sync.example.com/keys"},
		{"sync started", Options{PublicURL: "https://sync.example.com", BaseURL: "/"}, domain.NotificationEventSyncStarted, "https://sync.example.com/keys"},
		{"updates open what's new", Options{PublicURL: "https://sync.example.com", BaseURL: "/"}, domain.NotificationEventAppUpdateAvailable, "https://sync.example.com/whats-new"},
		{"password changed opens settings", Options{PublicURL: "https://sync.example.com", BaseURL: "/"}, domain.NotificationEventPasswordChanged, "https://sync.example.com/settings"},
		{"passkey added opens settings", Options{PublicURL: "https://sync.example.com", BaseURL: "/"}, domain.NotificationEventPasskeyAdded, "https://sync.example.com/settings"},
		{"login blocked opens settings", Options{PublicURL: "https://sync.example.com", BaseURL: "/"}, domain.NotificationEventLoginBlocked, "https://sync.example.com/settings"},
		{"base path is added", Options{PublicURL: "https://example.com", BaseURL: "/SyncYomi/"}, domain.NotificationEventSyncSuccess, "https://example.com/SyncYomi/keys"},
		{"base path without slashes", Options{PublicURL: "https://example.com/", BaseURL: "SyncYomi"}, domain.NotificationEventSyncSuccess, "https://example.com/SyncYomi/keys"},
		{"base path already in the public URL", Options{PublicURL: "https://example.com/SyncYomi", BaseURL: "/SyncYomi/"}, domain.NotificationEventSyncSuccess, "https://example.com/SyncYomi/keys"},
		{"base path already in the public URL with a trailing slash", Options{PublicURL: "https://example.com/SyncYomi/", BaseURL: "/SyncYomi"}, domain.NotificationEventSyncSuccess, "https://example.com/SyncYomi/keys"},
		{"base path at the end of a longer path", Options{PublicURL: "https://example.com/apps/SyncYomi", BaseURL: "/SyncYomi/"}, domain.NotificationEventSyncSuccess, "https://example.com/apps/SyncYomi/keys"},
		{"host named like the base path", Options{PublicURL: "http://syncyomi", BaseURL: "/syncyomi/"}, domain.NotificationEventSyncSuccess, "http://syncyomi/syncyomi/keys"},
		{"host ending in the base path", Options{PublicURL: "https://example.com", BaseURL: "/example.com/"}, domain.NotificationEventSyncSuccess, "https://example.com/example.com/keys"},
		{"public URL with its own path", Options{PublicURL: "https://example.com/apps", BaseURL: "/SyncYomi/"}, domain.NotificationEventSyncSuccess, "https://example.com/apps/SyncYomi/keys"},
		{"path that only ends like the base path", Options{PublicURL: "https://example.com/MySyncYomi", BaseURL: "/SyncYomi/"}, domain.NotificationEventSyncSuccess, "https://example.com/MySyncYomi/SyncYomi/keys"},
		{"empty base path", Options{PublicURL: "http://192.168.1.5:8282"}, domain.NotificationEventSyncSuccess, "http://192.168.1.5:8282/keys"},
		{"root base path and trailing slash", Options{PublicURL: "http://192.168.1.5:8282/", BaseURL: "/"}, domain.NotificationEventSyncSuccess, "http://192.168.1.5:8282/keys"},
		{"unparsable public URL", Options{PublicURL: "http://bad host", BaseURL: "/"}, domain.NotificationEventSyncSuccess, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.opts.link(tc.event)

			if got != tc.want {
				t.Errorf("link: got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestOptions_Prepare(t *testing.T) {
	opts := Options{PublicURL: "https://sync.example.com", BaseURL: "/"}
	stamp := time.Date(2026, 12, 7, 10, 30, 0, 0, time.UTC)

	t.Run("fills the wording, the cause and the link from the structured parts", func(t *testing.T) {
		got := opts.prepare(domain.NotificationEventSyncFailed, domain.NotificationPayload{
			Timestamp: stamp,
			Device:    &domain.NotificationDevice{Name: "Pixel 9"},
			Key:       &domain.NotificationKey{Name: "phone"},
			Failure:   &domain.NotificationFailure{Detail: "Failed to sync: 502 Bad Gateway"},
		})

		if got.Event != domain.NotificationEventSyncFailed || got.Title != "Sync failed" || got.Summary != "Pixel 9 could not sync to phone." {
			t.Errorf("got event %q, title %q, summary %q", got.Event, got.Title, got.Summary)
		}
		if got.Failure == nil || got.Failure.Cause != "The reverse proxy could not reach SyncYomi." || got.Failure.Detail != "Failed to sync: 502 Bad Gateway" {
			t.Errorf("failure: got %+v, want the cause next to the raw detail", got.Failure)
		}
		if got.Link != "https://sync.example.com/keys" {
			t.Errorf("link: got %q, want the keys page", got.Link)
		}
		if !got.Timestamp.Equal(stamp) {
			t.Errorf("timestamp: got %v, want %v", got.Timestamp, stamp)
		}
	})

	t.Run("does not change the caller's failure", func(t *testing.T) {
		failure := &domain.NotificationFailure{Detail: "Failed to push sync data"}

		opts.prepare(domain.NotificationEventSyncFailed, domain.NotificationPayload{Failure: failure})

		if failure.Cause != "" {
			t.Errorf("caller's failure was changed: %+v", failure)
		}
	})

	t.Run("leaves the link out without a public URL", func(t *testing.T) {
		got := Options{BaseURL: "/"}.prepare(domain.NotificationEventSyncSuccess, domain.NotificationPayload{})

		if got.Link != "" {
			t.Errorf("link: got %q, want none", got.Link)
		}
	})

	t.Run("keeps the time the publisher set", func(t *testing.T) {
		got := opts.prepare(domain.NotificationEventSyncSuccess, domain.NotificationPayload{})

		if !got.Timestamp.IsZero() {
			t.Errorf("timestamp: got %v, want the publisher's value untouched", got.Timestamp)
		}
	})
}
