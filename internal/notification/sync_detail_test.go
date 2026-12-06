package notification

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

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

func completedSync(sync domain.NotificationSync) domain.NotificationPayload {
	return composed(domain.NotificationEventSyncSuccess, domain.NotificationPayload{
		Key:      &domain.NotificationKey{Name: "phone"},
		Device:   &domain.NotificationDevice{ID: "dev-1", Name: "Pixel 9", AppName: "TachiyomiSY", AppVersion: "1.12.0"},
		Protocol: "v2",
		Sync:     &sync,
	})
}

func changedSyncPayload() domain.NotificationPayload {
	return completedSync(domain.NotificationSync{
		Kind: domain.SyncLogKindDelta, DurationMS: 3200, UploadedItems: 15, SentItems: 4, Changes: sampleChanges,
	})
}

func unchangedSyncPayload() domain.NotificationPayload {
	return completedSync(domain.NotificationSync{Kind: domain.SyncLogKindDelta, DurationMS: 8})
}

func failedSyncPayload() domain.NotificationPayload {
	payload := failurePayload()
	payload.Sync = &domain.NotificationSync{DurationMS: 65000, Changes: sampleChanges}

	return payload
}

const (
	syncedDiscordFields = `
		{"name": "Device", "value": "Pixel 9", "inline": true},
		{"name": "Key", "value": "phone", "inline": true},
		{"name": "App", "value": "TachiyomiSY 1.12.0", "inline": true}`
	sampleChangesLine = "12 chapters read · 2 manga added · 1 category renamed"
)

func TestDiscordSender_PutsTheDurationInTheSentenceAndTheChangesInAField(t *testing.T) {
	tests := []struct {
		name        string
		payload     domain.NotificationPayload
		description string
		fields      string
	}{
		{
			name:        "with changes",
			payload:     changedSyncPayload(),
			description: "Pixel 9 finished syncing to phone in 3.2 s.",
			fields:      syncedDiscordFields + `, {"name": "Changes", "value": "` + sampleChangesLine + `"}`,
		},
		{
			name:        "without changes",
			payload:     unchangedSyncPayload(),
			description: "Pixel 9 finished syncing to phone in 8 ms.",
			fields:      syncedDiscordFields,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			request := sendTo(t, "discord", tc.payload)

			assertJSON(t, request.body, `{
				"username": "SyncYomi",
				"allowed_mentions": {"parse": []},
				"embeds": [{
					"title": "Sync completed",
					"description": "`+tc.description+`",
					"color": 5763719,
					"fields": [`+tc.fields+`],
					"timestamp": "2026-12-07T10:30:00Z",
					"footer": {"text": "SyncYomi 1.8.1"}
				}]
			}`)
		})
	}
}

func TestSenders_AFailedSyncLooksAsItDidBeforeItsDurationWasKnown(t *testing.T) {
	for _, name := range []string{"discord", "telegram", "ntfy"} {
		t.Run(name, func(t *testing.T) {
			want := sendTo(t, name, failurePayload())

			got := sendTo(t, name, failedSyncPayload())

			if string(got.body) != string(want.body) {
				t.Errorf("body:\n got %s\nwant %s", got.body, want.body)
			}
			if strings.Contains(string(got.body), "1 min 5 s") {
				t.Errorf("body shows the duration of a failed sync:\n%s", got.body)
			}
		})
	}
}

func TestDiscordSender_CutsALongChangesFieldAndKeepsTheEmbedWithinDiscordsLimit(t *testing.T) {
	long := strings.Repeat("é", 7000)
	payload := changedSyncPayload()
	payload.Title = long
	payload.Summary = long
	payload.Device = &domain.NotificationDevice{Name: long, AppName: long}
	payload.Key = &domain.NotificationKey{Name: long}
	wide := changeCount{count: func(domain.SyncChanges) int { return 1 }, one: long, other: long}
	listed := listedChanges
	listedChanges = []changeCount{wide}
	t.Cleanup(func() { listedChanges = listed })

	embed := decodeDiscord(t, sendTo(t, "discord", payload)).Embeds[0]

	total := utf8.RuneCountInString(embed.Title) + utf8.RuneCountInString(embed.Description) + utf8.RuneCountInString(embed.Footer.Text)
	var changes string
	for _, field := range embed.Fields {
		total += utf8.RuneCountInString(field.Name) + utf8.RuneCountInString(field.Value)
		if field.Name == "Changes" {
			changes = field.Value
		}
	}
	if got := utf8.RuneCountInString(changes); got != 1024 || !strings.HasSuffix(changes, "…") {
		t.Errorf("changes field: got %d characters, want 1024 ending in an ellipsis", got)
	}
	if total > 6000 {
		t.Errorf("embed: got %d characters in total, want at most 6000", total)
	}
}

func TestTelegramSender_AddsTheChangesLine(t *testing.T) {
	tests := []struct {
		name    string
		payload domain.NotificationPayload
		want    string
	}{
		{
			name:    "completed with changes",
			payload: changedSyncPayload(),
			want:    "<b>Sync completed</b>\nPixel 9 finished syncing to phone in 3.2 s.\nDevice: Pixel 9 · Key: phone\nChanges: " + sampleChangesLine,
		},
		{
			name:    "completed without changes",
			payload: unchangedSyncPayload(),
			want:    "<b>Sync completed</b>\nPixel 9 finished syncing to phone in 8 ms.\nDevice: Pixel 9 · Key: phone",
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

func TestTelegramSender_EscapesTheChangesLine(t *testing.T) {
	listed := listedChanges
	listedChanges = []changeCount{{count: func(domain.SyncChanges) int { return 2 }, one: "<b>&", other: "<i>s & more"}}
	t.Cleanup(func() { listedChanges = listed })

	text := decodeTelegram(t, sendTo(t, "telegram", changedSyncPayload())).Text

	if want := "\nChanges: 2 &lt;i&gt;s &amp; more"; !strings.HasSuffix(text, want) {
		t.Errorf("text: got %q, want it to end with %q", text, want)
	}
}

func TestNtfySender_AddsTheChangesLine(t *testing.T) {
	tests := []struct {
		name    string
		payload domain.NotificationPayload
		want    string
	}{
		{name: "completed with changes", payload: changedSyncPayload(), want: "Pixel 9 finished syncing to phone in 3.2 s.\n" + sampleChangesLine},
		{name: "completed without changes", payload: unchangedSyncPayload(), want: "Pixel 9 finished syncing to phone in 8 ms."},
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
				"message": "Pixel 9 finished syncing to phone in 3.2 s.",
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
				"message": "Pixel 9 finished syncing to phone in 8 ms.",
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
				"sync": {"duration_ms": 65000, "uploaded_items": 0, "sent_items": 0, "changes": ` + sampleChangesJSON + `},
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
			"message": "Pixel 9 finished syncing to phone in 3.2 s.",
			"event": "SYNC_SUCCESS",
			"timestamp": "2026-12-07T10:30:00Z",
			"protocol": "v2",
			"key": {"name": "phone"},
			"device": {"id": "dev-1", "name": "Pixel 9", "app_name": "TachiyomiSY", "app_version": "1.12.0"},
			"sync": {"kind": "delta", "duration_ms": 3200, "uploaded_items": 15, "sent_items": 4, "changes": `+sampleChangesJSON+`}
		}
	}`)
}
