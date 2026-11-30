package sync

import (
	"bytes"
	"context"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/database"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/logger"
)

func TestGetContent_PairsTheETagWithTheBytesOfTheRowItServes(t *testing.T) {
	svc, _, _ := importedV1Library(t)
	replacement := mustEncode(t, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/replaced", 1, true)}})
	fired := false
	recordStore(svc).rewriteRawBlob = func(raw *domain.RawBlob) {
		if fired {
			return
		}
		fired = true
		raw.Data, raw.ETag = replacement, "uuid=replaced"
	}

	snap, err := svc.GetContent(context.Background(), "key1")

	if err != nil {
		t.Fatal(err)
	}
	if !fired {
		t.Fatal("the raw blob was never read")
	}
	if !bytes.Equal(snap.Data, replacement) || snap.ETag != "uuid=replaced" {
		t.Errorf("served %d bytes with ETag %q, want the replacement's %d bytes with ETag uuid=replaced", len(snap.Data), snap.ETag, len(replacement))
	}
}

func TestPrepareImport_RecordsTheETagOfTheUploadItDecoded(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	ctx := context.Background()
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", mustEncode(t, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/first", 1, true)}})); err != nil {
		t.Fatal(err)
	}
	recordStore(svc).rewriteRawBlob = func(raw *domain.RawBlob) { raw.ETag = "uuid=second" }

	var prepared *preparedImport
	err := svc.store.ReadTx(ctx, "key1", func(tx domain.SyncStoreReader) error {
		var err error
		prepared, err = svc.prepareImport(ctx, tx)
		return err
	})

	if err != nil || prepared == nil {
		t.Fatalf("prepareImport = %v, %v", prepared, err)
	}
	if prepared.rawETag != "uuid=second" {
		t.Errorf("prepared ETag = %q, want the decoded row's uuid=second", prepared.rawETag)
	}
}

func TestSnapshot_DoesNotServeARenderThatMovedPastTheReadSnapshot(t *testing.T) {
	svc, lib, _ := importedV1Library(t)
	sync2(t, svc, "A", readRenderedState(t, svc).seq, false, oneChapterDelta(lib))
	if _, err := svc.Snapshot(context.Background(), "key1", 0); err != nil {
		t.Fatal(err)
	}
	fired := false
	recordStore(svc).rewriteRenderCache = func(rc *domain.RenderCache) {
		if fired {
			return
		}
		fired = true
		newer := *rc.RenderedSeq + 1
		rc.RenderedSeq, rc.ETag, rc.Data = &newer, "seq=999", []byte("a render of a newer seq")
	}

	snap, err := svc.Snapshot(context.Background(), "key1", 0)

	if err != nil {
		t.Fatal(err)
	}
	if !fired {
		t.Fatal("the render cache was never read")
	}
	if snap.ETag != etagFor(snap.Cursor) {
		t.Errorf("served ETag %q at cursor %d, want a render of the cursor it reports", snap.ETag, snap.Cursor)
	}
}

func TestPromoteLegacy_LeavesAPayloadThatWasRenderedAfterTheCheck(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	legacy, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/legacy", 1, true)}})
	if _, err := database.NewSyncRepo(logger.Mock(), db, 3).SetSyncData(ctx, "key1", legacy); err != nil {
		t.Fatal(err)
	}
	recordStore(svc).rewriteRenderCache = func(rc *domain.RenderCache) {
		rendered := int64(1)
		rc.RenderedSeq = &rendered
	}

	err := svc.store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error { return svc.promoteLegacy(ctx, tx) })

	if err != nil {
		t.Fatal(err)
	}
	if pending, _, _ := rawState(t, svc); pending {
		t.Error("a payload that is no longer unrendered was promoted to a pending v1 upload")
	}
}
