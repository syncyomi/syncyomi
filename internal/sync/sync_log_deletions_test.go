package sync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
)

var errLookup = errors.New("lookup failed")

type failingLookupReader struct {
	domain.SyncStoreReader
}

func (failingLookupReader) ItemsByKeys(context.Context, map[merge.Kind][]string) ([]*merge.Item, error) {
	return nil, errLookup
}

func TestAppliedTombstones_ReturnsTheLookupError(t *testing.T) {
	svc, _ := newTestService(t)
	res := &merge.Result{Tombstones: []merge.Tombstone{
		{Kind: merge.KindChapter, Key: "a"},
		{Kind: merge.KindChapter, Key: "b"},
	}}

	got, err := svc.appliedTombstones(context.Background(), failingLookupReader{}, res, 1)

	if !errors.Is(err, errLookup) || got != nil {
		t.Errorf("appliedTombstones() = %v, %v, want no deletions and the lookup error", got, err)
	}
}

type lookupFailsAfterApply struct {
	domain.SyncStoreTx
	applied *bool
}

func (tx lookupFailsAfterApply) Apply(ctx context.Context, res *merge.Result, device string) (int64, int, error) {
	*tx.applied = true
	return tx.SyncStoreTx.Apply(ctx, res, device)
}

func (tx lookupFailsAfterApply) ItemsByKeys(ctx context.Context, keys map[merge.Kind][]string) ([]*merge.Item, error) {
	if *tx.applied {
		return nil, errLookup
	}
	return tx.SyncStoreTx.ItemsByKeys(ctx, keys)
}

type storeWhoseLookupFailsAfterApply struct {
	domain.SyncStore
}

func (s storeWhoseLookupFailsAfterApply) Tx(ctx context.Context, apiKey string, fn func(tx domain.SyncStoreTx) error) error {
	return s.SyncStore.Tx(ctx, apiKey, func(tx domain.SyncStoreTx) error {
		return fn(lookupFailsAfterApply{SyncStoreTx: tx, applied: new(bool)})
	})
}

func TestSyncLog_AFailedDeletionLookupLeavesThemOutWithoutFailingTheDelete(t *testing.T) {
	svc, _ := newTestService(t)
	ahead := chapterOf("/c1", 1, false)
	ahead.LastModifiedAt = time.Now().Add(time.Hour).Unix()
	sync2(t, svc, "A", 0, true, library(nil, mangaOf(1, "/a", 1, true, ahead, chapterOf("/c2", 1, false))))
	report(t, svc, "A", "SYNC_SUCCESS", "")
	mangaKey := backup.MangaKey(1, "/a")
	svc.store = storeWhoseLookupFailsAfterApply{SyncStore: svc.store}

	defer svc.ObserveSyncRequest("key1", device("B"))()
	applied, err := svc.DeleteItems(context.Background(), "key1", device("B"), []merge.Tombstone{
		{Kind: merge.KindChapter, Key: backup.ChapterKey(mangaKey, "/c1"), At: time.Now().Add(2 * time.Hour).Unix()},
		{Kind: merge.KindChapter, Key: backup.ChapterKey(mangaKey, "/c2")},
	})

	if err != nil || applied != 1 {
		t.Fatalf("DeleteItems() = %d, %v, want the one deletion applied although the lookup failed", applied, err)
	}
	if got := finishedSync(t, svc, "B").Changes; got != (domain.SyncChanges{}) {
		t.Errorf("changes = %+v, want the deletions left out", got)
	}
}
