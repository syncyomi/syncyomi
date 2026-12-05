package sync

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/encoding/protowire"
)

const sourceCategoryKind = "source_category"

func clientItem(kind, key string, version, modifiedAt int64, payload string) *pb.BackupSyncItem {
	return &pb.BackupSyncItem{Kind: kind, Key: key, Version: version, ModifiedAt: modifiedAt, Payload: []byte(payload)}
}

func withItems(items ...*pb.BackupSyncItem) *pb.Backup {
	return &pb.Backup{Items: items}
}

func itemPayloads(b *pb.Backup) map[string]string {
	out := map[string]string{}
	for _, it := range b.Items {
		out[it.Kind+" "+it.Key] = string(it.Payload)
	}
	return out
}

func deleteClientItems(t *testing.T, svc *service, device string, tombstones ...merge.Tombstone) int {
	t.Helper()
	applied, err := svc.DeleteItems(context.Background(), "key1", domain.DeviceInfo{ID: device, Name: device}, tombstones)
	if err != nil {
		t.Fatal(err)
	}
	return applied
}

func storedItem(t *testing.T, svc *service, kind merge.Kind, key string) *merge.Item {
	t.Helper()
	var found *merge.Item
	err := svc.store.ReadTx(context.Background(), "key1", func(tx domain.SyncStoreReader) error {
		got, err := tx.GetItems(context.Background(), kind, []string{key})
		found = got[key]
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestItems_TwoDevicesKeepTheirOwnItemsAndReceiveTheOthers(t *testing.T) {
	svc, _ := newTestService(t)

	a := sync2(t, svc, "A", 0, true, withItems(clientItem(sourceCategoryKind, "uid:1", 1, 100, "from A")))
	b := sync2(t, svc, "B", 0, true, withItems(clientItem(sourceCategoryKind, "uid:2", 1, 100, "from B")))

	want := map[string]string{sourceCategoryKind + " uid:1": "from A", sourceCategoryKind + " uid:2": "from B"}
	if got := itemPayloads(b.Backup); !maps.Equal(got, want) {
		t.Errorf("B's full answer = %v, want %v", got, want)
	}

	a = sync2(t, svc, "A", a.Cursor, false, &pb.Backup{})
	if got := itemPayloads(a.Backup); !maps.Equal(got, map[string]string{sourceCategoryKind + " uid:2": "from B"}) {
		t.Errorf("A's delta = %v, want only B's item, not its own", got)
	}
	if !a.Changed {
		t.Error("A's delta carries B's item but reports Changed=false")
	}

	for name, resp := range map[string]*MergeResponse{
		"A again": sync2(t, svc, "A", a.Cursor, false, withItems(clientItem(sourceCategoryKind, "uid:1", 1, 100, "from A"))),
		"B":       sync2(t, svc, "B", b.Cursor, false, withItems(clientItem(sourceCategoryKind, "uid:2", 1, 100, "from B"))),
	} {
		if len(resp.Backup.Items) != 0 || resp.Changed {
			t.Errorf("%s: unchanged items must not ride the delta: items=%v changed=%v", name, resp.Backup.Items, resp.Changed)
		}
	}
}

func TestItems_ADeltaReturnsTheServerCopyThatBeatTheUpload(t *testing.T) {
	svc, _ := newTestService(t)
	a := sync2(t, svc, "A", 0, true, withItems(clientItem("note", "k", 1, 100, "v1")))
	b := sync2(t, svc, "B", 0, true, &pb.Backup{})
	sync2(t, svc, "A", a.Cursor, false, withItems(clientItem("note", "k", 2, 200, "v2")))
	cursorAfterBoth := sync2(t, svc, "C", 0, false, &pb.Backup{}).Cursor

	staleB := sync2(t, svc, "B", cursorAfterBoth, false, withItems(clientItem("note", "k", 1, 100, "v1")))
	if got := itemPayloads(staleB.Backup); !maps.Equal(got, map[string]string{"note k": "v2"}) {
		t.Errorf("answer to the stale upload = %v, want the server's v2", got)
	}
	if !staleB.Changed {
		t.Error("Changed=false although the server copy beat the upload")
	}
	_ = b
}

func TestItems_ADeletionReachesTheOtherDeviceAndOlderCopiesStayDeleted(t *testing.T) {
	svc, _ := newTestService(t)
	a := sync2(t, svc, "A", 0, true, withItems(clientItem("note", "k", 1, 100, "v1")))
	b := sync2(t, svc, "B", 0, true, withItems(clientItem("note", "k", 1, 100, "v1")))

	if applied := deleteClientItems(t, svc, "A", merge.Tombstone{Kind: "note", Key: "k"}); applied != 1 {
		t.Fatalf("applied = %d, want 1", applied)
	}

	b = sync2(t, svc, "B", b.Cursor, false, &pb.Backup{})
	if len(b.Backup.Items) != 0 {
		t.Errorf("a tombstone was rendered as a live item: %v", b.Backup.Items)
	}
	if got := deletionKeys(b.Backup); !slices.Equal(got, []string{"note k"}) {
		t.Errorf("B's deletions = %v, want [note k]", got)
	}
	if !b.Changed {
		t.Error("Changed=false although a deletion is pending for B")
	}

	stale := sync2(t, svc, "B", b.Cursor, false, withItems(clientItem("note", "k", 1, 100, "v1")))
	if len(stale.Backup.Items) != 0 || !slices.Equal(deletionKeys(stale.Backup), []string{"note k"}) {
		t.Errorf("an older copy was not answered with the tombstone: items=%v deletions=%v", stale.Backup.Items, deletionKeys(stale.Backup))
	}
	if it := storedItem(t, svc, "note", "k"); it == nil || !it.Deleted {
		t.Fatalf("an older re-upload resurrected the item: %+v", it)
	}

	newer := sync2(t, svc, "B", stale.Cursor, false, withItems(clientItem("note", "k", 2, 300, "v2")))
	if it := storedItem(t, svc, "note", "k"); it == nil || it.Deleted || string(it.Payload) != "v2" {
		t.Fatalf("a newer copy did not supersede the tombstone: %+v", it)
	}
	if len(newer.Backup.Items) != 0 || len(newer.Backup.Deletions) != 0 {
		t.Errorf("B's own newer copy came back: items=%v deletions=%v", newer.Backup.Items, newer.Backup.Deletions)
	}

	a = sync2(t, svc, "A", a.Cursor, false, &pb.Backup{})
	if got := itemPayloads(a.Backup); !maps.Equal(got, map[string]string{"note k": "v2"}) || len(a.Backup.Deletions) != 0 {
		t.Errorf("A's delta = items %v deletions %v, want the live v2 and no deletion", got, deletionKeys(a.Backup))
	}
}

func TestItems_ATombstoneDoesNotYieldToANewerTimestampAlone(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, withItems(clientItem("note", "k", 1, 100, "v1")))
	deleteClientItems(t, svc, "A", merge.Tombstone{Kind: "note", Key: "k"})

	sync2(t, svc, "B", 0, true, withItems(clientItem("note", "k", 1, 4_000_000_000, "later")))

	if it := storedItem(t, svc, "note", "k"); it == nil || !it.Deleted {
		t.Errorf("an equal version with a later modified_at resurrected the item: %+v", it)
	}
}

func TestItems_ADeletionWithAnActionTimeOlderThanTheItemIsNotApplied(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, withItems(clientItem("note", "k", 1, 2000, "v1")))

	if applied := deleteClientItems(t, svc, "B", merge.Tombstone{Kind: "note", Key: "k", At: 1000}); applied != 0 {
		t.Errorf("applied = %d, want 0 for a deletion older than the stored copy", applied)
	}
	if applied := deleteClientItems(t, svc, "B", merge.Tombstone{Kind: "note", Key: "k", At: 3000}); applied != 1 {
		t.Errorf("applied = %d, want 1 for a deletion newer than the stored copy", applied)
	}
}

func TestItems_FullAnswerAndSnapshotReturnEveryLiveItem(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, withItems(
		clientItem("note", "a", 1, 1, "pa"),
		clientItem("note", "gone", 1, 1, "x"),
		clientItem(sourceCategoryKind, "uid:1", 1, 1, "pc"),
	))
	deleteClientItems(t, svc, "A", merge.Tombstone{Kind: "note", Key: "gone"})
	want := map[string]string{"note a": "pa", sourceCategoryKind + " uid:1": "pc"}

	full := sync2(t, svc, "B", 0, true, &pb.Backup{})
	if got := itemPayloads(full.Backup); !maps.Equal(got, want) {
		t.Errorf("full answer = %v, want %v", got, want)
	}
	cursor0 := sync2(t, svc, "C", 0, false, &pb.Backup{})
	if got := itemPayloads(cursor0.Backup); !maps.Equal(got, want) {
		t.Errorf("cursor 0 answer = %v, want %v", got, want)
	}

	snap, err := svc.Snapshot(context.Background(), "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := backup.Decode(snap.Data, backup.NoLimit)
	if err != nil {
		t.Fatal(err)
	}
	if got := itemPayloads(decoded); !maps.Equal(got, want) {
		t.Errorf("snapshot = %v, want %v", got, want)
	}
}

func TestItems_UnknownTopLevelFieldsStayInExtraAndItemsDoNot(t *testing.T) {
	svc, _ := newTestService(t)
	unknown := []byte{0xc2, 0xb2, 0x04, 0x01, 0x41}
	b := withItems(clientItem("note", "k", 1, 1, "p"))
	b.ProtoReflect().SetUnknown(unknown)

	sync2(t, svc, "A", 0, true, b)

	extra := storedItem(t, svc, merge.KindExtra, merge.ExtraItemKey)
	if extra == nil || string(extra.Payload) != string(unknown) {
		t.Errorf("extra = %+v, want exactly the unknown field %x", extra, unknown)
	}
	if it := storedItem(t, svc, "note", "k"); it == nil || string(it.Payload) != "p" {
		t.Errorf("item = %+v", it)
	}
}

func mergeErr(svc *service, device string, b *pb.Backup) error {
	_, err := svc.Merge(context.Background(), MergeRequest{
		APIKey: "key1", Device: domain.DeviceInfo{ID: device, Name: device}, Full: true, Backup: b,
	})
	return err
}

func TestItems_AnInvalidItemFailsTheWholeRequestAndStoresNothing(t *testing.T) {
	cases := []struct {
		name string
		bad  *pb.BackupSyncItem
		want string
	}{
		{"built-in kind", clientItem("manga", "1|/m", 1, 1, "builtin"), `kind "manga" is built-in`},
		{"bad kind name", clientItem("Bad Kind", "k", 1, 1, "bad"), "invalid kind"},
		{"empty key", clientItem("note", "", 1, 1, "no key"), "the key is empty"},
		{"key over 1024 bytes", clientItem("note", strings.Repeat("k", 1025), 1, 1, "long"), "longer than 1024 bytes"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)

			err := mergeErr(svc, "A", withItems(clientItem("note", "ok", 1, 1, "p"), tc.bad))

			var invalid *backup.InvalidItemError
			if !errors.Is(err, ErrBadPayload) || !errors.As(err, &invalid) || !strings.Contains(invalid.Error(), tc.want) {
				t.Fatalf("err = %v, want a bad-payload error saying %q", err, tc.want)
			}
			if it := storedItem(t, svc, "note", "ok"); it != nil {
				t.Errorf("the valid sibling of a rejected request was stored: %+v", it)
			}
		})
	}
}

func clientKinds(n int) []*pb.BackupSyncItem {
	var items []*pb.BackupSyncItem
	for i := range n {
		items = append(items, clientItem(fmt.Sprintf("kind%03d", i), "k", 1, 1, "p"))
	}
	return items
}

func TestItems_AnUploadMayCarryAClientKeyOf1024BytesButNot1025(t *testing.T) {
	svc, _ := newTestService(t)

	if err := mergeErr(svc, "A", withItems(clientItem("note", strings.Repeat("k", 1024), 1, 1, "p"))); err != nil {
		t.Fatalf("1024 bytes: %v", err)
	}
	if err := mergeErr(svc, "A", withItems(clientItem("note", strings.Repeat("k", 1025), 1, 1, "p"))); !errors.Is(err, ErrBadPayload) {
		t.Fatalf("1025 bytes: err = %v, want a bad-payload error", err)
	}
}

func droppedItemWarnings(t *testing.T, logs *logCapture) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, entry := range logs.entries(t) {
		if _, ok := entry["dropped_items"]; ok {
			out = append(out, entry)
		}
	}
	return out
}

func mixedInvalidItems() *pb.Backup {
	return withItems(
		clientItem("note", "ok", 1, 1, "p"),
		clientItem("Bad Kind", "secret-key", 1, 1, "secret-payload"),
		clientItem("manga", "1|/m", 1, 1, "builtin"),
		clientItem("note", "", 1, 1, "no key"),
	)
}

func assertOnlyValidItemsKept(t *testing.T, svc *service, logs *logCapture) {
	t.Helper()
	if it := storedItem(t, svc, "note", "ok"); it == nil || string(it.Payload) != "p" {
		t.Errorf("the valid item was not kept: %+v", it)
	}
	for _, bad := range []struct {
		kind merge.Kind
		key  string
	}{{"Bad Kind", "secret-key"}, {merge.KindManga, "1|/m"}} {
		if it := storedItem(t, svc, bad.kind, bad.key); it != nil {
			t.Errorf("an invalid item was stored: %+v", it)
		}
	}
	warned := droppedItemWarnings(t, logs)
	if len(warned) != 1 || warned[0]["dropped_items"] != float64(3) {
		t.Fatalf("warnings = %v, want one carrying dropped_items=3", warned)
	}
	if raw := logs.raw(); strings.Contains(raw, "secret") || strings.Contains(raw, "Bad Kind") {
		t.Errorf("the warning leaks item content: %s", raw)
	}
}

func TestItems_AV1UploadWithInvalidItemsImportsTheValidOnesAndWarnsOnce(t *testing.T) {
	svc, _ := newTestService(t)
	logs := captureLogs(svc)
	blob, err := backup.Encode(mixedInvalidItems())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.PutContent(context.Background(), "key1", domain.DeviceInfo{Name: "Old phone"}, "", blob); err != nil {
		t.Fatal(err)
	}

	assertOnlyValidItemsKept(t, svc, logs)
}

func TestItems_RestoringAHistoryEntryWithInvalidItemsRestoresTheValidOnes(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	blob, err := backup.Encode(mixedInvalidItems())
	if err != nil {
		t.Fatal(err)
	}
	etag, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{Name: "Old phone"}, "", blob)
	if err != nil {
		t.Fatal(err)
	}
	history, err := svc.ListHistory(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	var id int
	for _, h := range history {
		if h.ETag == etag {
			id = h.ID
		}
	}
	sync2(t, svc, "N", 0, true, withItems(clientItem("other", "k", 1, 1, "x")))
	logs := captureLogs(svc)

	if _, err := svc.RestoreHistory(ctx, "key1", id); err != nil {
		t.Fatal(err)
	}

	assertOnlyValidItemsKept(t, svc, logs)
	if it := storedItem(t, svc, "other", "k"); it != nil {
		t.Errorf("the restore kept a row that was not in the restored entry: %+v", it)
	}
}

func TestItems_AV2UploadWithAnInvalidItemStillFailsInsteadOfDroppingIt(t *testing.T) {
	svc, _ := newTestService(t)

	err := mergeErr(svc, "A", mixedInvalidItems())

	if !errors.Is(err, ErrBadPayload) {
		t.Errorf("err = %v, want a bad-payload error", err)
	}
}

func TestItems_AnAccountWith100KindsSyncsToAThirdDeviceInEveryMode(t *testing.T) {
	svc, _ := newTestService(t)
	all := clientKinds(100)
	sync2(t, svc, "A", 0, true, withItems(all[:50]...))
	sync2(t, svc, "B", 0, true, withItems(all[50:]...))
	want := map[string]string{}
	for _, it := range all {
		want[it.Kind+" "+it.Key] = string(it.Payload)
	}

	full := sync2(t, svc, "C", 0, true, &pb.Backup{})
	if got := itemPayloads(full.Backup); !maps.Equal(got, want) {
		t.Fatalf("C's full answer holds %d items, want 100", len(got))
	}
	again := sync2(t, svc, "C", full.Cursor, true, withItems(all...))
	if got := itemPayloads(again.Backup); !maps.Equal(got, want) {
		t.Errorf("C's re-upload in a full sync answered %d items, want 100", len(got))
	}
	delta := sync2(t, svc, "C", again.Cursor, false, withItems(all...))
	if len(delta.Backup.Items) != 0 || delta.Changed {
		t.Errorf("C's delta after converging = %d items changed=%v, want nothing", len(delta.Backup.Items), delta.Changed)
	}

	const count = 2
	lib := partLibrary()
	partSvc, cursor := seededByParts(t, lib, count)
	sync2(t, partSvc, "A", cursor, false, withItems(all[:50]...))
	sync2(t, partSvc, "B", cursor, false, withItems(all[50:]...))
	part := Part{Index: 0, Count: count}
	body := bodyForPart(lib, part)
	body.Items = all
	answer := syncPart(t, partSvc, "C", 0, part, body)
	if len(answer.Backup.Items) != 0 {
		t.Errorf("part 0 of C returned %d items it had just uploaded", len(answer.Backup.Items))
	}
	if it := storedItem(t, partSvc, "kind099", "k"); it == nil {
		t.Error("part 0 did not merge the 100 kinds")
	}
}

func storeLookups(rec *recordingStore) int {
	n := 0
	for _, name := range []string{"GetItems", "ItemsByKeys", "CountOfKind", "ItemsOfKind"} {
		n += rec.callCount(name)
	}
	return n
}

func TestItems_StoreLookupsDoNotGrowWithTheNumberOfKinds(t *testing.T) {
	const bound = 8
	lookupsFor := func(kinds int, request func(svc *service)) int {
		svc, _ := newTestService(t)
		sync2(t, svc, "A", 0, true, withItems(clientKinds(kinds)...))
		rec := recordStore(svc)
		request(svc)
		return storeLookups(rec)
	}
	tests := []struct {
		name    string
		request func(kinds int) func(svc *service)
	}{
		{"a merge upload", func(kinds int) func(svc *service) {
			return func(svc *service) {
				newer := clientKinds(kinds)
				for _, it := range newer {
					it.Version = 2
				}
				sync2(t, svc, "B", currentSeq(t, svc), false, withItems(newer...))
			}
		}},
		{"a deletions request", func(kinds int) func(svc *service) {
			return func(svc *service) {
				var tombstones []merge.Tombstone
				for _, it := range clientKinds(kinds) {
					tombstones = append(tombstones, merge.Tombstone{Kind: merge.Kind(it.Kind), Key: it.Key})
				}
				if applied := deleteClientItems(t, svc, "B", tombstones...); applied != kinds {
					t.Errorf("applied = %d, want %d", applied, kinds)
				}
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			few := lookupsFor(10, tt.request(10))
			many := lookupsFor(2000, tt.request(2000))

			if many != few || many > bound {
				t.Errorf("store lookups: %d for 10 kinds, %d for 2000 kinds, want the same number and at most %d", few, many, bound)
			}
		})
	}
}

func TestItems_TheStoreViewFindsTheSameRowsAsPerKindLookups(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, &pb.Backup{
		BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true, chapterOf("/c1", 1, false))},
		Items: []*pb.BackupSyncItem{
			clientItem("note", "a", 1, 1, "pa"), clientItem("note", "gone", 1, 1, "x"), clientItem("other", "a", 2, 2, "po"),
		},
	})
	deleteClientItems(t, svc, "A", merge.Tombstone{Kind: "note", Key: "gone"})
	upload := &pb.Backup{
		BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true, chapterOf("/c1", 1, false)), mangaOf(1, "/new", 1, true)},
		Items:       []*pb.BackupSyncItem{clientItem("note", "a", 1, 1, "pa"), clientItem("note", "absent", 1, 1, "n"), clientItem("other", "a", 1, 1, "po")},
	}
	items, err := splitBackup(upload)
	if err != nil {
		t.Fatal(err)
	}
	tombstones := []merge.Tombstone{{Kind: "note", Key: "gone"}, {Kind: "unknown", Key: "k"}, {Kind: merge.KindChapter, Key: backup.ChapterKey(backup.MangaKey(1, "/m"), "/c1")}}

	err = svc.store.ReadTx(context.Background(), "key1", func(tx domain.SyncStoreReader) error {
		view, err := loadStoreView(context.Background(), tx, items, tombstones)
		if err != nil {
			return err
		}
		var asked []struct {
			kind merge.Kind
			key  string
		}
		for _, it := range items {
			asked = append(asked, struct {
				kind merge.Kind
				key  string
			}{it.Kind, it.Key})
		}
		for _, tb := range tombstones {
			asked = append(asked, struct {
				kind merge.Kind
				key  string
			}{tb.Kind, tb.Key})
		}
		for _, a := range asked {
			if a.kind == merge.KindCategory {
				continue
			}
			stored, err := tx.GetItems(context.Background(), a.kind, []string{a.key})
			if err != nil {
				return err
			}
			if got, want := view.Get(a.kind, a.key), stored[a.key]; !reflect.DeepEqual(got, want) {
				t.Errorf("view of %s %q = %+v, want %+v", a.kind, a.key, got, want)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestItems_AWrongWireTypeOnTheItemsFieldIsNotHandedToOtherDevices(t *testing.T) {
	svc, _ := newTestService(t)
	b := withItems(clientItem("note", "k", 1, 1, "p"))
	b.ProtoReflect().SetUnknown(protowire.AppendVarint(protowire.AppendTag(nil, 11001, protowire.VarintType), 5))
	sync2(t, svc, "A", 0, true, b)

	answer := sync2(t, svc, "B", 0, true, &pb.Backup{})

	if got := answer.Backup.ProtoReflect().GetUnknown(); len(got) != 0 {
		t.Errorf("B received raw unknown fields %x", got)
	}
	if got := itemPayloads(answer.Backup); !maps.Equal(got, map[string]string{"note k": "p"}) {
		t.Errorf("B's items = %v", got)
	}
	if extra := storedItem(t, svc, merge.KindExtra, merge.ExtraItemKey); extra != nil {
		t.Errorf("the misplaced field was stored as extra: %x", extra.Payload)
	}
}

func TestItems_ADivergedCopyAtTheSameVersionAndTimeIsReplacedByTheStoredCopy(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, withItems(clientItem("note", "k", 1, 100, "from A")))
	head := currentSeq(t, svc)

	b := sync2(t, svc, "B", head, false, withItems(clientItem("note", "k", 1, 100, "from B")))

	if got := itemPayloads(b.Backup); !maps.Equal(got, map[string]string{"note k": "from A"}) || !b.Changed {
		t.Errorf("B's answer = %v changed=%v, want A's stored copy", got, b.Changed)
	}
	if it := storedItem(t, svc, "note", "k"); it == nil || string(it.Payload) != "from A" {
		t.Errorf("stored = %+v, want A's copy kept", it)
	}

	converged := sync2(t, svc, "B", b.Cursor, false, withItems(clientItem("note", "k", 1, 100, "from A")))
	if len(converged.Backup.Items) != 0 || converged.Changed {
		t.Errorf("after converging B's answer = %v changed=%v, want nothing", converged.Backup.Items, converged.Changed)
	}
	a := sync2(t, svc, "A", head, false, withItems(clientItem("note", "k", 1, 100, "from A")))
	if len(a.Backup.Items) != 0 || a.Changed {
		t.Errorf("A's answer = %v changed=%v, want nothing", a.Backup.Items, a.Changed)
	}
}

func TestItems_ATiedItemWithTheSamePayloadReturnsNothing(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, withItems(clientItem("note", "k", 1, 100, "same")))
	head := currentSeq(t, svc)

	b := sync2(t, svc, "B", head, false, withItems(clientItem("note", "k", 1, 100, "same")))

	if len(b.Backup.Items) != 0 || b.Changed {
		t.Errorf("B's answer = %v changed=%v, want nothing", b.Backup.Items, b.Changed)
	}
}

func TestItems_ATombstoneThatBeatAnUploadedItemIsAnsweredInFullSyncsToo(t *testing.T) {
	for _, full := range []bool{true, false} {
		t.Run(fmt.Sprintf("full=%v", full), func(t *testing.T) {
			svc, _ := newTestService(t)
			sync2(t, svc, "A", 0, true, withItems(clientItem("note", "k", 1, 100, "v1")))
			deleteClientItems(t, svc, "A", merge.Tombstone{Kind: "note", Key: "k"})

			b := sync2(t, svc, "B", 0, full, withItems(clientItem("note", "k", 1, 100, "v1")))

			if len(b.Backup.Items) != 0 || !slices.Equal(deletionKeys(b.Backup), []string{"note k"}) {
				t.Errorf("answer: items=%v deletions=%v, want only the note k tombstone", b.Backup.Items, deletionKeys(b.Backup))
			}
			later := sync2(t, svc, "B", b.Cursor, false, &pb.Backup{})
			if len(later.Backup.Deletions) != 0 {
				t.Errorf("a later delta repeats the deletion: %v", deletionKeys(later.Backup))
			}
		})
	}
}

func TestItems_AFullAnswerOmitsTombstonesTheUploadDidNotContradict(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, withItems(clientItem("note", "k", 1, 100, "v1"), clientItem("note", "live", 1, 1, "p")))
	deleteClientItems(t, svc, "A", merge.Tombstone{Kind: "note", Key: "k"})

	b := sync2(t, svc, "B", 0, true, withItems(clientItem("note", "live", 1, 1, "p")))

	if len(b.Backup.Deletions) != 0 {
		t.Errorf("deletions = %v, want none", deletionKeys(b.Backup))
	}
}

func TestItems_ATombstoneThatBeatAnUploadedItemIsListedByThePartThatUploadedIt(t *testing.T) {
	const count = 2
	lib := partLibrary()
	svc, cursor := seededByParts(t, lib, count)
	sync2(t, svc, "A", cursor, false, withItems(clientItem("note", "k", 1, 1, "p")))
	deleteClientItems(t, svc, "C", merge.Tombstone{Kind: "note", Key: "k"})
	cursor = currentSeq(t, svc)

	part := Part{Index: 1, Count: count}
	body := bodyForPart(lib, part)
	body.Items = []*pb.BackupSyncItem{clientItem("note", "k", 1, 1, "p")}
	answer := syncPart(t, svc, "B", cursor, part, body)

	if len(answer.Backup.Items) != 0 || !slices.Equal(deletionKeys(answer.Backup), []string{"note k"}) {
		t.Errorf("part 1 answer: items=%v deletions=%v, want the note k tombstone", answer.Backup.Items, deletionKeys(answer.Backup))
	}
}

func TestItems_ABuiltInTombstoneThatBeatAnUploadedMangaIsAnsweredInFullSyncsToo(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	deleteClientItems(t, svc, "A", merge.Tombstone{Kind: merge.KindManga, Key: backup.MangaKey(1, "/m")})

	b := sync2(t, svc, "B", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})

	if len(b.Backup.BackupManga) != 0 || !slices.Equal(deletionKeys(b.Backup), []string{"manga " + backup.MangaKey(1, "/m")}) {
		t.Errorf("answer: manga=%v deletions=%v, want the tombstone", b.Backup.BackupManga, deletionKeys(b.Backup))
	}
}

func TestItems_AnyPartMergesItemsAndPartZeroReturnsTheOnesTheBodyLacks(t *testing.T) {
	const count = 2
	lib := partLibrary()
	svc, cursor := seededByParts(t, lib, count)
	sync2(t, svc, "A", cursor, false, withItems(clientItem("note", "a", 1, 1, "pa"), clientItem("note", "b", 1, 1, "pb")))

	var returned [count]map[string]string
	for index := 0; index < count; index++ {
		part := Part{Index: index, Count: count}
		body := bodyForPart(lib, part)
		if index == 1 {
			body.Items = []*pb.BackupSyncItem{clientItem("note", "c", 1, 1, "pc")}
		}
		returned[index] = itemPayloads(syncPart(t, svc, "B", cursor, part, body).Backup)
	}

	if want := map[string]string{"note a": "pa", "note b": "pb"}; !maps.Equal(returned[0], want) {
		t.Errorf("part 0 returned %v, want %v", returned[0], want)
	}
	if len(returned[1]) != 0 {
		t.Errorf("part 1 returned %v, want no items", returned[1])
	}
	if it := storedItem(t, svc, "note", "c"); it == nil || string(it.Payload) != "pc" {
		t.Errorf("an item sent in part 1 was not merged: %+v", it)
	}
}

func TestItems_APartBodyThatHoldsTheItemsGetsThemBackOnlyWhenTheServerCopyWon(t *testing.T) {
	const count = 2
	lib := partLibrary()
	svc, cursor := seededByParts(t, lib, count)
	sync2(t, svc, "A", cursor, false, withItems(clientItem("note", "a", 2, 2, "new"), clientItem("note", "b", 1, 1, "pb")))

	part := Part{Index: 0, Count: count}
	body := bodyForPart(lib, part)
	body.Items = []*pb.BackupSyncItem{clientItem("note", "a", 1, 1, "old"), clientItem("note", "b", 1, 1, "pb")}
	got := itemPayloads(syncPart(t, svc, "B", cursor, part, body).Backup)

	if want := map[string]string{"note a": "new"}; !maps.Equal(got, want) {
		t.Errorf("part 0 returned %v, want %v", got, want)
	}
}

func TestItems_AnotherDevicesDeletionIsListedInPartZeroOnly(t *testing.T) {
	const count = 2
	lib := partLibrary()
	items := []*pb.BackupSyncItem{clientItem("note", "a", 1, 1, "pa"), clientItem("note", "b", 1, 1, "pb")}
	svc, cursor := seededByParts(t, lib, count)
	sync2(t, svc, "A", cursor, false, withItems(items...))
	cursor = currentSeq(t, svc)
	deleteClientItems(t, svc, "C", merge.Tombstone{Kind: "note", Key: "a"})

	var deleted [count][]string
	for index := 0; index < count; index++ {
		part := Part{Index: index, Count: count}
		body := bodyForPart(lib, part)
		if index == 0 {
			body.Items = items
		}
		resp := syncPart(t, svc, "B", cursor, part, body)
		deleted[index] = deletionKeys(resp.Backup)
		if len(resp.Backup.Items) != 0 {
			t.Errorf("part %d returned live items %v", index, resp.Backup.Items)
		}
	}

	if !slices.Contains(deleted[0], "note a") {
		t.Errorf("part 0 deletions = %v, want note a", deleted[0])
	}
	if slices.Contains(deleted[1], "note a") {
		t.Errorf("part 1 deletions = %v, want no client item", deleted[1])
	}
	if it := storedItem(t, svc, "note", "a"); it == nil || !it.Deleted {
		t.Errorf("B's unchanged upload resurrected the item: %+v", it)
	}
}

func TestItems_V1UploadsAndHistoryRestoreKeepClientItems(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	blob, err := backup.Encode(withItems(clientItem(sourceCategoryKind, "uid:1", 2, 100, "payload")))
	if err != nil {
		t.Fatal(err)
	}
	etag, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{Name: "Old phone"}, "", blob)
	if err != nil {
		t.Fatal(err)
	}

	snap, err := svc.Snapshot(ctx, "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := backup.Decode(snap.Data, backup.NoLimit)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{sourceCategoryKind + " uid:1": "payload"}
	if got := itemPayloads(rendered); !maps.Equal(got, want) {
		t.Errorf("rendered v1 upload = %v, want %v", got, want)
	}
	if len(rendered.ProtoReflect().GetUnknown()) != 0 {
		t.Errorf("client items captured as unknown fields: %x", rendered.ProtoReflect().GetUnknown())
	}

	sync2(t, svc, "N", 0, true, withItems(clientItem(sourceCategoryKind, "uid:2", 1, 1, "other")))
	history, err := svc.ListHistory(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	var restoreID int
	for _, h := range history {
		if h.ETag == etag {
			restoreID = h.ID
		}
	}
	if restoreID == 0 {
		t.Fatalf("v1 upload not in history: %v", history)
	}
	if _, err := svc.RestoreHistory(ctx, "key1", restoreID); err != nil {
		t.Fatal(err)
	}
	restored := sync2(t, svc, "M", 0, true, &pb.Backup{})
	if got := itemPayloads(restored.Backup); !maps.Equal(got, want) {
		t.Errorf("after restore = %v, want %v", got, want)
	}
}

func TestItems_AnotherDevicesDeletionOfAnItemTheBodyLacksIsListedInPartZero(t *testing.T) {
	const count = 2
	lib := partLibrary()
	svc, cursor := seededByParts(t, lib, count)
	sync2(t, svc, "A", cursor, false, withItems(clientItem("note", "a", 1, 1, "pa")))
	cursor = currentSeq(t, svc)
	deleteClientItems(t, svc, "C", merge.Tombstone{Kind: "note", Key: "a"})

	var deleted [count][]string
	for index := 0; index < count; index++ {
		part := Part{Index: index, Count: count}
		deleted[index] = deletionKeys(syncPart(t, svc, "B", cursor, part, bodyForPart(lib, part)).Backup)
	}

	if !slices.Equal(deleted[0], []string{"note a"}) || len(deleted[1]) != 0 {
		t.Errorf("deletions per part = %v, want note a in part 0 only", deleted)
	}
}
