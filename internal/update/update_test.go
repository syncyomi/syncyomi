package update

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/logger"
	"github.com/SyncYomi/SyncYomi/pkg/version"
)

type stubChecker struct {
	release *version.Release
	err     error
}

func (c stubChecker) CheckNewVersion(context.Context, string) (bool, *version.Release, error) {
	return c.release != nil, c.release, c.err
}

func newTestService(checker releaseChecker) *Service {
	config := &domain.Config{Version: "1.8.1"}
	s := NewUpdate(logger.New(config), config)
	s.releaseChecker = checker
	return s
}

func TestLastChecked_IsUnsetBeforeAnyCheck(t *testing.T) {
	s := newTestService(stubChecker{})

	if got := s.LastChecked(); !got.IsZero() {
		t.Errorf("got %v, want the zero time", got)
	}
}

func TestLastChecked_RecordsACheckThatFoundNothingNewer(t *testing.T) {
	s := newTestService(stubChecker{})
	before := time.Now()

	s.CheckUpdates(context.Background())

	if got := s.LastChecked(); got.Before(before) {
		t.Errorf("got %v, want a time at or after %v", got, before)
	}
	if s.GetLatestRelease(context.Background()) != nil {
		t.Error("want no newer release")
	}
}

func TestLastChecked_RecordsACheckThatFoundANewerRelease(t *testing.T) {
	s := newTestService(stubChecker{release: &version.Release{TagName: "v1.9.0"}})

	s.CheckUpdates(context.Background())

	if s.LastChecked().IsZero() {
		t.Error("want the check time recorded")
	}
	if got := s.GetLatestRelease(context.Background()); got == nil || got.TagName != "v1.9.0" {
		t.Errorf("latest release: got %+v, want v1.9.0", got)
	}
}

func TestLastChecked_StaysUnsetWhenTheCheckFails(t *testing.T) {
	s := newTestService(stubChecker{err: errors.New("github is unreachable")})

	s.CheckUpdates(context.Background())

	if got := s.LastChecked(); !got.IsZero() {
		t.Errorf("got %v, want the zero time", got)
	}
}
