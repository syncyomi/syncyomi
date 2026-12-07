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
		return ""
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
		"webhook":   "quiet: true",
		"notifiarr": "quiet: true",
	}
	for _, fx := range senderFixtures() {
		for _, event := range routine {
			t.Run(fx.name+" "+string(event), func(t *testing.T) {
				on := quietMarker(t, fx.name, sendQuietly(t, fx.name, true, eventPayload(event)))
				off := quietMarker(t, fx.name, sendQuietly(t, fx.name, false, eventPayload(event)))

				if on != quiet[fx.name] {
					t.Errorf("quiet on: got %q, want %q", on, quiet[fx.name])
				}
				if off != "" {
					t.Errorf("quiet off: got %q, want no marker", off)
				}
			})
		}
	}
}

func TestSenders_NeverDeliverOtherEventsQuietly(t *testing.T) {
	events := []domain.NotificationEvent{
		domain.NotificationEventSyncFailed,
		domain.NotificationEventSyncError,
		domain.NotificationEventLoginBlocked,
		domain.NotificationEventAppUpdateAvailable,
		domain.NotificationEventPasswordChanged,
		domain.NotificationEventPasskeyAdded,
	}

	for _, fx := range senderFixtures() {
		for _, event := range events {
			t.Run(fx.name+" "+string(event), func(t *testing.T) {
				got := quietMarker(t, fx.name, sendQuietly(t, fx.name, true, eventPayload(event)))

				if got != "" {
					t.Errorf("quiet marker: got %q, want none", got)
				}
			})
		}
	}
}

func TestNtfySender_QuietDeliveryLeavesThePriorityAlone(t *testing.T) {
	tests := map[domain.NotificationEvent]string{
		domain.NotificationEventSyncStarted:   "2",
		domain.NotificationEventSyncSuccess:   "2",
		domain.NotificationEventSyncCancelled: "2",
		domain.NotificationEventSyncFailed:    "4",
	}

	for event, want := range tests {
		t.Run(string(event), func(t *testing.T) {
			for _, quiet := range []bool{true, false} {
				request := sendQuietly(t, "ntfy", quiet, eventPayload(event))

				if got := request.header.Get("X-Priority"); got != want {
					t.Errorf("X-Priority with quiet %v: got %q, want %q", quiet, got, want)
				}
			}
		})
	}
}
