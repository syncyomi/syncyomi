package sync

import (
	"context"
	"fmt"
	"reflect"
	gosync "sync"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
)

func newTimedNotifyingService(t *testing.T) (*service, *recordingNotifier, *fakeClock) {
	t.Helper()
	svc, notifier := newNotifyingService(t)
	clock := newFakeClock()
	svc.sessions.now = clock.Now
	return svc, notifier, clock
}

func TestReportSyncEvent_NotifiesWithWhatTheSyncDid(t *testing.T) {
	svc, notifier, clock := newTimedNotifyingService(t)
	report(t, svc, "A", "SYNC_STARTED", "")
	clock.Advance(1200 * time.Millisecond)
	resp := sync2(t, svc, "A", 0, true, library(nil, mangaOf(1, "/a", 1, true, chapterOf("/c1", 1, false))))
	clock.Advance(2 * time.Second)

	report(t, svc, "A", "SYNC_SUCCESS", "")

	want := &domain.NotificationSync{
		Kind:          domain.SyncLogKindFull,
		DurationMS:    3200,
		UploadedItems: 2,
		SentItems:     resp.sentItems,
		Changes:       domain.SyncChanges{MangaAdded: 1, ChaptersAdded: 1},
	}
	if got := notifier.last(t).Sync; !reflect.DeepEqual(got, want) {
		t.Errorf("sync = %+v, want %+v", got, want)
	}
}

func TestReportSyncEvent_NotifiesEveryEndingWithItsSync(t *testing.T) {
	for _, event := range []string{"SYNC_FAILED", "SYNC_ERROR", "SYNC_CANCELLED"} {
		t.Run(event, func(t *testing.T) {
			svc, notifier, clock := newTimedNotifyingService(t)
			sync2(t, svc, "A", 0, false, library(nil, mangaOf(1, "/a", 1, true)))
			clock.Advance(8 * time.Millisecond)

			report(t, svc, "A", event, "stopped")

			got := notifier.last(t).Sync
			if got == nil || got.Kind != domain.SyncLogKindDelta || got.DurationMS != 8 || got.Changes.MangaAdded != 1 {
				t.Errorf("sync = %+v, want a delta of 8 ms that added one manga", got)
			}
		})
	}
}

func TestReportSyncEvent_LeavesTheKindOutBeforeAnythingMerged(t *testing.T) {
	svc, notifier, clock := newTimedNotifyingService(t)
	svc.ObserveSyncRequest("key1", device("A"))()
	clock.Advance(65 * time.Second)

	report(t, svc, "A", "SYNC_FAILED", "no network")

	want := &domain.NotificationSync{DurationMS: 65000}
	if got := notifier.last(t).Sync; !reflect.DeepEqual(got, want) {
		t.Errorf("sync = %+v, want %+v", got, want)
	}
}

func TestReportSyncEvent_SendsNoSyncDetailWithoutASession(t *testing.T) {
	tests := []struct {
		name   string
		before func(t *testing.T, svc *service)
		event  string
	}{
		{name: "an ending nothing came before", before: func(*testing.T, *service) {}, event: "SYNC_SUCCESS"},
		{
			name:   "a device on the older method, which only reports events",
			before: func(t *testing.T, svc *service) { report(t, svc, "A", "SYNC_STARTED", "") },
			event:  "SYNC_SUCCESS",
		},
		{
			name: "a second ending for the same sync",
			before: func(t *testing.T, svc *service) {
				sync2(t, svc, "A", 0, true, library(nil, mangaOf(1, "/a", 1, true)))
				report(t, svc, "A", "SYNC_SUCCESS", "")
			},
			event: "SYNC_FAILED",
		},
		{
			name:   "a start",
			before: func(t *testing.T, svc *service) { sync2(t, svc, "A", 0, true, library(nil, mangaOf(1, "/a", 1, true))) },
			event:  "SYNC_STARTED",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, notifier, _ := newTimedNotifyingService(t)
			tc.before(t, svc)

			report(t, svc, "A", tc.event, "")

			got := notifier.last(t)
			if got.Sync != nil {
				t.Errorf("sync = %+v, want none", got.Sync)
			}
			if got.Event != domain.NotificationEvent(tc.event) || got.Device == nil {
				t.Errorf("payload = %+v, want the %s message for the device as before", got, tc.event)
			}
		})
	}
}

func TestReportSyncEvent_AnEndingWhileAPartStillMergesShowsTheCountsSoFar(t *testing.T) {
	svc, notifier, _ := newTimedNotifyingService(t)
	const count = 4
	all := make([]*pb.BackupManga, 0, 32)
	for i := range 32 {
		all = append(all, mangaOf(1, fmt.Sprintf("/m%02d", i), 1, true))
	}
	partOf := func(index int) (Part, *pb.Backup) {
		part := Part{Index: index, Count: count}
		var body []*pb.BackupManga
		for _, m := range all {
			if part.contains(backup.MangaKey(m.Source, m.Url)) {
				body = append(body, m)
			}
		}
		return part, library(nil, body...)
	}
	first, firstBody := partOf(0)
	firstEnded := svc.ObserveSyncRequest("key1", device("A"))
	if _, err := svc.Merge(context.Background(), MergeRequest{APIKey: "key1", Device: device("A"), Full: true, Part: &first, Backup: firstBody}); err != nil {
		t.Fatal(err)
	}
	firstEnded()

	var wg gosync.WaitGroup
	for index := 1; index < count; index++ {
		wg.Go(func() {
			part, body := partOf(index)
			finished := svc.ObserveSyncRequest("key1", device("A"))
			defer finished()
			if _, err := svc.Merge(context.Background(), MergeRequest{APIKey: "key1", Device: device("A"), Full: true, Part: &part, Backup: body}); err != nil {
				t.Errorf("part %s: %v", part, err)
			}
		})
	}
	report(t, svc, "A", "SYNC_SUCCESS", "")
	wg.Wait()

	got := notifier.last(t).Sync
	if got == nil || got.Kind != domain.SyncLogKindFull {
		t.Fatalf("sync = %+v, want the full sync that had merged its first part", got)
	}
	if added := got.Changes.MangaAdded; added < len(firstBody.BackupManga) || added > len(all) {
		t.Errorf("manga added = %d, want at least the %d of the first part and at most all %d", added, len(firstBody.BackupManga), len(all))
	}
}
