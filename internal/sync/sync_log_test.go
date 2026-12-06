package sync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	gosync "sync"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/proto"
)

func device(id string) domain.DeviceInfo {
	return domain.DeviceInfo{ID: id, Name: id}
}

func report(t *testing.T, svc *service, deviceID, event, message string) {
	t.Helper()
	if err := svc.ReportSyncEvent(context.Background(), "key1", event, device(deviceID), message); err != nil {
		t.Fatalf("ReportSyncEvent(%s) error = %v", event, err)
	}
}

func syncLog(t *testing.T, svc *service) []domain.SyncLogEntry {
	t.Helper()
	svc.Flush()
	page, err := svc.ListSyncLog(context.Background(), "key1", domain.SyncLogQuery{Limit: domain.SyncLogMaxPageSize})
	if err != nil {
		t.Fatalf("ListSyncLog() error = %v", err)
	}
	return page.Entries
}

func finishedSync(t *testing.T, svc *service, deviceID string) domain.SyncLogEntry {
	t.Helper()
	report(t, svc, deviceID, "SYNC_SUCCESS", "")
	entries := syncLog(t, svc)
	if len(entries) == 0 || entries[0].DeviceID != deviceID {
		t.Fatalf("log = %+v, want the newest row to be %s's sync", entries, deviceID)
	}
	return entries[0]
}

func library(categories []*pb.BackupCategory, manga ...*pb.BackupManga) *pb.Backup {
	return &pb.Backup{BackupCategories: categories, BackupManga: manga}
}

func TestSyncLog_CountsWhatAMergeApplied(t *testing.T) {
	seedCategories := []*pb.BackupCategory{{Name: "Reading", Order: 0, Uid: 1, Version: 1}, {Name: "Done", Order: 1, Uid: 2, Version: 1}}
	seed := library(seedCategories,
		mangaOf(1, "/kept", 1, true, chapterOf("/c1", 1, false), chapterOf("/c2", 1, true)),
	)
	undecodable := []byte{0xff, 0xff, 0xff}

	tests := []struct {
		name    string
		prepare func(t *testing.T, svc *service)
		upload  *pb.Backup
		deleted []int64
		want    domain.SyncChanges
	}{
		{
			name:   "new manga and chapters are added",
			upload: library(nil, mangaOf(1, "/new", 1, true, chapterOf("/n1", 1, false), chapterOf("/n2", 1, false))),
			want:   domain.SyncChanges{MangaAdded: 1, ChaptersAdded: 2},
		},
		{
			name:   "a chapter going from unread to read is read",
			upload: library(nil, mangaOf(1, "/kept", 1, true, chapterOf("/c1", 2, true))),
			want:   domain.SyncChanges{ChaptersChanged: 1, ChaptersRead: 1},
		},
		{
			name: "a read chapter that stays read is only changed",
			upload: library(nil, mangaOf(1, "/kept", 1, true, &pb.BackupChapter{
				Url: "/c2", Name: "/c2", Version: 2, Read: true, LastPageRead: 7,
			})),
			want: domain.SyncChanges{ChaptersChanged: 1},
		},
		{
			name:   "a chapter arriving already read is added, not read",
			upload: library(nil, mangaOf(1, "/kept", 1, true, chapterOf("/c3", 1, true))),
			want:   domain.SyncChanges{ChaptersAdded: 1},
		},
		{
			name:   "a renamed category is changed and renamed",
			upload: library([]*pb.BackupCategory{{Name: "Reading now", Order: 0, Uid: 1, Version: 2}}),
			want:   domain.SyncChanges{CategoriesChanged: 1, CategoriesRenamed: 1},
		},
		{
			name:   "a category changed without a new name is not renamed",
			upload: library([]*pb.BackupCategory{{Name: "Reading", Order: 0, Uid: 1, Version: 2, Flags: 4}}),
			want:   domain.SyncChanges{CategoriesChanged: 1},
		},
		{
			name:   "a new category is added",
			upload: library([]*pb.BackupCategory{{Name: "Later", Order: 2, Uid: 3, Version: 1}}),
			want:   domain.SyncChanges{CategoriesAdded: 1},
		},
		{
			name:    "a deleted category is removed",
			upload:  library(nil),
			deleted: []int64{2},
			want:    domain.SyncChanges{CategoriesRemoved: 1},
		},
		{
			name:    "deleting an unknown category changes nothing",
			upload:  library(nil),
			deleted: []int64{99},
			want:    domain.SyncChanges{},
		},
		{
			name: "an item brought back from a tombstone is added",
			prepare: func(t *testing.T, svc *service) {
				sync2(t, svc, "A", 0, false, library(nil), 2)
			},
			upload: library([]*pb.BackupCategory{{Name: "Done", Order: 1, Uid: 2, Version: 5}}),
			want:   domain.SyncChanges{CategoriesAdded: 1},
		},
		{
			name:   "an item the server version wins is not counted",
			upload: library(nil, mangaOf(1, "/kept", 0, true, chapterOf("/c1", 0, true))),
			want:   domain.SyncChanges{},
		},
		{
			name:   "an identical upload changes nothing",
			upload: seed,
			want:   domain.SyncChanges{},
		},
		{
			name: "history and other kinds are counted as changed",
			upload: &pb.Backup{
				BackupManga: []*pb.BackupManga{{
					Source: 1, Url: "/kept", Title: "/kept", Version: 1, Favorite: new(true),
					History: []*pb.BackupHistory{{Url: "/c1", LastRead: 1700000000}},
				}},
				BackupSources: []*pb.BackupSource{{Name: "Source", SourceId: 1}},
				Items:         []*pb.BackupSyncItem{{Kind: "source_category", Key: "a", Version: 1, Payload: []byte("x")}},
			},
			want: domain.SyncChanges{HistoryChanged: 1, OtherChanged: 2},
		},
		{
			name: "a stored chapter that cannot be decoded counts as changed only",
			prepare: func(t *testing.T, svc *service) {
				ctx := context.Background()
				err := svc.store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
					key := backup.MangaKey(1, "/kept")
					_, _, err := tx.Apply(ctx, &merge.Result{Writes: []*merge.Item{{
						Kind: merge.KindChapter, Key: backup.ChapterKey(key, "/c1"), ParentKey: key, Version: 1, Payload: undecodable,
					}}}, "A")
					return err
				})
				if err != nil {
					t.Fatal(err)
				}
			},
			upload: library(nil, mangaOf(1, "/kept", 1, true, chapterOf("/c1", 2, true))),
			want:   domain.SyncChanges{ChaptersChanged: 1},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			sync2(t, svc, "A", 0, true, seed)
			report(t, svc, "A", "SYNC_SUCCESS", "")
			if tc.prepare != nil {
				tc.prepare(t, svc)
			}

			sync2(t, svc, "B", 1, false, tc.upload, tc.deleted...)

			if got := finishedSync(t, svc, "B").Changes; got != tc.want {
				t.Errorf("changes = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestSyncLog_FirstFullSyncAddsEverything(t *testing.T) {
	svc, _ := newTestService(t)

	sync2(t, svc, "A", 0, true, library(
		[]*pb.BackupCategory{{Name: "Reading", Order: 0, Uid: 1, Version: 1}},
		mangaOf(1, "/a", 1, true, chapterOf("/c1", 1, true), chapterOf("/c2", 1, false)),
		mangaOf(1, "/b", 1, true),
	))

	got := finishedSync(t, svc, "A")
	want := domain.SyncChanges{MangaAdded: 2, ChaptersAdded: 2, CategoriesAdded: 1}
	if got.Changes != want || got.Kind != domain.SyncLogKindFull || got.UploadedItems != 5 || got.Protocol != ProtocolV2 || got.Status != domain.SyncLogStatusSuccess {
		t.Errorf("entry = %+v, want a successful full v2 sync of 5 items adding %+v", got, want)
	}
	if got.SentItems != 5 {
		t.Errorf("sent items = %d, want the 5 items of the full answer", got.SentItems)
	}
}

func TestSyncLog_CountsARecomputedMergeOnce(t *testing.T) {
	svc, _ := newTestService(t)
	plain := svc.store
	seed := sync2(t, svc, "A", 0, true, library(nil,
		mangaOf(1, "/m", 1, true, chapterOf("/c1", 1, false), chapterOf("/c2", 1, false)),
	))
	report(t, svc, "A", "SYNC_SUCCESS", "")
	rec := recordStore(svc)
	fired := false
	rec.afterRead = func(calls []string) {
		if fired || !slices.Contains(calls, "Categories") {
			return
		}
		fired = true
		writeThroughPlainStore(t, svc, plain, "C", library(nil, mangaOf(1, "/m", 1, true, chapterOf("/c2", 5, true))))
	}

	sync2(t, svc, "B", seed.Cursor, false, library(nil,
		mangaOf(1, "/m", 2, true, chapterOf("/c1", 2, true), chapterOf("/c2", 2, true)),
	))

	if !fired {
		t.Fatal("the merge never prepared against a read transaction")
	}
	want := domain.SyncChanges{MangaChanged: 1, ChaptersChanged: 1, ChaptersRead: 1}
	if got := finishedSync(t, svc, "B").Changes; got != want {
		t.Errorf("changes = %+v, want %+v: only what the second merge applied", got, want)
	}
}

func TestSyncLog_DeletionsCountAsRemoved(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	sync2(t, svc, "A", 0, true, library(
		[]*pb.BackupCategory{{Name: "Reading", Order: 0, Uid: 1, Version: 1}},
		mangaOf(1, "/a", 1, true, chapterOf("/c1", 1, false), chapterOf("/c2", 1, false)),
	))
	report(t, svc, "A", "SYNC_SUCCESS", "")
	mangaKey := backup.MangaKey(1, "/a")

	defer svc.ObserveSyncRequest("key1", device("B"))()
	_, err := svc.DeleteItems(ctx, "key1", device("B"), []merge.Tombstone{
		{Kind: merge.KindManga, Key: mangaKey},
		{Kind: merge.KindChapter, Key: backup.ChapterKey(mangaKey, "/c1")},
		{Kind: merge.KindChapter, Key: backup.ChapterKey(mangaKey, "/missing")},
		{Kind: merge.KindCategory, Key: "uid:1"},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := domain.SyncChanges{MangaRemoved: 1, ChaptersRemoved: 1, CategoriesRemoved: 1}
	if got := finishedSync(t, svc, "B").Changes; got != want {
		t.Errorf("changes = %+v, want %+v", got, want)
	}
}

func TestSyncLog_DeletionOlderThanTheStoredItemIsNotCounted(t *testing.T) {
	svc, _ := newTestService(t)
	chapter := chapterOf("/c1", 1, false)
	chapter.LastModifiedAt = 2_000
	sync2(t, svc, "A", 0, true, library(nil, mangaOf(1, "/a", 1, true, chapter, chapterOf("/c2", 1, false))))
	report(t, svc, "A", "SYNC_SUCCESS", "")
	mangaKey := backup.MangaKey(1, "/a")

	defer svc.ObserveSyncRequest("key1", device("B"))()
	_, err := svc.DeleteItems(context.Background(), "key1", device("B"), []merge.Tombstone{
		{Kind: merge.KindChapter, Key: backup.ChapterKey(mangaKey, "/c1"), At: 1_000},
		{Kind: merge.KindChapter, Key: backup.ChapterKey(mangaKey, "/c2"), At: 3_000},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := domain.SyncChanges{ChaptersRemoved: 1}
	if got := finishedSync(t, svc, "B").Changes; got != want {
		t.Errorf("changes = %+v, want %+v", got, want)
	}
}

func TestSyncLog_DeltaCountsWhatAnotherDeviceChanged(t *testing.T) {
	svc, _ := newTestService(t)
	first := sync2(t, svc, "A", 0, true, library(nil, mangaOf(1, "/a", 1, true, chapterOf("/c1", 1, false), chapterOf("/c2", 1, false))))
	report(t, svc, "A", "SYNC_SUCCESS", "")
	sync2(t, svc, "B", 0, true, library(nil, mangaOf(1, "/a", 1, true, chapterOf("/c1", 2, true), chapterOf("/c2", 1, false))))
	report(t, svc, "B", "SYNC_SUCCESS", "")

	sync2(t, svc, "A", first.Cursor, false, library(nil))

	got := finishedSync(t, svc, "A")
	if got.SentItems != 1 || got.Changes != (domain.SyncChanges{}) || got.Kind != domain.SyncLogKindDelta {
		t.Errorf("entry = %+v, want a delta that sent the one chapter B changed and changed nothing", got)
	}
}

func TestSyncLog_OneRowForASyncInParts(t *testing.T) {
	svc, _ := newTestService(t)
	const count = 4
	all := make([]*pb.BackupManga, 0, 40)
	for i := range 40 {
		all = append(all, mangaOf(1, "/m"+string(rune('a'+i%26))+string(rune('a'+i/26)), 1, true, chapterOf("/c1", 1, false)))
	}
	report(t, svc, "A", "SYNC_STARTED", "")

	for index := range count {
		part := Part{Index: index, Count: count}
		var body []*pb.BackupManga
		for _, m := range all {
			if part.contains(backup.MangaKey(m.Source, m.Url)) {
				body = append(body, m)
			}
		}
		_, err := svc.Merge(context.Background(), MergeRequest{APIKey: "key1", Device: device("A"), Full: true, Part: &part, Backup: library(nil, body...), BodyBytes: 100})
		if err != nil {
			t.Fatalf("part %s: %v", part, err)
		}
	}
	report(t, svc, "A", "SYNC_SUCCESS", "")

	entries := syncLog(t, svc)
	if len(entries) != 1 {
		t.Fatalf("log = %+v, want one row for the whole sync", entries)
	}
	want := domain.SyncChanges{MangaAdded: 40, ChaptersAdded: 40}
	if got := entries[0]; got.Changes != want || got.Kind != domain.SyncLogKindFull || got.UploadedItems != 80 || got.BytesReceived != 100*count {
		t.Errorf("entry = %+v, want one full sync of 80 items and %d bytes adding %+v", got, 100*count, want)
	}
}

func TestSyncLog_EachTerminalEventWritesARow(t *testing.T) {
	tests := []struct {
		event       string
		message     string
		wantStatus  domain.SyncLogStatus
		wantMessage string
	}{
		{"SYNC_SUCCESS", "", domain.SyncLogStatusSuccess, ""},
		{"SYNC_FAILED", "HTTP 413", domain.SyncLogStatusFailed, "HTTP 413"},
		{"SYNC_ERROR", "boom", domain.SyncLogStatusError, "boom"},
		{"SYNC_CANCELLED", "", domain.SyncLogStatusCancelled, ""},
	}
	for _, tc := range tests {
		t.Run(tc.event, func(t *testing.T) {
			svc, _ := newTestService(t)
			svc.ObserveSyncRequest("key1", device("A"))()

			report(t, svc, "A", tc.event, tc.message)

			entries := syncLog(t, svc)
			if len(entries) != 1 || entries[0].Status != tc.wantStatus || entries[0].Message != tc.wantMessage || entries[0].DeviceName != "A" {
				t.Errorf("log = %+v, want one %s row with message %q", entries, tc.wantStatus, tc.wantMessage)
			}
		})
	}
}

func TestSyncLog_TerminalEventWithoutASessionWritesAnEmptyRow(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, library(nil, mangaOf(1, "/a", 1, true)))
	report(t, svc, "A", "SYNC_SUCCESS", "")

	report(t, svc, "A", "SYNC_FAILED", "no network")

	entries := syncLog(t, svc)
	if len(entries) != 2 {
		t.Fatalf("log = %+v, want the first sync and the failure", entries)
	}
	got := entries[0]
	if got.Status != domain.SyncLogStatusFailed || got.Message != "no network" || got.UploadedItems != 0 || got.Changes != (domain.SyncChanges{}) {
		t.Errorf("entry = %+v, want a failed row with zero counts", got)
	}
}

func TestSyncLog_OpenSyncsAreFlushedAsUnreportedOnClose(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, library(nil, mangaOf(1, "/a", 1, true)))

	svc.Close()

	entries := syncLog(t, svc)
	if len(entries) != 1 || entries[0].Status != domain.SyncLogStatusUnreported || entries[0].Changes.MangaAdded != 1 {
		t.Errorf("log = %+v, want the open sync recorded as unreported with its counts", entries)
	}
}

func TestSyncLog_OldMethodSyncsAreNotRecorded(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	blob, err := backup.Encode(library(nil, mangaOf(1, "/m", 1, true)))
	if err != nil {
		t.Fatal(err)
	}

	report(t, svc, "old", "SYNC_STARTED", "")
	if _, err := svc.GetContent(ctx, "key1"); err != nil && !errors.Is(err, ErrNoData) {
		t.Fatal(err)
	}
	svc.RecordContentAccess(ctx, "key1", device("old"), false, ProtocolV1)
	if _, err := svc.PutContent(ctx, "key1", device("old"), "", blob); err != nil {
		t.Fatal(err)
	}
	svc.RecordContentAccess(ctx, "key1", device("old"), true, ProtocolV1)
	report(t, svc, "old", "SYNC_SUCCESS", "")
	report(t, svc, "old", "SYNC_FAILED", "later failure")
	report(t, svc, "old", "SYNC_STARTED", "")
	svc.Close()

	if entries := syncLog(t, svc); len(entries) != 0 {
		t.Errorf("log = %+v, want no rows for a device on the old method", entries)
	}
}

func TestSyncLog_AnEventOnlyFailureOfAnOldMethodDeviceIsNotRecorded(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	blob, err := backup.Encode(library(nil, mangaOf(1, "/m", 1, true)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PutContent(ctx, "key1", device("old"), "", blob); err != nil {
		t.Fatal(err)
	}
	svc.RecordContentAccess(ctx, "key1", device("old"), true, ProtocolV1)
	svc.Flush()

	report(t, svc, "old", "SYNC_STARTED", "")
	report(t, svc, "old", "SYNC_FAILED", "no network")

	if entries := syncLog(t, svc); len(entries) != 0 {
		t.Errorf("log = %+v, want nothing for a device on the old method", entries)
	}
}

func TestSyncLog_AnEventOnlyFailureOfAnUnknownDeviceIsNotRecorded(t *testing.T) {
	svc, _ := newTestService(t)

	report(t, svc, "never-seen", "SYNC_STARTED", "")
	report(t, svc, "never-seen", "SYNC_FAILED", "no network")

	if entries := syncLog(t, svc); len(entries) != 0 {
		t.Errorf("log = %+v, want nothing while the device's method is unknown", entries)
	}
}

func TestSyncLog_ADeletionTheStoreRejectsIsNotCounted(t *testing.T) {
	svc, _ := newTestService(t)
	ahead := chapterOf("/c1", 1, false)
	ahead.LastModifiedAt = time.Now().Add(time.Hour).Unix()
	sync2(t, svc, "A", 0, true, library(nil, mangaOf(1, "/a", 1, true, ahead, chapterOf("/c2", 1, false))))
	report(t, svc, "A", "SYNC_SUCCESS", "")
	mangaKey := backup.MangaKey(1, "/a")

	defer svc.ObserveSyncRequest("key1", device("B"))()
	applied, err := svc.DeleteItems(context.Background(), "key1", device("B"), []merge.Tombstone{
		{Kind: merge.KindChapter, Key: backup.ChapterKey(mangaKey, "/c1"), At: time.Now().Add(2 * time.Hour).Unix()},
		{Kind: merge.KindChapter, Key: backup.ChapterKey(mangaKey, "/c2")},
	})
	if err != nil || applied != 1 {
		t.Fatalf("DeleteItems() = %d, %v, want the store to apply only /c2", applied, err)
	}

	want := domain.SyncChanges{ChaptersRemoved: 1}
	if got := finishedSync(t, svc, "B").Changes; got != want {
		t.Errorf("changes = %+v, want %+v", got, want)
	}
}

func TestService_CloseStopsTheSweeperAndIsSafeTwice(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, library(nil, mangaOf(1, "/a", 1, true)))

	svc.Close()

	select {
	case <-svc.sweepDone:
	default:
		t.Fatal("the session sweeper is still running after Close")
	}
	svc.Close()
	if entries := syncLog(t, svc); len(entries) != 1 {
		t.Errorf("log = %+v, want the open sync recorded once", entries)
	}
}

func TestSyncLog_PartsArrivingConcurrentlyMakeOneRow(t *testing.T) {
	svc, _ := newTestService(t)
	const count = 8
	all := make([]*pb.BackupManga, 0, 64)
	for i := range 64 {
		all = append(all, mangaOf(1, fmt.Sprintf("/m%02d", i), 1, true, chapterOf("/c1", 1, false)))
	}
	report(t, svc, "A", "SYNC_STARTED", "")

	var wg gosync.WaitGroup
	for index := range count {
		wg.Go(func() {
			part := Part{Index: index, Count: count}
			var body []*pb.BackupManga
			for _, m := range all {
				if part.contains(backup.MangaKey(m.Source, m.Url)) {
					body = append(body, m)
				}
			}
			finished := svc.ObserveSyncRequest("key1", device("A"))
			defer finished()
			if _, err := svc.Merge(context.Background(), MergeRequest{APIKey: "key1", Device: device("A"), Full: true, Part: &part, Backup: library(nil, body...)}); err != nil {
				t.Errorf("part %s: %v", part, err)
			}
			svc.sessions.expireIdle()
			_ = svc.sessions.openSyncs("key1")
		})
	}
	wg.Wait()
	report(t, svc, "A", "SYNC_SUCCESS", "")

	entries := syncLog(t, svc)
	want := domain.SyncChanges{MangaAdded: 64, ChaptersAdded: 64}
	if len(entries) != 1 || entries[0].Changes != want || entries[0].UploadedItems != 128 {
		t.Errorf("log = %+v, want one row adding %+v", entries, want)
	}
}

type failingSyncLog struct{ calls int }

func (f *failingSyncLog) InsertSyncLog(context.Context, string, domain.SyncLogEntry) error {
	f.calls++
	return errors.New("disk full")
}

func TestSyncLog_AFailingRecorderNeverFailsTheSync(t *testing.T) {
	svc, _ := newTestService(t)
	recorder := &failingSyncLog{}
	svc.syncLog = recorder

	resp := sync2(t, svc, "A", 0, true, library(nil, mangaOf(1, "/a", 1, true)))
	report(t, svc, "A", "SYNC_SUCCESS", "")
	svc.Flush()

	if recorder.calls != 1 {
		t.Errorf("recorder calls = %d, want the one failed attempt", recorder.calls)
	}
	if len(urls(resp.Backup)) != 1 {
		t.Errorf("merge answer = %v, want the library back", urls(resp.Backup))
	}
	again := sync2(t, svc, "A", resp.Cursor, false, library(nil, mangaOf(1, "/b", 1, true)))
	if again.Cursor <= resp.Cursor {
		t.Errorf("cursor = %d after %d, want the next sync applied", again.Cursor, resp.Cursor)
	}
}

func TestSyncLog_AFullQueueStillRecordsTheSync(t *testing.T) {
	svc, _ := newTestService(t)
	release := make(chan struct{})
	svc.bookkeep(context.Background(), func(context.Context) { <-release })
	for range bookkeepingQueue {
		svc.bookkeep(context.Background(), func(context.Context) {})
	}

	mergedRequest(svc.sessions, "key1", device("A"), mergeObservation{uploadedItems: 1})
	svc.sessions.finish("key1", device("A"), domain.SyncLogStatusSuccess, "")
	close(release)

	if entries := syncLog(t, svc); len(entries) != 1 {
		t.Errorf("log = %+v, want the row written although the queue was full", entries)
	}
}

func BenchmarkCountChanges_100kChaptersMarkedRead(b *testing.B) {
	const chapters = 100_000
	mangaKey := backup.MangaKey(1, "/m")
	encode := func(read bool, i int) []byte {
		payload, err := proto.Marshal(&pb.BackupChapter{Url: fmt.Sprintf("/chapter/%d", i), Name: fmt.Sprintf("Chapter %d", i), Read: read, LastPageRead: 12, ChapterNumber: float32(i), DateUpload: 1_700_000_000_000})
		if err != nil {
			b.Fatal(err)
		}
		return payload
	}
	view := &storeView{items: map[merge.Kind]map[string]*merge.Item{merge.KindChapter: make(map[string]*merge.Item, chapters)}}
	applied := &merge.Result{Writes: make([]*merge.Item, 0, chapters)}
	for i := range chapters {
		key := backup.ChapterKey(mangaKey, fmt.Sprintf("/chapter/%d", i))
		view.items[merge.KindChapter][key] = &merge.Item{Kind: merge.KindChapter, Key: key, Version: 1, Payload: encode(false, i)}
		applied.Writes = append(applied.Writes, &merge.Item{Kind: merge.KindChapter, Key: key, Version: 2, Payload: encode(true, i)})
	}

	for b.Loop() {
		if got := countChanges(view, applied.Writes, nil); got.ChaptersRead != chapters {
			b.Fatalf("chapters read = %d, want %d", got.ChaptersRead, chapters)
		}
	}
}
