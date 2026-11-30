package sync

import (
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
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
