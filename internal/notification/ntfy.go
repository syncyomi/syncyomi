package notification

import (
	"mime"
	"slices"
	"strconv"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

const (
	ntfyBodyLimit  = 4096
	ntfyTitleLimit = 250

	ntfyPriorityLow     = 2
	ntfyPriorityDefault = 3
	ntfyPriorityHigh    = 4
)

type ntfySender struct {
	poster
	log      zerolog.Logger
	Settings domain.Notification
}

func NewNtfySender(log zerolog.Logger, settings domain.Notification) domain.NotificationSender {
	return &ntfySender{
		poster:   newPoster(),
		log:      log.With().Str("sender", "ntfy").Str("name", settings.Name).Logger(),
		Settings: settings,
	}
}

func (s *ntfySender) Send(event domain.NotificationEvent, payload domain.NotificationPayload) error {
	d := newDelivery(s.log, event, urlSecrets(s.Settings.Webhook)...)

	headers := map[string]string{
		"Content-Type": "text/plain; charset=utf-8",
		"X-Title":      ntfyHeader(cutRunes(payload.Title, ntfyTitleLimit)),
		"X-Priority":   strconv.Itoa(ntfyPriority(event)),
		"X-Tags":       ntfyTag(event),
	}
	if payload.Link != "" {
		headers["X-Click"] = ntfyHeader(payload.Link)
	}

	body := cutBytes(joinLines(payload.Summary, cause(payload), detail(payload)), ntfyBodyLimit)

	return s.post(d, outgoing{url: s.Settings.Webhook, headers: headers, body: []byte(body), delivered: onlyOK})
}

// ntfyHeader encodes a value per RFC 2047, which ntfy decodes, because HTTP headers only carry ASCII reliably.
func ntfyHeader(value string) string {
	return mime.QEncoding.Encode("utf-8", value)
}

func ntfyPriority(event domain.NotificationEvent) int {
	switch event {
	case domain.NotificationEventSyncFailed, domain.NotificationEventSyncError, domain.NotificationEventLoginBlocked:
		return ntfyPriorityHigh
	case domain.NotificationEventSyncStarted, domain.NotificationEventSyncSuccess, domain.NotificationEventSyncCancelled:
		return ntfyPriorityLow
	}

	return ntfyPriorityDefault
}

func ntfyTag(event domain.NotificationEvent) string {
	switch event {
	case domain.NotificationEventSyncStarted:
		return "arrows_counterclockwise"
	case domain.NotificationEventSyncSuccess:
		return "white_check_mark"
	case domain.NotificationEventSyncFailed, domain.NotificationEventSyncError:
		return "x"
	case domain.NotificationEventSyncCancelled:
		return "warning"
	case domain.NotificationEventAppUpdateAvailable:
		return "arrow_up"
	case domain.NotificationEventPasswordChanged, domain.NotificationEventPasskeyAdded, domain.NotificationEventLoginBlocked:
		return "lock"
	}

	return "bell"
}

func (s *ntfySender) CanSend(event domain.NotificationEvent) bool {
	return s.Settings.Enabled && s.Settings.Webhook != "" && slices.Contains(s.Settings.Events, string(event))
}
