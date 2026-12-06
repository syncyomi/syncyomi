package notification

import (
	"context"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/logger"
	"github.com/pkg/errors"
	"github.com/rs/zerolog"
	"golang.org/x/sync/errgroup"
)

type Service interface {
	Find(ctx context.Context, params domain.NotificationQueryParams) ([]domain.Notification, int, error)
	FindByID(ctx context.Context, id int) (*domain.Notification, error)
	Store(ctx context.Context, n domain.Notification) (*domain.Notification, error)
	Update(ctx context.Context, n domain.Notification) (*domain.Notification, error)
	Delete(ctx context.Context, id int) error
	Send(event domain.NotificationEvent, payload domain.NotificationPayload)
	Test(ctx context.Context, notification domain.Notification) error
}

type service struct {
	log       zerolog.Logger
	repo      domain.NotificationRepo
	senders   []domain.NotificationSender
	testPause time.Duration
}

func NewService(log logger.Logger, repo domain.NotificationRepo) Service {
	s := &service{
		log:       log.With().Str("module", "notification").Logger(),
		repo:      repo,
		senders:   []domain.NotificationSender{},
		testPause: time.Second,
	}

	s.registerSenders()

	return s
}

func (s *service) Find(ctx context.Context, params domain.NotificationQueryParams) ([]domain.Notification, int, error) {
	n, count, err := s.repo.Find(ctx, params)
	if err != nil {
		s.log.Error().Err(err).Msgf("could not find notification with params: %+v", params)
		return nil, 0, err
	}

	return n, count, err
}

func (s *service) FindByID(ctx context.Context, id int) (*domain.Notification, error) {
	n, err := s.repo.FindByID(ctx, id)
	if err != nil {
		s.log.Error().Err(err).Msgf("could not find notification by id: %v", id)
		return nil, err
	}

	return n, err
}

func (s *service) Store(ctx context.Context, n domain.Notification) (*domain.Notification, error) {
	if err := validate(n); err != nil {
		return nil, err
	}

	_, err := s.repo.Store(ctx, n)
	if err != nil {
		s.log.Error().Err(err).Str("name", n.Name).Str("type", string(n.Type)).Msg("could not store notification")
		return nil, err
	}

	// reset senders
	s.senders = []domain.NotificationSender{}

	// re register senders
	s.registerSenders()

	return nil, nil
}

func (s *service) Update(ctx context.Context, n domain.Notification) (*domain.Notification, error) {
	if err := validate(n); err != nil {
		return nil, err
	}

	_, err := s.repo.Update(ctx, n)
	if err != nil {
		s.log.Error().Err(err).Str("name", n.Name).Str("type", string(n.Type)).Msg("could not update notification")
		return nil, err
	}

	// reset senders
	s.senders = []domain.NotificationSender{}

	// re register senders
	s.registerSenders()

	return nil, nil
}

func (s *service) Delete(ctx context.Context, id int) error {
	err := s.repo.Delete(ctx, id)
	if err != nil {
		s.log.Error().Err(err).Msgf("could not delete notification: %v", id)
		return err
	}

	// reset senders
	s.senders = []domain.NotificationSender{}

	// re register senders
	s.registerSenders()

	return nil
}

func (s *service) registerSenders() {
	senders, err := s.repo.List(context.Background())
	if err != nil {
		s.log.Error().Err(err).Msg("could not find notifications")
		return
	}

	for _, n := range senders {
		if n.Enabled {
			switch n.Type {
			case domain.NotificationTypeDiscord:
				s.senders = append(s.senders, NewDiscordSender(s.log, n))
			case domain.NotificationTypeNotifiarr:
				s.senders = append(s.senders, NewNotifiarrSender(s.log, n))
			case domain.NotificationTypeTelegram:
				s.senders = append(s.senders, NewTelegramSender(s.log, n))
			case domain.NotificationTypeNtfy:
				s.senders = append(s.senders, NewNtfySender(s.log, n))
			case domain.NotificationTypeWebhook:
				s.senders = append(s.senders, NewWebhookSender(s.log, n))
			}
		}
	}
}

func validate(n domain.Notification) error {
	if n.Type == domain.NotificationTypeWebhook {
		return validateWebhookURL(n.Webhook)
	}

	return nil
}

// Send notifications
func (s *service) Send(event domain.NotificationEvent, payload domain.NotificationPayload) {
	if len(s.senders) > 0 {
		s.log.Debug().Msgf("sending notification for %v", string(event))
	}

	go func() {
		for _, sender := range s.senders {
			// check if sender is active and have notification types
			if sender.CanSend(event) {
				sender.Send(event, payload)
			}
		}
	}()
}

func (s *service) Test(ctx context.Context, notification domain.Notification) error {
	if err := validate(notification); err != nil {
		return err
	}

	var agent domain.NotificationSender

	// send test events
	events := []domain.NotificationPayload{
		{
			Subject:   "Test Notification",
			Message:   "syncyomi goes brr!!",
			Event:     domain.NotificationEventTest,
			Timestamp: time.Now(),
		},
		{
			Subject:   "New Sync Initiated!",
			Message:   "Sync Started BETWEEN DEVICE {Device Name? (Device ID)} AND SERVER {Server Name? (Server ID)}",
			Event:     domain.NotificationEventSyncStarted,
			Timestamp: time.Now(),
		},
		{
			Subject:   "Sync Completed Successfully!",
			Message:   "Sync Completed BETWEEN DEVICE {Device Name? (Device ID)} AND SERVER {Server Name? (Server ID)}",
			Event:     domain.NotificationEventSyncSuccess,
			Timestamp: time.Now(),
		},
		{
			Subject:   "Sync Failed!",
			Message:   "Syncing FAILED BETWEEN DEVICE {Device Name? (Device ID)} AND SERVER {Server Name? (Server ID)}",
			Event:     domain.NotificationEventSyncFailed,
			Timestamp: time.Now(),
		},
		{
			Subject:   "Sync Error!",
			Message:   "An error occurred during sync BETWEEN DEVICE {Device Name? (Device ID)} AND SERVER {Server Name? (Server ID)}",
			Event:     domain.NotificationEventSyncError,
			Timestamp: time.Now(),
		},
		{
			Subject:   "Sync Cancelled",
			Message:   "Synchronization was cancelled for device {Device Name? (Device ID)} (user {Server Name? (Server ID)})",
			Event:     domain.NotificationEventSyncCancelled,
			Timestamp: time.Now(),
		},
		{
			Subject:   "New update available!",
			Message:   "v1.6.0",
			Event:     domain.NotificationEventAppUpdateAvailable,
			Timestamp: time.Now(),
		},
		{
			Subject:   "Password changed",
			Message:   "The web UI password was changed and all other sessions were signed out",
			Event:     domain.NotificationEventPasswordChanged,
			Timestamp: time.Now(),
		},
		{
			Subject:   "Passkey added",
			Message:   "A passkey named Laptop was added for the web UI",
			Event:     domain.NotificationEventPasskeyAdded,
			Timestamp: time.Now(),
		},
		{
			Subject:   "Login blocked",
			Message:   "Too many failed logins from 203.0.113.7; it is blocked for 15 minutes",
			Event:     domain.NotificationEventLoginBlocked,
			Timestamp: time.Now(),
		},
	}

	switch notification.Type {
	case domain.NotificationTypeDiscord:
		agent = NewDiscordSender(s.log, notification)
	case domain.NotificationTypeNotifiarr:
		agent = NewNotifiarrSender(s.log, notification)
	case domain.NotificationTypeTelegram:
		agent = NewTelegramSender(s.log, notification)
	case domain.NotificationTypeNtfy:
		agent = NewNtfySender(s.log, notification)
	case domain.NotificationTypeWebhook:
		agent = NewWebhookSender(s.log, notification)
	default:
		s.log.Error().Msgf("unsupported notification type: %v", notification.Type)
		return errors.New("unsupported notification type")
	}

	g, ctx := errgroup.WithContext(ctx)

	for _, event := range events {
		e := event
		g.Go(func() error {
			return agent.Send(e.Event, e)
		})

		time.Sleep(s.testPause)
	}

	if err := g.Wait(); err != nil {
		s.log.Error().Err(err).Msgf("Something went wrong sending test notifications to %v", notification.Type)
		return err
	}

	return nil
}
