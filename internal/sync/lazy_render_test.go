package sync

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
)

type renderedState struct {
	seq         int64
	renderedSeq *int64
}

func readRenderedState(t *testing.T, svc *service) renderedState {
	t.Helper()
	ctx := context.Background()
	var state renderedState
	err := svc.store.ReadTx(ctx, "key1", func(tx domain.SyncStoreReader) error {
		rc, err := tx.RenderCache(ctx)
		if err != nil {
			return err
		}
		state.seq = tx.Seq()
		if rc != nil {
			state.renderedSeq = rc.RenderedSeq
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func describeSeq(seq *int64) string {
	if seq == nil {
		return "none"
	}
	return strconv.FormatInt(*seq, 10)
}

func historyCount(t *testing.T, svc *service) int {
	t.Helper()
	entries, err := svc.ListHistory(context.Background(), "key1")
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func seedRenderedLibrary(t *testing.T, svc *service) int64 {
	t.Helper()
	first := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{
		mangaOf(1, "/m", 1, true, chapterOf("/c1", 1, false), chapterOf("/c2", 1, false)),
	}})
	if _, err := svc.Snapshot(context.Background(), "key1", 0); err != nil {
		t.Fatal(err)
	}
	return first.Cursor
}

func readFirstChapter(t *testing.T, svc *service, cursor int64) *MergeResponse {
	t.Helper()
	return sync2(t, svc, "A", cursor, false, &pb.Backup{BackupManga: []*pb.BackupManga{
		mangaOf(1, "/m", 2, true, chapterOf("/c1", 2, true)),
	}})
}

func chapterReadStates(t *testing.T, data []byte) map[string]bool {
	t.Helper()
	b, err := backup.Decode(data, backup.NoLimit)
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]bool{}
	for _, m := range b.BackupManga {
		for _, c := range m.Chapters {
			states[c.Url] = c.Read
		}
	}
	return states
}

func wantMergedChapterStates(t *testing.T, data []byte) {
	t.Helper()
	got := chapterReadStates(t, data)
	if len(got) != 2 || !got["/c1"] || got["/c2"] {
		t.Errorf("chapter read states = %v, want /c1 read and /c2 unread", got)
	}
}

func TestMerge_DeltaLeavesRenderCacheUntouched(t *testing.T) {
	svc, _ := newTestService(t)
	cursor := seedRenderedLibrary(t, svc)
	before := readRenderedState(t, svc)
	historyBefore := historyCount(t, svc)

	readFirstChapter(t, svc, cursor)

	after := readRenderedState(t, svc)
	if after.seq == before.seq {
		t.Fatalf("seq stayed at %d, the delta was expected to change the store", after.seq)
	}
	if before.renderedSeq == nil || after.renderedSeq == nil || *after.renderedSeq != *before.renderedSeq {
		t.Errorf("rendered seq = %s, want it unchanged at %s", describeSeq(after.renderedSeq), describeSeq(before.renderedSeq))
	}
	if got := historyCount(t, svc); got != historyBefore {
		t.Errorf("history entries = %d, want %d", got, historyBefore)
	}
}

func TestMerge_SnapshotAfterDeltaServesMergedState(t *testing.T) {
	svc, _ := newTestService(t)
	cursor := seedRenderedLibrary(t, svc)

	resp := readFirstChapter(t, svc, cursor)

	snap, err := svc.Snapshot(context.Background(), "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	wantMergedChapterStates(t, snap.Data)
	if snap.Cursor != resp.Cursor {
		t.Errorf("snapshot cursor = %d, want %d", snap.Cursor, resp.Cursor)
	}
	if want := etagFor(resp.Cursor); snap.ETag != want {
		t.Errorf("snapshot etag = %q, want %q", snap.ETag, want)
	}
}

func TestMerge_V1ReadAfterDeltaServesMergedState(t *testing.T) {
	svc, _ := newTestService(t)
	cursor := seedRenderedLibrary(t, svc)

	resp := readFirstChapter(t, svc, cursor)

	snap, err := svc.GetContent(context.Background(), "key1")
	if err != nil {
		t.Fatal(err)
	}
	wantMergedChapterStates(t, snap.Data)
	if snap.Cursor != resp.Cursor {
		t.Errorf("content cursor = %d, want %d", snap.Cursor, resp.Cursor)
	}
	if want := etagFor(resp.Cursor); snap.ETag != want {
		t.Errorf("content etag = %q, want %q", snap.ETag, want)
	}
}

func TestDeleteItems_RenderIsServedLazily(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	seedRenderedLibrary(t, svc)
	historyBefore := historyCount(t, svc)

	if _, err := svc.DeleteItems(ctx, "key1", domain.DeviceInfo{ID: "B", Name: "B"},
		[]merge.Tombstone{{Kind: merge.KindManga, Key: "1|/m"}}); err != nil {
		t.Fatal(err)
	}

	state := readRenderedState(t, svc)
	if state.renderedSeq == nil || *state.renderedSeq == state.seq {
		t.Errorf("rendered seq = %s at seq %d, want the render left stale", describeSeq(state.renderedSeq), state.seq)
	}
	if got := historyCount(t, svc); got != historyBefore {
		t.Errorf("history entries = %d, want %d", got, historyBefore)
	}
	snap, err := svc.Snapshot(ctx, "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := backup.Decode(snap.Data, backup.NoLimit); err != nil || len(b.BackupManga) != 0 {
		t.Errorf("deleted manga still served: %v (err %v)", b.GetBackupManga(), err)
	}
	if snap.ETag != etagFor(state.seq) {
		t.Errorf("snapshot etag = %q, want %q", snap.ETag, etagFor(state.seq))
	}
}

type snapshotSchedule struct {
	keys []string
	seqs []int64
}

func recordSnapshotSchedules(t *testing.T, svc *service) *snapshotSchedule {
	t.Helper()
	schedule := &snapshotSchedule{}
	svc.scheduleSnapshot = func(apiKey string) {
		schedule.keys = append(schedule.keys, apiKey)
		schedule.seqs = append(schedule.seqs, readRenderedState(t, svc).seq)
	}
	return schedule
}

func TestMerge_SchedulesSnapshotOnceCommitted(t *testing.T) {
	svc, _ := newTestService(t)
	schedule := recordSnapshotSchedules(t, svc)

	first := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})

	if !slices.Equal(schedule.keys, []string{"key1"}) {
		t.Fatalf("scheduled keys = %v, want [key1]", schedule.keys)
	}
	if schedule.seqs[0] != first.Cursor {
		t.Errorf("seq visible to the scheduler = %d, want the committed %d", schedule.seqs[0], first.Cursor)
	}
}

func TestMerge_SchedulesNoSnapshotWhenNothingChanged(t *testing.T) {
	svc, _ := newTestService(t)
	same := &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}}
	first := sync2(t, svc, "A", 0, true, same)
	schedule := recordSnapshotSchedules(t, svc)

	sync2(t, svc, "A", first.Cursor, false, same)

	if len(schedule.keys) != 0 {
		t.Errorf("scheduled keys = %v, want none", schedule.keys)
	}
}

func TestDeleteItems_SchedulesSnapshotOnceCommitted(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	schedule := recordSnapshotSchedules(t, svc)

	if _, err := svc.DeleteItems(context.Background(), "key1", domain.DeviceInfo{ID: "B", Name: "B"},
		[]merge.Tombstone{{Kind: merge.KindManga, Key: "1|/m"}}); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(schedule.keys, []string{"key1"}) {
		t.Fatalf("scheduled keys = %v, want [key1]", schedule.keys)
	}
	if now := readRenderedState(t, svc).seq; schedule.seqs[0] != now {
		t.Errorf("seq visible to the scheduler = %d, want the committed %d", schedule.seqs[0], now)
	}
}

func TestDeleteItems_SchedulesNoSnapshotWhenNothingChanged(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	schedule := recordSnapshotSchedules(t, svc)

	if _, err := svc.DeleteItems(context.Background(), "key1", domain.DeviceInfo{ID: "B", Name: "B"}, nil); err != nil {
		t.Fatal(err)
	}

	if len(schedule.keys) != 0 {
		t.Errorf("scheduled keys = %v, want none", schedule.keys)
	}
}

func TestRunSnapshot_RendersAndRecordsHistory(t *testing.T) {
	svc, _ := newTestService(t)
	cursor := seedRenderedLibrary(t, svc)
	resp := readFirstChapter(t, svc, cursor)
	historyBefore := historyCount(t, svc)

	svc.runSnapshot("key1")

	state := readRenderedState(t, svc)
	if state.renderedSeq == nil || *state.renderedSeq != resp.Cursor {
		t.Errorf("rendered seq = %s, want %d", describeSeq(state.renderedSeq), resp.Cursor)
	}
	if got := historyCount(t, svc); got != historyBefore+1 {
		t.Errorf("history entries = %d, want %d", got, historyBefore+1)
	}
}

func TestRunSnapshot_ImportsPendingV1UploadBeforeRendering(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	ctx := context.Background()
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatal(err)
	}
	historyBefore := historyCount(t, svc)

	svc.runSnapshot("key1")

	state := readRenderedState(t, svc)
	if state.seq == 0 || state.renderedSeq == nil || *state.renderedSeq != state.seq {
		t.Errorf("rendered seq = %s at seq %d, want a render of the imported store", describeSeq(state.renderedSeq), state.seq)
	}
	if pending, _, _ := rawState(t, svc); pending {
		t.Error("raw upload is still pending after the snapshot")
	}
	if got := historyCount(t, svc); got != historyBefore+1 {
		t.Errorf("history entries = %d, want %d", got, historyBefore+1)
	}
}

func TestPutContent_AcceptedIfMatchAfterV2WriteDoesNotRender(t *testing.T) {
	svc, _ := newTestService(t)
	cursor := seedRenderedLibrary(t, svc)
	before := readRenderedState(t, svc)
	historyBefore := historyCount(t, svc)
	resp := readFirstChapter(t, svc, cursor)
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/other", 1, true)}})

	_, err := svc.PutContent(context.Background(), "key1", domain.DeviceInfo{ID: "phone", Name: "phone"}, etagFor(resp.Cursor), blob)

	if err != nil {
		t.Fatalf("put err = %v, want it accepted", err)
	}
	after := readRenderedState(t, svc)
	if before.renderedSeq == nil || after.renderedSeq == nil || *after.renderedSeq != *before.renderedSeq {
		t.Errorf("rendered seq = %s, want it unchanged at %s", describeSeq(after.renderedSeq), describeSeq(before.renderedSeq))
	}
	if got := historyCount(t, svc); got != historyBefore+1 {
		t.Errorf("history entries = %d, want %d (the upload itself, never a render)", got, historyBefore+1)
	}
}

func TestPutContent_IfMatchAcceptsTheETagOfARenderKeptFromAnOlderServer(t *testing.T) {
	const olderServerETag = "uuid=6f1c1f0e-0c6b-4b7e-9d43-1c3b0e7b2a55"
	svc, _ := newTestService(t)
	ctx := context.Background()
	seedRenderedLibrary(t, svc)
	err := svc.store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		rc, err := tx.RenderCache(ctx)
		if err != nil {
			return err
		}
		return tx.SetRenderCache(ctx, rc.Data, olderServerETag, tx.Seq())
	})
	if err != nil {
		t.Fatal(err)
	}
	served, err := svc.GetContent(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/other", 1, true)}})

	_, err = svc.PutContent(ctx, "key1", domain.DeviceInfo{ID: "phone", Name: "phone"}, served.ETag, blob)

	if served.ETag != olderServerETag || err != nil {
		t.Fatalf("GET served etag %q, PUT with it: err = %v, want %q accepted", served.ETag, err, olderServerETag)
	}
}

func TestPutContent_IfMatchRejectsRenderLeftStaleByV2Write(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	cursor := seedRenderedLibrary(t, svc)
	stale, err := svc.GetContent(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	readFirstChapter(t, svc, cursor)
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/other", 1, true)}})

	_, err = svc.PutContent(ctx, "key1", domain.DeviceInfo{ID: "phone", Name: "phone"}, stale.ETag, blob)

	if !errors.Is(err, ErrPreconditionFailed) {
		t.Fatalf("put with etag %q after a v2 write: err = %v, want ErrPreconditionFailed", stale.ETag, err)
	}
	snap, err := svc.GetContent(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	wantMergedChapterStates(t, snap.Data)
}
