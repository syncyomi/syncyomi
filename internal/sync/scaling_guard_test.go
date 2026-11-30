package sync

import (
	"context"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"google.golang.org/protobuf/proto"
)

const (
	guardChaptersPerManga = 10
	guardLibrarySize      = 300
	guardDoubledLibrary   = 2 * guardLibrarySize

	changedMangaRows = 1
	categoryRows     = 1
	deltaRowBound    = changedMangaRows + guardChaptersPerManga + categoryRows
)

func seedLibrary(t *testing.T, svc *service, mangaCount int) (*pb.Backup, int64) {
	t.Helper()
	lib := benchBackup(mangaCount, guardChaptersPerManga)
	seed := sync2(t, svc, "A", 0, true, lib)
	return lib, seed.Cursor
}

func oneChapterDelta(lib *pb.Backup) *pb.Backup {
	m := proto.Clone(lib.BackupManga[len(lib.BackupManga)/2]).(*pb.BackupManga)
	m.Chapters = m.Chapters[:1]
	m.Chapters[0].Read = !m.Chapters[0].Read
	m.Chapters[0].Version++
	return &pb.Backup{BackupManga: []*pb.BackupManga{m}}
}

func rowsReadByOneChapterDelta(t *testing.T, mangaCount int) (rows int, rec *recordingStore) {
	t.Helper()
	svc, _ := newTestService(t)
	lib, cursor := seedLibrary(t, svc, mangaCount)
	rec = recordStore(svc)

	sync2(t, svc, "A", cursor, false, oneChapterDelta(lib))

	return rec.rowsReturned(), rec
}

func TestScaling_AOneChapterDeltaReadsABoundedNumberOfRows(t *testing.T) {
	small, _ := rowsReadByOneChapterDelta(t, guardLibrarySize)
	large, _ := rowsReadByOneChapterDelta(t, guardDoubledLibrary)

	if small > deltaRowBound {
		t.Errorf("rows read on a %d-manga library = %d, want at most %d", guardLibrarySize, small, deltaRowBound)
	}
	if large != small {
		t.Errorf("rows read: %d on %d manga, %d on %d manga, want the same on both", small, guardLibrarySize, large, guardDoubledLibrary)
	}
}

func TestScaling_ADeltaNeverReadsEveryItem(t *testing.T) {
	_, rec := rowsReadByOneChapterDelta(t, guardLibrarySize)

	for _, call := range []string{"AllItems", "ItemsOfKind"} {
		if n := rec.callCount(call); n != 0 {
			t.Errorf("%s called %d times during a delta merge, want never", call, n)
		}
	}
}

func TestScaling_AnUnchangedFullSyncWritesNothing(t *testing.T) {
	svc, _ := newTestService(t)
	lib, cursor := seedLibrary(t, svc, guardLibrarySize)
	seqBefore := readRenderedState(t, svc).seq
	rec := recordStore(svc)

	sync2(t, svc, "A", cursor, true, lib)

	if n := rec.itemsApplied(); n != 0 {
		t.Errorf("items applied by an unchanged full sync = %d, want 0", n)
	}
	if got := readRenderedState(t, svc).seq; got != seqBefore {
		t.Errorf("seq after an unchanged full sync = %d, want it unchanged at %d", got, seqBefore)
	}
}

func importedV1Library(t *testing.T) (svc *service, lib *pb.Backup, etag string) {
	t.Helper()
	svc, _ = newTestService(t)
	lib = benchBackup(guardLibrarySize, guardChaptersPerManga)
	etag, err := svc.PutContent(context.Background(), "key1", domain.DeviceInfo{}, "", mustEncode(t, lib))
	if err != nil {
		t.Fatal(err)
	}
	svc.scheduleImport = func(string) {}
	return svc, lib, etag
}

func TestScaling_AOneChapterDeltaOnAnImportedV1KeyLoadsNoBlobBytes(t *testing.T) {
	svc, lib, _ := importedV1Library(t)
	cursor := readRenderedState(t, svc).seq
	rec := recordStore(svc)

	sync2(t, svc, "A", cursor, false, oneChapterDelta(lib))

	if got := rec.rawBytesReturned(); got != 0 {
		t.Errorf("raw upload bytes loaded by a one-chapter delta = %d, want 0", got)
	}
	if got := rec.renderBytesReturned(); got != 0 {
		t.Errorf("render bytes loaded by a one-chapter delta = %d, want 0", got)
	}
}

func TestScaling_AFirstSyncOnAnImportedV1KeyLoadsNoRawBytes(t *testing.T) {
	svc, _, _ := importedV1Library(t)
	rec := recordStore(svc)

	resp := sync2(t, svc, "B", 0, false, &pb.Backup{})

	if !resp.FullRequested {
		t.Error("full sync not requested for a key holding an imported v1 upload")
	}
	if got := rec.rawBytesReturned(); got != 0 {
		t.Errorf("raw upload bytes loaded by a first sync = %d, want 0", got)
	}
}

func TestScaling_AV1PutWithIfMatchLoadsNoBlobBytes(t *testing.T) {
	svc, lib, etag := importedV1Library(t)
	rec := recordStore(svc)

	_, err := svc.PutContent(context.Background(), "key1", domain.DeviceInfo{}, etag, mustEncode(t, lib))

	if err != nil {
		t.Fatal(err)
	}
	if got := rec.rawBytesReturned(); got != 0 {
		t.Errorf("raw upload bytes loaded by a v1 PUT with If-Match = %d, want 0", got)
	}
	if got := rec.renderBytesReturned(); got != 0 {
		t.Errorf("render bytes loaded by a v1 PUT with If-Match = %d, want 0", got)
	}
}

func TestScaling_AV1PutMatchingACurrentRenderLoadsNoBlobBytes(t *testing.T) {
	svc, lib, _ := importedV1Library(t)
	cursor := readRenderedState(t, svc).seq
	sync2(t, svc, "A", cursor, false, oneChapterDelta(lib))
	rendered, err := svc.Snapshot(context.Background(), "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	rec := recordStore(svc)

	_, err = svc.PutContent(context.Background(), "key1", domain.DeviceInfo{}, rendered.ETag, mustEncode(t, lib))

	if err != nil {
		t.Fatal(err)
	}
	if got := rec.rawBytesReturned(); got != 0 {
		t.Errorf("raw upload bytes loaded while checking If-Match against a render = %d, want 0", got)
	}
	if got := rec.renderBytesReturned(); got != 0 {
		t.Errorf("render bytes loaded while checking If-Match against a render = %d, want 0", got)
	}
}

func TestScaling_ASnapshotServedFromACurrentRenderLoadsTheRenderOnce(t *testing.T) {
	svc, lib, _ := importedV1Library(t)
	cursor := readRenderedState(t, svc).seq
	sync2(t, svc, "A", cursor, false, oneChapterDelta(lib))
	if _, err := svc.Snapshot(context.Background(), "key1", 0); err != nil {
		t.Fatal(err)
	}
	rec := recordStore(svc)

	served, err := svc.Snapshot(context.Background(), "key1", 0)

	if err != nil {
		t.Fatal(err)
	}
	if got, want := rec.renderBytesReturned(), len(served.Data); got != want {
		t.Errorf("render bytes loaded = %d, want the served %d once", got, want)
	}
	if got := rec.rawBytesReturned(); got != 0 {
		t.Errorf("raw upload bytes loaded while serving a render = %d, want 0", got)
	}
}
