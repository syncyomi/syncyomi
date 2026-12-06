package sync

import (
	"context"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

func TestSessionTracker_AMergeDoesNotReopenAForgottenKey(t *testing.T) {
	tracker, _, log := newTestTracker()
	finished := tracker.request("key1", phone)

	tracker.forgetKey("key1")
	tracker.merged("key1", phone, mergeObservation{uploadedItems: 3})
	finished()
	tracker.closeAll()

	if open := tracker.openSyncs("key1"); len(open) != 0 {
		t.Errorf("open = %+v, want no session for the forgotten key", open)
	}
	if closed := log.all(); len(closed) != 0 {
		t.Errorf("closed = %+v, want nothing recorded for the forgotten key", closed)
	}
}

type storeThatRunsAfterAWrite struct {
	domain.SyncStore
	afterWrite func()
}

func (s storeThatRunsAfterAWrite) Tx(ctx context.Context, apiKey string, fn func(tx domain.SyncStoreTx) error) error {
	err := s.SyncStore.Tx(ctx, apiKey, fn)
	s.afterWrite()
	return err
}

func TestService_AKeyDeletedDuringAMergeLeavesNoSessionOrHistoryRow(t *testing.T) {
	svc, _ := newTestService(t)
	recorder := &failingSyncLog{}
	svc.syncLog = recorder
	svc.store = storeThatRunsAfterAWrite{SyncStore: svc.store, afterWrite: func() {
		if err := svc.apiRepo.Delete(context.Background(), "key1"); err != nil {
			t.Errorf("delete the key: %v", err)
		}
		svc.ForgetKey("key1")
	}}
	finished := svc.ObserveSyncRequest("key1", device("A"))

	_, _ = svc.Merge(context.Background(), MergeRequest{APIKey: "key1", Device: device("A"), Full: true, Backup: library(nil, mangaOf(1, "/a", 1, true))})
	finished()
	svc.Close()
	svc.Flush()

	if open := svc.sessions.openSyncs("key1"); len(open) != 0 {
		t.Errorf("open = %+v, want no session for the deleted key", open)
	}
	if recorder.calls != 0 {
		t.Errorf("history writes = %d, want none attempted for the deleted key", recorder.calls)
	}
}
