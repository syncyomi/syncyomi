package notification

import (
	"context"
	"mime"
	"strconv"
	"strings"
	"unicode"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

const (
	ntfyBodyLimit  = 4096
	ntfyTitleLimit = 250

	ntfyPriorityQuiet   = 1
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

func (s *ntfySender) Send(ctx context.Context, payload domain.NotificationPayload) error {
	d := newDelivery(s.log, payload.Event, urlSecrets(s.Settings.Webhook)...)

	headers := map[string]string{
		"Content-Type": "text/plain; charset=utf-8",
		"X-Title":      ntfyHeader(cutRunes(payload.Title, ntfyTitleLimit)),
		"X-Priority":   strconv.Itoa(s.priority(payload.Event)),
		"X-Tags":       ntfyTag(payload.Event),
	}
	if payload.Link != "" {
		headers["X-Click"] = ntfyHeader(payload.Link)
	}

	body := cutBytes(joinLines(payload.Summary, cause(payload), changesLine(payload), tookLine(payload), detail(payload)), ntfyBodyLimit)

	return s.post(ctx, d, outgoing{url: s.Settings.Webhook, headers: headers, body: []byte(body), delivered: onlyOK})
}

// ntfyHeader keeps a value on one line and encodes it per RFC 2047, which ntfy decodes, because HTTP headers only carry ASCII reliably.
func ntfyHeader(value string) string {
	return mime.QEncoding.Encode("utf-8", strings.Map(controlToSpace, value))
}

func controlToSpace(r rune) rune {
	if unicode.IsControl(r) {
		return ' '
	}

	return r
}

// priority uses ntfy's lowest level for a quiet message, the only one ntfy delivers without sound or vibration.
func (s *ntfySender) priority(event domain.NotificationEvent) int {
	if isQuiet(s.Settings, event) {
		return ntfyPriorityQuiet
	}

	return ntfyPriority(event)
}

func ntfyPriority(event domain.NotificationEvent) int {
	switch event {
	case domain.NotificationEventSyncFailed, domain.NotificationEventSyncError, domain.NotificationEventLoginBlocked:
		return ntfyPriorityHigh
	}
	if isRoutine(event) {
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
	return subscribed(s.Settings, event) && s.Settings.Webhook != ""
}
