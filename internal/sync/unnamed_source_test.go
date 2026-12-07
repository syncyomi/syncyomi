package sync

import (
	"context"
	"strconv"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/proto"
)

func storedSource(t *testing.T, svc *service, key string) *pb.BackupSource {
	t.Helper()
	var item *merge.Item
	err := svc.store.ReadTx(context.Background(), "key1", func(tx domain.SyncStoreReader) error {
		found, err := tx.GetItems(context.Background(), merge.KindSource, []string{key})
		item = found[key]
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if item == nil {
		return nil
	}
	source := &pb.BackupSource{}
	if err := proto.Unmarshal(item.Payload, source); err != nil {
		t.Fatal(err)
	}
	return source
}

func storeSource(t *testing.T, svc *service, source *pb.BackupSource) {
	t.Helper()
	ctx := context.Background()
	err := svc.store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		_, _, err := tx.Apply(ctx, &merge.Result{Writes: []*merge.Item{{
			Kind: merge.KindSource, Key: strconv.FormatInt(source.SourceId, 10), Payload: mustMarshal(t, source),
		}}}, "phone")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := storedSource(t, svc, strconv.FormatInt(source.SourceId, 10)); got == nil || got.Name != source.Name {
		t.Fatalf("seeded source = %v, want %v", got, source)
	}
}

func sourcesOf(sources ...*pb.BackupSource) *pb.Backup {
	return &pb.Backup{BackupSources: sources}
}

func sourceNames(b *pb.Backup) map[int64]string {
	names := map[int64]string{}
	for _, s := range b.BackupSources {
		names[s.SourceId] = s.Name
	}
	return names
}

func TestUnnamedSource_IsNotStoredWhenTheServerHoldsNone(t *testing.T) {
	svc, _ := newTestService(t)

	resp := sync2(t, svc, "phone", 0, true, sourcesOf(&pb.BackupSource{SourceId: 1}))

	if got := storedSource(t, svc, "1"); got != nil {
		t.Errorf("stored source = %v, want none", got)
	}
	if resp.Cursor != 0 {
		t.Errorf("cursor = %d, want 0: nothing was written", resp.Cursor)
	}
}

func TestUnnamedSource_NeverReplacesANamedOne(t *testing.T) {
	onePart := Part{Index: 0, Count: 1}
	tests := []struct {
		name   string
		upload func(cursor int64) MergeRequest
	}{
		{name: "in a delta sync", upload: func(cursor int64) MergeRequest { return MergeRequest{Cursor: cursor} }},
		{name: "in a full sync", upload: func(cursor int64) MergeRequest { return MergeRequest{Cursor: cursor, Full: true} }},
		{name: "in a sync in parts", upload: func(cursor int64) MergeRequest {
			return MergeRequest{Cursor: cursor, Full: true, Part: &onePart}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			seed := sync2(t, svc, "phone", 0, true, &pb.Backup{
				BackupManga:   []*pb.BackupManga{mangaOf(1, "/m", 1, true)},
				BackupSources: []*pb.BackupSource{{Name: "Real name", SourceId: 1}},
			})

			req := tc.upload(seed.Cursor)
			req.APIKey, req.Device = "key1", device("server")
			req.Backup = &pb.Backup{
				BackupManga:   []*pb.BackupManga{mangaOf(1, "/m", 1, true)},
				BackupSources: []*pb.BackupSource{{SourceId: 1}, {SourceId: 2}},
			}
			resp, err := svc.Merge(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}

			if got := storedSource(t, svc, "1"); got == nil || got.Name != "Real name" {
				t.Errorf("stored source 1 = %v, want it still named", got)
			}
			if got := storedSource(t, svc, "2"); got != nil {
				t.Errorf("stored source 2 = %v, want none", got)
			}
			if resp.Cursor != seed.Cursor {
				t.Errorf("cursor = %d, want it unmoved at %d", resp.Cursor, seed.Cursor)
			}
			if names := sourceNames(sync2(t, svc, "tablet", 0, true, &pb.Backup{}).Backup); names[1] != "Real name" {
				t.Errorf("a new device received sources %v, want source 1 named", names)
			}
		})
	}
}

func TestUnnamedSource_EchoingTheServersPlaceholderWritesNothing(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, library(nil, mangaOf(7, "/m", 1, true)))
	pulled := sync2(t, svc, "server", 0, true, &pb.Backup{})
	if names := sourceNames(pulled.Backup); len(names) != 1 || names[7] != "" {
		t.Fatalf("pulled sources = %v, want the unnamed placeholder for source 7", names)
	}

	echoed := sync2(t, svc, "server", pulled.Cursor, true, pulled.Backup)

	if echoed.Cursor != seed.Cursor || storedSource(t, svc, "7") != nil {
		t.Errorf("cursor %d to %d, stored source = %v, want nothing written", seed.Cursor, echoed.Cursor, storedSource(t, svc, "7"))
	}
}

func TestUnnamedSource_ANamedUploadStillWins(t *testing.T) {
	tests := []struct {
		name   string
		stored *pb.BackupSource
	}{
		{name: "over nothing"},
		{name: "over another name", stored: &pb.BackupSource{Name: "Old name", SourceId: 1}},
		{name: "over an unnamed source stored by an older server", stored: &pb.BackupSource{SourceId: 1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			if tc.stored != nil {
				storeSource(t, svc, tc.stored)
			}

			sync2(t, svc, "tablet", 0, true, sourcesOf(&pb.BackupSource{Name: "New name", SourceId: 1}))

			if got := storedSource(t, svc, "1"); got == nil || got.Name != "New name" {
				t.Errorf("stored source = %v, want it named New name", got)
			}
		})
	}
}

func TestUnnamedSource_IsCountedAsUploadedButNotAsAChange(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, sourcesOf(&pb.BackupSource{Name: "Real name", SourceId: 1}))
	report(t, svc, "phone", "SYNC_SUCCESS", "")

	sync2(t, svc, "server", seed.Cursor, false, sourcesOf(&pb.BackupSource{SourceId: 1}, &pb.BackupSource{Name: "Second", SourceId: 2}))

	got := finishedSync(t, svc, "server")
	if want := (domain.SyncChanges{OtherChanged: 1}); got.Changes != want || got.UploadedItems != 2 {
		t.Errorf("changes = %+v uploaded = %d, want %+v and 2 uploaded items", got.Changes, got.UploadedItems, want)
	}
}

func TestUnnamedSource_APartZeroBodyCarryingOneIsNotSentTheNamedCopyEveryTime(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, sourcesOf(&pb.BackupSource{Name: "Real name", SourceId: 1}))

	resp := syncPart(t, svc, "server", seed.Cursor, Part{Index: 0, Count: 1}, sourcesOf(&pb.BackupSource{SourceId: 1}))

	if resp.Changed || len(resp.Backup.BackupSources) != 0 {
		t.Errorf("changed = %v sources = %v, want an unchanged answer without sources", resp.Changed, resp.Backup.BackupSources)
	}
}
