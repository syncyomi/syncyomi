package notification

import (
	"context"
	"encoding/json"
	"net/url"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/pkg/errors"
	"github.com/rs/zerolog"
)

const webhookSchemaVersion = 2

type webhookPayload struct {
	Version   int    `json:"version"`
	Event     string `json:"event"`
	Subject   string `json:"subject"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
	Quiet     bool   `json:"quiet,omitempty"`
	structuredParts
}

type webhookSender struct {
	poster
	log      zerolog.Logger
	Settings domain.Notification
}

func NewWebhookSender(log zerolog.Logger, settings domain.Notification) domain.NotificationSender {
	return &webhookSender{
		poster:   newPoster(),
		log:      log.With().Str("sender", "webhook").Str("name", settings.Name).Logger(),
		Settings: settings,
	}
}

func (s *webhookSender) Send(ctx context.Context, payload domain.NotificationPayload) error {
	d := newDelivery(s.log, payload.Event, append(urlSecrets(s.Settings.Webhook), s.Settings.Token)...)

	body, err := json.Marshal(webhookPayload{
		Version:         webhookSchemaVersion,
		Event:           string(payload.Event),
		Subject:         payload.Title,
		Message:         summaryWithCause(payload),
		Timestamp:       payload.Timestamp.UTC().Format(time.RFC3339),
		Quiet:           isQuiet(s.Settings, payload.Event),
		structuredParts: structured(payload),
	})
	if err != nil {
		return d.fail("could not marshal payload", err, "")
	}

	headers := map[string]string{"Content-Type": "application/json", "User-Agent": "SyncYomi"}
	if s.Settings.Token != "" {
		headers["Authorization"] = "Bearer " + s.Settings.Token
	}

	return s.post(ctx, d, outgoing{url: s.Settings.Webhook, headers: headers, body: body, delivered: anySuccess})
}

func (s *webhookSender) CanSend(event domain.NotificationEvent) bool {
	return subscribed(s.Settings, event) && s.Settings.Webhook != ""
}

func validateWebhookURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		return errors.Wrap(err, "invalid webhook url")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("webhook url must start with http:// or https://")
	}
	if parsed.Host == "" {
		return errors.New("webhook url must include a host")
	}

	return nil
}
