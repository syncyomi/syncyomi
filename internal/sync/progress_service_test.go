package sync

import (
	"context"
	"errors"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

type countingAPIRepo struct {
	domain.APIRepo
	gets   int
	listed int
}

func (r *countingAPIRepo) Get(ctx context.Context, key string) (*domain.APIKey, error) {
	r.gets++
	return r.APIRepo.Get(ctx, key)
}

func (r *countingAPIRepo) GetKeys(ctx context.Context) ([]domain.APIKey, error) {
	r.listed++
	return r.APIRepo.GetKeys(ctx)
}

type countingSyncRepo struct {
	domain.SyncRepo
	deviceLists int
}

func (r *countingSyncRepo) ListDevices(ctx context.Context, apiKey string) ([]domain.SyncDevice, error) {
	r.deviceLists++
	return r.SyncRepo.ListDevices(ctx, apiKey)
}

func TestService_ABrandNewKeyShowsItsFirstSync(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	defer svc.ObserveSyncRequest("key1", domain.DeviceInfo{ID: "first", Name: "Galaxy Tab S9"})()

	open, err := svc.SyncProgress(ctx, "key1")
	if err != nil || len(open) != 1 || open[0].DeviceName != "Galaxy Tab S9" {
		t.Errorf("SyncProgress() = %+v, %v, want the first sync of the key", open, err)
	}

	status, err := svc.GetStatus(ctx, "key1")
	if err != nil || status == nil || status.Syncing != 1 {
		t.Errorf("GetStatus() = %+v, %v, want a status that counts the sync before any status row exists", status, err)
	}
}

func TestService_AKeyThatNeverSyncedStillHasNoStatus(t *testing.T) {
	svc, _ := newTestService(t)

	status, err := svc.GetStatus(context.Background(), "key1")

	if err != nil || status != nil {
		t.Errorf("GetStatus() = %+v, %v, want nothing known yet", status, err)
	}
}

func TestService_IdleProgressCostsOneKeyLookup(t *testing.T) {
	svc, _ := newTestService(t)
	keys, devices := &countingAPIRepo{APIRepo: svc.apiRepo}, &countingSyncRepo{SyncRepo: svc.repo}
	svc.apiRepo, svc.repo = keys, devices

	idle, err := svc.SyncProgress(context.Background(), "key1")

	if err != nil || idle == nil || len(idle) != 0 {
		t.Fatalf("SyncProgress() = %#v, %v, want an empty list", idle, err)
	}
	if keys.gets != 1 || keys.listed != 0 || devices.deviceLists != 0 {
		t.Errorf("lookups: %d key, %d key lists, %d device lists, want the one key lookup only", keys.gets, keys.listed, devices.deviceLists)
	}
}

func TestService_ProgressOfAnUnknownKeyIsNotFound(t *testing.T) {
	svc, _ := newTestService(t)

	if _, err := svc.SyncProgress(context.Background(), "no-such-key"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("SyncProgress(no-such-key) error = %v, want ErrNotFound", err)
	}
}

func TestService_AKeyDeletedDuringASyncIsNotFoundAndItsSessionDropped(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	report(t, svc, "A", "SYNC_STARTED", "")
	finished := svc.ObserveSyncRequest("key1", device("A"))
	if err := svc.apiRepo.Delete(ctx, "key1"); err != nil {
		t.Fatal(err)
	}

	_, err := svc.SyncProgress(ctx, "key1")

	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("SyncProgress() error = %v, want ErrNotFound for a deleted key", err)
	}
	if open := svc.sessions.openSyncs("key1"); len(open) != 0 {
		t.Errorf("open sessions = %+v, want the deleted key's session dropped", open)
	}
	finished()
}

func TestService_TwoKeysSeeOnlyTheirOwnSyncs(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if err := svc.apiRepo.Store(ctx, &domain.APIKey{Name: "other", Key: "key2", Scopes: []string{}}); err != nil {
		t.Fatal(err)
	}
	defer svc.ObserveSyncRequest("key1", device("phone"))()
	defer svc.ObserveSyncRequest("key2", device("tablet"))()

	for key, want := range map[string]string{"key1": "phone", "key2": "tablet"} {
		open, err := svc.SyncProgress(ctx, key)
		if err != nil || len(open) != 1 || open[0].DeviceID != want {
			t.Errorf("SyncProgress(%s) = %+v, %v, want only %s", key, open, err, want)
		}
	}
}
