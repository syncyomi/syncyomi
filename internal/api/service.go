package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"maps"
	"sort"
	"sync"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/logger"
	"github.com/rs/zerolog"
)

type Service interface {
	Get(ctx context.Context, key string) (*domain.APIKey, error)
	List(ctx context.Context) ([]domain.APIKey, error)
	Store(ctx context.Context, key *domain.APIKey) error
	Update(ctx context.Context, key *domain.APIKey) error
	Delete(ctx context.Context, key string) error
	ValidateAPIKey(ctx context.Context, token string) bool
	PurgeDeletedKeys()
	Close()
}

type service struct {
	log  zerolog.Logger
	repo domain.APIRepo

	// Per-process cache, loaded lazily, maintained by Store/Delete, which replace the map so readers never see it change.
	mu   sync.RWMutex
	keys map[string]domain.APIKey

	purgeRequested chan struct{}
	stopPurging    context.CancelFunc
	purgingDone    chan struct{}
}

func NewService(log logger.Logger, repo domain.APIRepo) Service {
	ctx, cancel := context.WithCancel(context.Background())
	s := &service{
		log:            log.With().Str("module", "api").Logger(),
		repo:           repo,
		purgeRequested: make(chan struct{}, 1),
		stopPurging:    cancel,
		purgingDone:    make(chan struct{}),
	}
	go s.runPurges(ctx)
	return s
}

func (s *service) Get(ctx context.Context, key string) (*domain.APIKey, error) {
	return s.repo.Get(ctx, key)
}

func (s *service) List(ctx context.Context) ([]domain.APIKey, error) {
	keys, err := s.loadKeys(ctx)
	if err != nil {
		return nil, err
	}

	list := make([]domain.APIKey, 0, len(keys))
	for _, k := range keys {
		list = append(list, k)
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].CreatedAt == nil || list[j].CreatedAt == nil {
			return list[i].Key < list[j].Key
		}
		if list[i].CreatedAt.Equal(*list[j].CreatedAt) {
			return list[i].Key < list[j].Key
		}
		return list[i].CreatedAt.Before(*list[j].CreatedAt)
	})

	return list, nil
}

func (s *service) Store(ctx context.Context, key *domain.APIKey) error {
	key.Key = GenerateSecureToken(16)

	if err := s.repo.Store(ctx, key); err != nil {
		return err
	}

	s.mu.Lock()
	if s.keys != nil {
		keys := maps.Clone(s.keys)
		keys[key.Key] = *key
		s.keys = keys
	}
	s.mu.Unlock()

	return nil
}

func (s *service) Update(ctx context.Context, key *domain.APIKey) error {
	return nil
}

func (s *service) Delete(ctx context.Context, key string) error {
	if err := s.repo.Delete(context.WithoutCancel(ctx), key); err != nil {
		return err
	}

	s.mu.Lock()
	if s.keys != nil {
		keys := maps.Clone(s.keys)
		delete(keys, key)
		s.keys = keys
	}
	s.mu.Unlock()

	s.PurgeDeletedKeys()

	return nil
}

func (s *service) ValidateAPIKey(ctx context.Context, key string) bool {
	if key == "" {
		return false
	}

	keys, err := s.loadKeys(ctx)
	if err != nil {
		s.log.Error().Err(err).Msg("failed to load api keys")
		return false
	}

	k, ok := keys[key]
	if !ok {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(k.Key), []byte(key)) == 1
}

func (s *service) loadKeys(ctx context.Context) (map[string]domain.APIKey, error) {
	s.mu.RLock()
	keys := s.keys
	s.mu.RUnlock()
	if keys != nil {
		return keys, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.keys != nil {
		return s.keys, nil
	}

	list, err := s.repo.GetKeys(ctx)
	if err != nil {
		return nil, err
	}

	keys = make(map[string]domain.APIKey, len(list))
	for _, k := range list {
		keys[k.Key] = k
	}
	s.keys = keys

	return keys, nil
}

func GenerateSecureToken(length int) string {
	b := make([]byte, length)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *service) PurgeDeletedKeys() {
	select {
	case s.purgeRequested <- struct{}{}:
	default:
	}
}

func (s *service) runPurges(ctx context.Context) {
	defer close(s.purgingDone)
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.purgeRequested:
			if err := s.repo.PurgeDeletedKeys(ctx); err != nil && ctx.Err() == nil {
				s.log.Error().Err(err).Msg("failed to purge the data of deleted api keys")
			}
		}
	}
}

func (s *service) Close() {
	s.stopPurging()
	<-s.purgingDone
}
