package notification

import (
	"encoding/json"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

func sendQuietly(t *testing.T, name string, quiet bool, payload domain.NotificationPayload) sentRequest {
	t.Helper()

	srv, log := acceptingServer(t)
	sender := fixtureNamed(t, name).build(zerolog.Nop(), srv.URL)
	switch s := sender.(type) {
	case *discordSender:
		s.Settings.QuietRoutine = quiet
	case *telegramSender:
		s.Settings.QuietRoutine = quiet
	case *ntfySender:
		s.Settings.QuietRoutine = quiet
	case *webhookSender:
		s.Settings.QuietRoutine = quiet
	case *notifiarrSender:
		s.Settings.QuietRoutine = quiet
	default:
		t.Fatalf("no quiet setting for sender %T", sender)
	}

	if err := sender.Send(t.Context(), payload); err != nil {
		t.Fatalf("Send: unexpected error %v", err)
	}

	return log.only(t)
}

func quietMarker(t *testing.T, name string, request sentRequest) string {
	t.Helper()

	if name == "ntfy" {
		return "X-Priority: " + request.header.Get("X-Priority")
	}

	var body map[string]json.RawMessage
	if err := json.Unmarshal(request.body, &body); err != nil {
		t.Fatalf("decode %q: %v", request.body, err)
	}
	field := map[string]string{"discord": "flags", "telegram": "disable_notification", "webhook": "quiet", "notifiarr": "quiet"}[name]
	if name == "notifiarr" {
		if err := json.Unmarshal(body["data"], &body); err != nil {
			t.Fatalf("decode data of %q: %v", request.body, err)
		}
	}
	raw, present := body[field]
	if !present {
		return ""
	}

	return field + ": " + string(raw)
}

func eventPayload(event domain.NotificationEvent) domain.NotificationPayload {
	return domain.NotificationPayload{Event: event, Timestamp: sampleTime(), Title: "Title", Summary: "Summary."}
}

func TestSenders_DeliverRoutineSyncsQuietlyWhenAsked(t *testing.T) {
	routine := []domain.NotificationEvent{
		domain.NotificationEventSyncStarted,
		domain.NotificationEventSyncSuccess,
		domain.NotificationEventSyncCancelled,
	}
	quiet := map[string]string{
		"discord":   "flags: 4096",
		"telegram":  "disable_notification: true",
		"ntfy":      "X-Priority: 1",
		"webhook":   "quiet: true",
		"notifiarr": "quiet: true",
	}
	loud := map[string]string{"ntfy": "X-Priority: 2"}

	for _, fx := range senderFixtures() {
		for _, event := range routine {
			t.Run(fx.name+" "+string(event), func(t *testing.T) {
				on := quietMarker(t, fx.name, sendQuietly(t, fx.name, true, eventPayload(event)))
				off := quietMarker(t, fx.name, sendQuietly(t, fx.name, false, eventPayload(event)))

				if on != quiet[fx.name] {
					t.Errorf("quiet on: got %q, want %q", on, quiet[fx.name])
				}
				if off != loud[fx.name] {
					t.Errorf("quiet off: got %q, want %q", off, loud[fx.name])
				}
			})
		}
	}
}

func TestSenders_NeverDeliverOtherEventsQuietly(t *testing.T) {
	events := map[domain.NotificationEvent]string{
		domain.NotificationEventSyncFailed:         "X-Priority: 4",
		domain.NotificationEventSyncError:          "X-Priority: 4",
		domain.NotificationEventLoginBlocked:       "X-Priority: 4",
		domain.NotificationEventAppUpdateAvailable: "X-Priority: 3",
		domain.NotificationEventPasswordChanged:    "X-Priority: 3",
		domain.NotificationEventPasskeyAdded:       "X-Priority: 3",
	}

	for _, fx := range senderFixtures() {
		for event, ntfyPriority := range events {
			t.Run(fx.name+" "+string(event), func(t *testing.T) {
				got := quietMarker(t, fx.name, sendQuietly(t, fx.name, true, eventPayload(event)))

				want := ""
				if fx.name == "ntfy" {
					want = ntfyPriority
				}
				if got != want {
					t.Errorf("quiet marker: got %q, want %q", got, want)
				}
			})
		}
	}
}
