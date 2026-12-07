package user

import (
	"context"
	"errors"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

type fakeUserRepo struct {
	domain.UserRepo
	first      *domain.User
	stored     domain.Appearance
	storedFor  int
	updateSeen domain.AppearanceUpdate
}

func (f *fakeUserRepo) FindFirst(context.Context) (*domain.User, error) { return f.first, nil }

func (f *fakeUserRepo) FindAppearance(_ context.Context, id int) (domain.Appearance, error) {
	f.storedFor = id
	return f.stored, nil
}

func (f *fakeUserRepo) UpdateAppearance(_ context.Context, id int, update domain.AppearanceUpdate) (domain.Appearance, error) {
	f.storedFor = id
	f.updateSeen = update
	return f.stored, nil
}

func TestAppearanceService_ActsOnTheOnlyUser(t *testing.T) {
	theme := "sakura"
	repo := &fakeUserRepo{first: &domain.User{ID: 7}, stored: domain.Appearance{ColorTheme: "sakura", Mode: "dark"}}
	svc := NewAppearanceService(repo)

	got, err := svc.Appearance(context.Background())
	if err != nil || got != repo.stored || repo.storedFor != 7 {
		t.Errorf("Appearance() = %+v, %v for user %d, want %+v for user 7", got, err, repo.storedFor, repo.stored)
	}

	repo.storedFor = 0
	got, err = svc.UpdateAppearance(context.Background(), domain.AppearanceUpdate{ColorTheme: &theme})
	if err != nil || got != repo.stored || repo.storedFor != 7 || repo.updateSeen.ColorTheme != &theme {
		t.Errorf("UpdateAppearance() = %+v, %v for user %d, want %+v for user 7", got, err, repo.storedFor, repo.stored)
	}
}

func TestAppearanceService_ReportsMissingUser(t *testing.T) {
	svc := NewAppearanceService(&fakeUserRepo{})

	if _, err := svc.Appearance(context.Background()); !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("Appearance() error = %v, want ErrUserNotFound", err)
	}
	if _, err := svc.UpdateAppearance(context.Background(), domain.AppearanceUpdate{}); !errors.Is(err, domain.ErrUserNotFound) {
		t.Errorf("UpdateAppearance() error = %v, want ErrUserNotFound", err)
	}
}
