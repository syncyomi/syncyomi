package notification

import (
	"bytes"
	"crypto/tls"
	"net/http"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

type ntfySender struct {
	log      zerolog.Logger
	Settings domain.Notification
}

func NewNtfySender(log zerolog.Logger, settings domain.Notification) domain.NotificationSender {
	return &ntfySender{
		log:      log.With().Str("sender", "ntfy").Str("name", settings.Name).Logger(),
		Settings: settings,
	}
}

func (s *ntfySender) Send(event domain.NotificationEvent, payload domain.NotificationPayload) error {
	d := newDelivery(s.log, event, urlSecrets(s.Settings.Webhook)...)

	req, err := http.NewRequest(http.MethodPost, s.Settings.Webhook, bytes.NewBufferString(payload.Message))
	if err != nil {
		return d.fail("could not create request", err, "")
	}

	req.Header.Set("X-Title", payload.Subject)

	t := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
		},
	}

	client := http.Client{Transport: t, Timeout: 30 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return d.fail("could not make request", err, req.URL.Host)
	}
	defer res.Body.Close()

	summary := d.response(res)

	if res.StatusCode != http.StatusOK {
		return d.badStatus(res, summary)
	}

	s.log.Debug().Msg("notification successfully sent to ntfy")
	return nil
}

func (s *ntfySender) CanSend(event domain.NotificationEvent) bool {
	if s.isEnabled() && s.isEnabledEvent(event) {
		return true
	}
	return false
}

func (s *ntfySender) isEnabled() bool {
	if s.Settings.Enabled && s.Settings.Webhook != "" {
		return true
	}
	return false
}

func (s *ntfySender) isEnabledEvent(event domain.NotificationEvent) bool {
	for _, e := range s.Settings.Events {
		if e == string(event) {
			return true
		}
	}

	return false
}
