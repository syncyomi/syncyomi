package notification

import (
	"context"
	"encoding/json"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

type notifiarrMessage struct {
	Event string               `json:"event"`
	Data  notifiarrMessageData `json:"data"`
}

type notifiarrMessageData struct {
	Subject   string                   `json:"subject"`
	Message   string                   `json:"message"`
	Event     domain.NotificationEvent `json:"event"`
	Timestamp time.Time                `json:"timestamp"`
	Quiet     bool                     `json:"quiet,omitempty"`
	structuredParts
}

type notifiarrSender struct {
	poster
	log      zerolog.Logger
	Settings domain.Notification
	baseURL  string
}

func NewNotifiarrSender(log zerolog.Logger, settings domain.Notification) domain.NotificationSender {
	return &notifiarrSender{
		poster:   newPoster(),
		log:      log.With().Str("sender", "notifiarr").Str("name", settings.Name).Logger(),
		Settings: settings,
		baseURL:  "https://notifiarr.com/api/v1/notification/syncyomi",
	}
}

func (s *notifiarrSender) Send(ctx context.Context, payload domain.NotificationPayload) error {
	d := newDelivery(s.log, payload.Event, s.Settings.APIKey)

	body, err := json.Marshal(notifiarrMessage{
		Event: string(payload.Event),
		Data: notifiarrMessageData{
			Subject:         payload.Title,
			Message:         summaryWithCause(payload),
			Event:           payload.Event,
			Timestamp:       payload.Timestamp.UTC(),
			Quiet:           isQuiet(s.Settings, payload.Event),
			structuredParts: structured(payload),
		},
	})
	if err != nil {
		return d.fail("could not marshal data", err, "")
	}

	headers := map[string]string{
		"Content-Type": "application/json",
		"User-Agent":   "SyncYomi",
		"X-API-Key":    s.Settings.APIKey,
	}

	return s.post(ctx, d, outgoing{url: s.baseURL, headers: headers, body: body, delivered: onlyOK})
}

func (s *notifiarrSender) CanSend(event domain.NotificationEvent) bool {
	if !subscribed(s.Settings, event) {
		return false
	}
	if s.Settings.APIKey == "" {
		s.log.Warn().Msg("notifiarr missing api key")
		return false
	}

	return true
}
