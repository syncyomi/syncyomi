package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/logger"
)

type fakeAPIRepo struct {
	keys        map[string]domain.APIKey
	getKeysErr  error
	getKeyCalls int
	purged      chan struct{}
}

func (f *fakeAPIRepo) Store(ctx context.Context, key *domain.APIKey) error {
	f.keys[key.Key] = *key
	return nil
}

func (f *fakeAPIRepo) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	delete(f.keys, key)
	return nil
}

func (f *fakeAPIRepo) PurgeDeletedKeys(ctx context.Context) error {
	if f.purged != nil {
		f.purged <- struct{}{}
	}
	return nil
}

func (f *fakeAPIRepo) GetKeys(ctx context.Context) ([]domain.APIKey, error) {
	f.getKeyCalls++
	if f.getKeysErr != nil {
		return nil, f.getKeysErr
	}
	out := make([]domain.APIKey, 0, len(f.keys))
	for _, k := range f.keys {
		out = append(out, k)
	}
	return out, nil
}

func (f *fakeAPIRepo) Get(ctx context.Context, key string) (*domain.APIKey, error) {
	k, ok := f.keys[key]
	if !ok {
		return nil, errors.New("not found")
	}
	return &k, nil
}

func newTestService(repo domain.APIRepo) *service {
	return NewService(logger.Mock(), repo).(*service)
}

func awaitPurge(t *testing.T, repo *fakeAPIRepo) {
	t.Helper()
	select {
	case <-repo.purged:
	case <-time.After(5 * time.Second):
		t.Fatal("no purge ran")
	}
}

func TestDeleteFinishesAfterTheRequestIsCancelled(t *testing.T) {
	repo := &fakeAPIRepo{keys: map[string]domain.APIKey{"abc": {Name: "phone", Key: "abc"}}}
	svc := newTestService(repo)
	t.Cleanup(svc.Close)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := svc.Delete(ctx, "abc"); err != nil {
		t.Fatalf("Delete() with a cancelled request error = %v, want the key deleted", err)
	}

	if _, ok := repo.keys["abc"]; ok {
		t.Error("key still stored after Delete()")
	}
}

func TestDeletePurgesTheKeysDataInTheBackground(t *testing.T) {
	repo := &fakeAPIRepo{keys: map[string]domain.APIKey{"abc": {Name: "phone", Key: "abc"}}, purged: make(chan struct{}, 1)}
	svc := newTestService(repo)
	t.Cleanup(svc.Close)

	if err := svc.Delete(context.Background(), "abc"); err != nil {
		t.Fatal(err)
	}

	awaitPurge(t, repo)
}

func TestPurgeDeletedKeysRunsAPurge(t *testing.T) {
	repo := &fakeAPIRepo{keys: map[string]domain.APIKey{}, purged: make(chan struct{}, 1)}
	svc := newTestService(repo)
	t.Cleanup(svc.Close)

	svc.PurgeDeletedKeys()

	awaitPurge(t, repo)
}

func TestValidateAPIKey(t *testing.T) {
	repo := &fakeAPIRepo{keys: map[string]domain.APIKey{
		"abc": {Name: "phone", Key: "abc"},
	}}
	svc := newTestService(repo)
	ctx := context.Background()

	if !svc.ValidateAPIKey(ctx, "abc") {
		t.Error("known key rejected")
	}
	if svc.ValidateAPIKey(ctx, "nope") {
		t.Error("unknown key accepted")
	}
	if svc.ValidateAPIKey(ctx, "") {
		t.Error("empty key accepted")
	}

	// many validations, one repo load
	for i := 0; i < 50; i++ {
		svc.ValidateAPIKey(ctx, "abc")
	}
	if repo.getKeyCalls != 1 {
		t.Errorf("GetKeys called %d times, want 1", repo.getKeyCalls)
	}
}

func TestValidateAPIKey_RepoError(t *testing.T) {
	repo := &fakeAPIRepo{keys: map[string]domain.APIKey{}, getKeysErr: errors.New("db down")}
	svc := newTestService(repo)

	if svc.ValidateAPIKey(context.Background(), "abc") {
		t.Error("key accepted while repo errors")
	}
}

func TestCacheFollowsStoreAndDelete(t *testing.T) {
	repo := &fakeAPIRepo{keys: map[string]domain.APIKey{}}
	svc := newTestService(repo)
	ctx := context.Background()

	// warm the cache while empty
	if svc.ValidateAPIKey(ctx, "anything") {
		t.Fatal("empty repo accepted a key")
	}

	key := &domain.APIKey{Name: "tablet"}
	if err := svc.Store(ctx, key); err != nil {
		t.Fatal(err)
	}
	if key.Key == "" {
		t.Fatal("Store did not generate a key")
	}
	if !svc.ValidateAPIKey(ctx, key.Key) {
		t.Error("freshly stored key rejected")
	}

	list, err := svc.List(ctx)
	if err != nil || len(list) != 1 || list[0].Key != key.Key {
		t.Errorf("List = %v, %v; want the stored key", list, err)
	}

	if err := svc.Delete(ctx, key.Key); err != nil {
		t.Fatal(err)
	}
	if svc.ValidateAPIKey(ctx, key.Key) {
		t.Error("deleted key still accepted")
	}

	if repo.getKeyCalls != 1 {
		t.Errorf("GetKeys called %d times, want 1 (cache should be maintained, not reloaded)", repo.getKeyCalls)
	}
}

func TestKeysCanBeValidatedWhileOthersAreStoredAndDeleted(t *testing.T) {
	repo := &fakeAPIRepo{keys: map[string]domain.APIKey{"abc": {Name: "phone", Key: "abc"}}}
	svc := newTestService(repo)
	t.Cleanup(svc.Close)
	ctx := context.Background()
	svc.ValidateAPIKey(ctx, "abc")

	validated := make(chan struct{})
	go func() {
		defer close(validated)
		for range 1000 {
			svc.ValidateAPIKey(ctx, "abc")
		}
	}()
	for range 200 {
		key := &domain.APIKey{Name: "tablet"}
		if err := svc.Store(ctx, key); err != nil {
			t.Fatal(err)
		}
		if err := svc.Delete(ctx, key.Key); err != nil {
			t.Fatal(err)
		}
	}
	<-validated

	if !svc.ValidateAPIKey(ctx, "abc") {
		t.Error("untouched key rejected after other keys came and went")
	}
}
