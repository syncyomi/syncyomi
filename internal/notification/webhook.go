package notification

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/pkg/errors"
	"github.com/rs/zerolog"
)

type webhookPayload struct {
	Event     string `json:"event"`
	Subject   string `json:"subject"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
}

type webhookSender struct {
	log      zerolog.Logger
	client   *http.Client
	Settings domain.Notification
}

func NewWebhookSender(log zerolog.Logger, settings domain.Notification) domain.NotificationSender {
	return &webhookSender{
		log:      log.With().Str("sender", "webhook").Str("name", settings.Name).Logger(),
		client:   &http.Client{Timeout: 30 * time.Second},
		Settings: settings,
	}
}

func (s *webhookSender) Send(event domain.NotificationEvent, payload domain.NotificationPayload) error {
	d := newDelivery(s.log, event, append(urlSecrets(s.Settings.Webhook), s.Settings.Token)...)

	body, err := json.Marshal(webhookPayload{
		Event:     string(event),
		Subject:   payload.Subject,
		Message:   payload.Message,
		Timestamp: payload.Timestamp.UTC().Format(time.RFC3339),
	})
	if err != nil {
		return d.fail("could not marshal payload", err, "")
	}

	req, err := http.NewRequest(http.MethodPost, s.Settings.Webhook, bytes.NewReader(body))
	if err != nil {
		return d.fail("could not create request", err, "")
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "SyncYomi")
	if s.Settings.Token != "" {
		req.Header.Set("Authorization", "Bearer "+s.Settings.Token)
	}

	res, err := s.client.Do(req)
	if err != nil {
		return d.fail("could not make request", err, req.URL.Host)
	}
	defer res.Body.Close()

	summary := d.response(res)

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return d.badStatus(res, summary)
	}

	s.log.Debug().Msg("notification successfully sent to webhook")

	return nil
}

func (s *webhookSender) CanSend(event domain.NotificationEvent) bool {
	return s.Settings.Enabled && s.Settings.Webhook != "" && slices.Contains(s.Settings.Events, string(event))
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
