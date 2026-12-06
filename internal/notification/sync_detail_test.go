package notification

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

type syncHistoryCases struct {
	Changes []struct {
		Name    string             `json:"name"`
		Changes domain.SyncChanges `json:"changes"`
		Line    string             `json:"line"`
		Short   string             `json:"short"`
	} `json:"changes"`
	Durations []struct {
		MS   int64  `json:"ms"`
		Text string `json:"text"`
	} `json:"durations"`
}

func sharedSyncHistoryCases(t *testing.T) syncHistoryCases {
	t.Helper()

	raw, err := os.ReadFile("../../web/src/components/keys/syncHistory.cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases syncHistoryCases
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	if len(cases.Changes) == 0 || len(cases.Durations) == 0 {
		t.Fatal("fixture holds no cases")
	}

	return cases
}

func TestDescribeChanges_AgreesWithTheWebUI(t *testing.T) {
	for _, tc := range sharedSyncHistoryCases(t).Changes {
		t.Run(tc.Name, func(t *testing.T) {
			if got := describeChanges(tc.Changes, 0); got != tc.Line {
				t.Errorf("every kind: got %q, want %q", got, tc.Line)
			}
			if got := describeChanges(tc.Changes, notifiedChangeKinds); got != tc.Short {
				t.Errorf("in a notification: got %q, want %q", got, tc.Short)
			}
		})
	}
}

func TestFormatDuration_AgreesWithTheWebUI(t *testing.T) {
	for _, tc := range sharedSyncHistoryCases(t).Durations {
		t.Run(tc.Text, func(t *testing.T) {
			if got := formatDuration(tc.MS); got != tc.Text {
				t.Errorf("formatDuration(%d): got %q, want %q", tc.MS, got, tc.Text)
			}
		})
	}
}

var sampleChanges = domain.SyncChanges{ChaptersChanged: 12, ChaptersRead: 12, MangaAdded: 2, CategoriesChanged: 1, CategoriesRenamed: 1}

const sampleChangesJSON = `{
	"manga_added": 2, "manga_changed": 0, "manga_removed": 0,
	"chapters_added": 0, "chapters_changed": 12, "chapters_removed": 0, "chapters_read": 12,
	"categories_added": 0, "categories_changed": 1, "categories_removed": 0, "categories_renamed": 1,
	"history_changed": 0, "other_changed": 0
}`

const noChangesJSON = `{
	"manga_added": 0, "manga_changed": 0, "manga_removed": 0,
	"chapters_added": 0, "chapters_changed": 0, "chapters_removed": 0, "chapters_read": 0,
	"categories_added": 0, "categories_changed": 0, "categories_removed": 0, "categories_renamed": 0,
	"history_changed": 0, "other_changed": 0
}`

func withSync(payload domain.NotificationPayload, sync domain.NotificationSync) domain.NotificationPayload {
	payload.Sync = &sync

	return payload
}

func changedSyncPayload() domain.NotificationPayload {
	return withSync(successPayload(), domain.NotificationSync{
		Kind: domain.SyncLogKindDelta, DurationMS: 3200, UploadedItems: 15, SentItems: 4, Changes: sampleChanges,
	})
}

func unchangedSyncPayload() domain.NotificationPayload {
	return withSync(successPayload(), domain.NotificationSync{Kind: domain.SyncLogKindDelta, DurationMS: 8})
}

func failedSyncPayload() domain.NotificationPayload {
	return withSync(failurePayload(), domain.NotificationSync{DurationMS: 65000})
}

func TestDiscordSender_AddsDurationAndChangesToACompletedSync(t *testing.T) {
	request := sendTo(t, "discord", changedSyncPayload())

	assertJSON(t, request.body, `{
		"username": "SyncYomi",
		"allowed_mentions": {"parse": []},
		"embeds": [{
			"title": "Sync completed",
			"description": "Pixel 9 finished syncing to phone.",
			"color": 5763719,
			"fields": [
				{"name": "Device", "value": "Pixel 9", "inline": true},
				{"name": "Key", "value": "phone", "inline": true},
				{"name": "App", "value": "TachiyomiSY 1.12.0", "inline": true},
				{"name": "Duration", "value": "3.2 s", "inline": true},
				{"name": "Changes", "value": "12 chapters read · 2 manga added · 1 category renamed"}
			],
			"timestamp": "2026-12-07T10:30:00Z",
			"footer": {"text": "SyncYomi 1.8.1"}
		}]
	}`)
}

func TestDiscordSender_LeavesChangesOutWhenNothingChanged(t *testing.T) {
	request := sendTo(t, "discord", unchangedSyncPayload())

	assertJSON(t, request.body, `{
		"username": "SyncYomi",
		"allowed_mentions": {"parse": []},
		"embeds": [{
			"title": "Sync completed",
			"description": "Pixel 9 finished syncing to phone.",
			"color": 5763719,
			"fields": [
				{"name": "Device", "value": "Pixel 9", "inline": true},
				{"name": "Key", "value": "phone", "inline": true},
				{"name": "App", "value": "TachiyomiSY 1.12.0", "inline": true},
				{"name": "Duration", "value": "8 ms", "inline": true}
			],
			"timestamp": "2026-12-07T10:30:00Z",
			"footer": {"text": "SyncYomi 1.8.1"}
		}]
	}`)
}

func TestDiscordSender_AddsDurationToAFailedSync(t *testing.T) {
	request := sendTo(t, "discord", failedSyncPayload())

	assertJSON(t, request.body, `{
		"username": "SyncYomi",
		"allowed_mentions": {"parse": []},
		"embeds": [{
			"title": "Sync failed",
			"url": "https://sync.example.com/keys",
			"description": "Pixel 9 could not sync to phone.\nThe reverse proxy could not reach SyncYomi.",
			"color": 15548997,
			"fields": [
				{"name": "Device", "value": "Pixel 9", "inline": true},
				{"name": "Key", "value": "phone", "inline": true},
				{"name": "App", "value": "TachiyomiSY 1.12.0", "inline": true},
				{"name": "Duration", "value": "1 min 5 s", "inline": true},
				{"name": "Details", "value": "`+"```"+`\nFailed to sync: 502 Bad Gateway\n`+"```"+`"}
			],
			"timestamp": "2026-12-07T10:30:00Z",
			"footer": {"text": "SyncYomi 1.8.1"}
		}]
	}`)
}

func TestTelegramSender_AddsChangesAndDuration(t *testing.T) {
	tests := []struct {
		name    string
		payload domain.NotificationPayload
		want    string
	}{
		{
			name:    "completed with changes",
			payload: changedSyncPayload(),
			want:    "<b>Sync completed</b>\nPixel 9 finished syncing to phone.\nDevice: Pixel 9 · Key: phone\nChanges: 12 chapters read · 2 manga added · 1 category renamed\nTook 3.2 s",
		},
		{
			name:    "completed without changes",
			payload: unchangedSyncPayload(),
			want:    "<b>Sync completed</b>\nPixel 9 finished syncing to phone.\nDevice: Pixel 9 · Key: phone\nTook 8 ms",
		},
		{
			name:    "failed",
			payload: failedSyncPayload(),
			want:    "<b>Sync failed</b>\nPixel 9 could not sync to phone.\nThe reverse proxy could not reach SyncYomi.\nDevice: Pixel 9 · Key: phone\nTook 1 min 5 s\n<code>Failed to sync: 502 Bad Gateway</code>\n<a href=\"https://sync.example.com/keys\">Open SyncYomi</a>",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body := decodeTelegram(t, sendTo(t, "telegram", tc.payload))

			if body.Text != tc.want {
				t.Errorf("text:\n got %q\nwant %q", body.Text, tc.want)
			}
		})
	}
}

func TestNtfySender_AddsChangesAndDuration(t *testing.T) {
	tests := []struct {
		name    string
		payload domain.NotificationPayload
		want    string
	}{
		{
			name:    "completed with changes",
			payload: changedSyncPayload(),
			want:    "Pixel 9 finished syncing to phone.\n12 chapters read · 2 manga added · 1 category renamed\nTook 3.2 s",
		},
		{
			name:    "completed without changes",
			payload: unchangedSyncPayload(),
			want:    "Pixel 9 finished syncing to phone.\nTook 8 ms",
		},
		{
			name:    "failed",
			payload: failedSyncPayload(),
			want:    "Pixel 9 could not sync to phone.\nThe reverse proxy could not reach SyncYomi.\nTook 1 min 5 s\nFailed to sync: 502 Bad Gateway",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			request := sendTo(t, "ntfy", tc.payload)

			if got := string(request.body); got != tc.want {
				t.Errorf("body:\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestWebhookSender_SendsTheSyncDetail(t *testing.T) {
	const device = `{"id": "dev-1", "name": "Pixel 9", "app_name": "TachiyomiSY", "app_version": "1.12.0"}`
	tests := []struct {
		name    string
		payload domain.NotificationPayload
		want    string
	}{
		{
			name:    "completed with changes",
			payload: changedSyncPayload(),
			want: `{
				"version": 2,
				"event": "SYNC_SUCCESS",
				"subject": "Sync completed",
				"message": "Pixel 9 finished syncing to phone.\n12 chapters read · 2 manga added · 1 category renamed",
				"timestamp": "2026-12-07T10:30:00Z",
				"protocol": "v2",
				"key": {"name": "phone"},
				"device": ` + device + `,
				"sync": {"kind": "delta", "duration_ms": 3200, "uploaded_items": 15, "sent_items": 4, "changes": ` + sampleChangesJSON + `}
			}`,
		},
		{
			name:    "completed without changes",
			payload: unchangedSyncPayload(),
			want: `{
				"version": 2,
				"event": "SYNC_SUCCESS",
				"subject": "Sync completed",
				"message": "Pixel 9 finished syncing to phone.",
				"timestamp": "2026-12-07T10:30:00Z",
				"protocol": "v2",
				"key": {"name": "phone"},
				"device": ` + device + `,
				"sync": {"kind": "delta", "duration_ms": 8, "uploaded_items": 0, "sent_items": 0, "changes": ` + noChangesJSON + `}
			}`,
		},
		{
			name:    "failed before the kind was known",
			payload: failedSyncPayload(),
			want: `{
				"version": 2,
				"event": "SYNC_FAILED",
				"subject": "Sync failed",
				"message": "Pixel 9 could not sync to phone. The reverse proxy could not reach SyncYomi.",
				"timestamp": "2026-12-07T10:30:00Z",
				"protocol": "v2",
				"key": {"name": "phone"},
				"device": ` + device + `,
				"failure": {"cause": "The reverse proxy could not reach SyncYomi.", "detail": "Failed to sync: 502 Bad Gateway"},
				"sync": {"duration_ms": 65000, "uploaded_items": 0, "sent_items": 0, "changes": ` + noChangesJSON + `},
				"link": "https://sync.example.com/keys"
			}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			request := sendTo(t, "webhook", tc.payload)

			assertJSON(t, request.body, tc.want)
		})
	}
}

func TestNotifiarrSender_SendsTheSyncDetail(t *testing.T) {
	request := sendTo(t, "notifiarr", changedSyncPayload())

	assertJSON(t, request.body, `{
		"event": "SYNC_SUCCESS",
		"data": {
			"subject": "Sync completed",
			"message": "Pixel 9 finished syncing to phone.\n12 chapters read · 2 manga added · 1 category renamed",
			"event": "SYNC_SUCCESS",
			"timestamp": "2026-12-07T10:30:00Z",
			"protocol": "v2",
			"key": {"name": "phone"},
			"device": {"id": "dev-1", "name": "Pixel 9", "app_name": "TachiyomiSY", "app_version": "1.12.0"},
			"sync": {"kind": "delta", "duration_ms": 3200, "uploaded_items": 15, "sent_items": 4, "changes": `+sampleChangesJSON+`}
		}
	}`)
}
