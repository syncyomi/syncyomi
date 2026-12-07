package user

import (
	"context"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

type AppearanceService interface {
	Appearance(ctx context.Context) (domain.Appearance, error)
	UpdateAppearance(ctx context.Context, update domain.AppearanceUpdate) (domain.Appearance, error)
}

type appearanceService struct {
	repo domain.UserRepo
}

func NewAppearanceService(repo domain.UserRepo) AppearanceService {
	return &appearanceService{repo: repo}
}

func (s *appearanceService) Appearance(ctx context.Context) (domain.Appearance, error) {
	id, err := s.onlyUserID(ctx)
	if err != nil {
		return domain.Appearance{}, err
	}

	return s.repo.FindAppearance(ctx, id)
}

func (s *appearanceService) UpdateAppearance(ctx context.Context, update domain.AppearanceUpdate) (domain.Appearance, error) {
	id, err := s.onlyUserID(ctx)
	if err != nil {
		return domain.Appearance{}, err
	}

	return s.repo.UpdateAppearance(ctx, id, update)
}

func (s *appearanceService) onlyUserID(ctx context.Context) (int, error) {
	u, err := s.repo.FindFirst(ctx)
	if err != nil {
		return 0, err
	}
	if u == nil {
		return 0, domain.ErrUserNotFound
	}

	return u.ID, nil
}
