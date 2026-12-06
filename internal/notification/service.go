package notification

import (
	"context"
	"sync"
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
	Close()
}

const testSamplePause = time.Second

type service struct {
	log   zerolog.Logger
	repo  domain.NotificationRepo
	pause func(ctx context.Context, wait time.Duration) error
	opts  Options

	lifetime context.Context
	stop     context.CancelFunc
	sends    sync.WaitGroup
	mu       sync.RWMutex
	senders  []domain.NotificationSender
	closed   bool
}

func NewService(log logger.Logger, repo domain.NotificationRepo, opts Options) Service {
	s := newService(log.With().Str("module", "notification").Logger(), repo, opts)
	s.registerSenders()

	return s
}

func newService(log zerolog.Logger, repo domain.NotificationRepo, opts Options) *service {
	lifetime, stop := context.WithCancel(context.Background())

	return &service{
		log:      log,
		repo:     repo,
		pause:    sleepFor,
		opts:     opts,
		lifetime: lifetime,
		stop:     stop,
	}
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

	s.registerSenders()

	return nil, nil
}

func (s *service) Delete(ctx context.Context, id int) error {
	err := s.repo.Delete(ctx, id)
	if err != nil {
		s.log.Error().Err(err).Msgf("could not delete notification: %v", id)
		return err
	}

	s.registerSenders()

	return nil
}

func (s *service) registerSenders() {
	stored, err := s.repo.List(context.Background())
	if err != nil {
		s.log.Error().Err(err).Msg("could not find notifications")
	}

	var senders []domain.NotificationSender
	for _, n := range stored {
		if !n.Enabled {
			continue
		}
		if sender := s.newSender(n); sender != nil {
			senders = append(senders, sender)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.senders = senders
}

func (s *service) newSender(n domain.Notification) domain.NotificationSender {
	switch n.Type {
	case domain.NotificationTypeDiscord:
		return NewDiscordSender(s.log, n, s.opts.Version)
	case domain.NotificationTypeNotifiarr:
		return NewNotifiarrSender(s.log, n)
	case domain.NotificationTypeTelegram:
		return NewTelegramSender(s.log, n)
	case domain.NotificationTypeNtfy:
		return NewNtfySender(s.log, n)
	case domain.NotificationTypeWebhook:
		return NewWebhookSender(s.log, n)
	}

	return nil
}

func validate(n domain.Notification) error {
	if n.Type == domain.NotificationTypeWebhook {
		return validateWebhookURL(n.Webhook)
	}

	return nil
}

func (s *service) Send(event domain.NotificationEvent, payload domain.NotificationPayload) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.closed || len(s.senders) == 0 {
		return
	}

	s.log.Debug().Msgf("sending notification for %v", string(event))
	prepared := s.opts.prepare(event, payload)

	for _, sender := range s.senders {
		if sender.CanSend(event) {
			s.sends.Go(func() { _ = sender.Send(s.lifetime, prepared) })
		}
	}
}

func (s *service) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()

	s.stop()
	s.sends.Wait()
}

func (s *service) Test(ctx context.Context, notification domain.Notification) error {
	if err := validate(notification); err != nil {
		return err
	}

	agent := s.newSender(notification)
	if agent == nil {
		s.log.Error().Msgf("unsupported notification type: %v", notification.Type)
		return errors.New("unsupported notification type")
	}

	g, ctx := errgroup.WithContext(ctx)

	for i, sample := range s.opts.samples(time.Now()) {
		if i > 0 {
			if err := s.pause(ctx, testSamplePause); err != nil {
				g.Go(func() error { return err })
				break
			}
		}

		g.Go(func() error {
			return agent.Send(ctx, sample)
		})
	}

	if err := g.Wait(); err != nil {
		s.log.Error().Err(err).Msgf("Something went wrong sending test notifications to %v", notification.Type)
		return err
	}

	return nil
}
