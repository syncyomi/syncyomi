package sync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/database"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/logger"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/proto"
)

type fakeNotifier struct{}

func (fakeNotifier) Find(context.Context, domain.NotificationQueryParams) ([]domain.Notification, int, error) {
	return nil, 0, nil
}
func (fakeNotifier) FindByID(context.Context, int) (*domain.Notification, error) { return nil, nil }
func (fakeNotifier) Store(context.Context, domain.Notification) (*domain.Notification, error) {
	return nil, nil
}
func (fakeNotifier) Update(context.Context, domain.Notification) (*domain.Notification, error) {
	return nil, nil
}
func (fakeNotifier) Delete(context.Context, int) error                         { return nil }
func (fakeNotifier) Send(domain.NotificationEvent, domain.NotificationPayload) {}
func (fakeNotifier) Test(context.Context, domain.Notification) error           { return nil }

func newTestService(t testing.TB) (*service, *database.DB) {
	t.Helper()
	return newTestServiceWithStore(t, nil)
}

// newTestServiceWithStore is newTestService with a wrapper in front of the item store, so a
// test can observe what the service asks of it without replacing it.
func newTestServiceWithStore(t testing.TB, wrap func(domain.SyncStore) domain.SyncStore) (*service, *database.DB) {
	t.Helper()
	dir := t.TempDir()
	log := logger.Mock()
	db, err := database.NewDB(&domain.Config{DatabaseType: "sqlite", ConfigPath: dir}, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Open(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	apiRepo := database.NewAPIRepo(log, db)
	if err := apiRepo.Store(context.Background(), &domain.APIKey{Name: "t", Key: "key1", Scopes: []string{}}); err != nil {
		t.Fatal(err)
	}
	var store domain.SyncStore = database.NewSyncStore(log, db, 3)
	if wrap != nil {
		store = wrap(store)
	}
	svc := NewService(log, database.NewSyncRepo(log, db, 3), store, fakeNotifier{}, apiRepo).(*service)
	svc.scheduleImport = func(apiKey string) {
		if _, err := svc.ImportPending(context.Background(), apiKey); err != nil {
			t.Errorf("inline import: %v", err)
		}
	}
	return svc, db
}

func mangaOf(source int64, url string, version int64, favorite bool, chapters ...*pb.BackupChapter) *pb.BackupManga {
	m := &pb.BackupManga{Source: source, Url: url, Title: url, Version: version, Chapters: chapters}
	backup.SetFavorite(m, favorite)
	return m
}

func chapterOf(url string, version int64, read bool) *pb.BackupChapter {
	return &pb.BackupChapter{Url: url, Name: url, Version: version, Read: read}
}

func sync2(t *testing.T, svc *service, device string, cursor int64, full bool, b *pb.Backup, deleted ...int64) *MergeResponse {
	t.Helper()
	resp, err := svc.Merge(context.Background(), MergeRequest{
		APIKey: "key1", Device: domain.DeviceInfo{ID: device, Name: device}, Cursor: cursor, Full: full, Backup: b, DeletedCategories: deleted,
	})
	if err != nil {
		t.Fatalf("%s merge: %v", device, err)
	}
	return resp
}

func urls(b *pb.Backup) map[string]*pb.BackupManga {
	out := map[string]*pb.BackupManga{}
	for _, m := range b.BackupManga {
		out[m.Url] = m
	}
	return out
}

// The bug from jobobby04/TachiyomiSY#1635: B syncs between A adding M and A uploading it.
func TestMerge_TwoDeviceRace(t *testing.T) {
	svc, _ := newTestService(t)

	a := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/old", 1, true)}})
	b := sync2(t, svc, "B", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/old", 1, true)}})
	if len(b.Backup.BackupManga) != 1 {
		t.Fatalf("B initial = %v", b.Backup.BackupManga)
	}

	// A adds M (locally at T1, uploads after B's sync)
	a = sync2(t, svc, "A", a.Cursor, false, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	if a.Changed {
		t.Errorf("A upload of its own manga reported changed=%v", a.Changed)
	}

	// B syncs with a delta that does not mention M: M must come back, not be dropped
	b = sync2(t, svc, "B", b.Cursor, false, &pb.Backup{})
	if !b.Changed || urls(b.Backup)["/m"] == nil {
		t.Fatalf("B did not receive M: changed=%v manga=%v", b.Changed, b.Backup.BackupManga)
	}
	// B syncs again: nothing new
	b = sync2(t, svc, "B", b.Cursor, false, &pb.Backup{})
	if b.Changed {
		t.Errorf("B second delta changed=%v", b.Changed)
	}

	// A syncs again with a full snapshot still containing M: no-op, M stays
	a = sync2(t, svc, "A", a.Cursor, false, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/old", 1, true), mangaOf(1, "/m", 1, true)}})
	if a.Changed {
		t.Errorf("A resync changed=%v", a.Changed)
	}
	snap, err := svc.Snapshot(context.Background(), "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	full, _ := backup.Decode(snap.Data)
	if len(full.BackupManga) != 2 {
		t.Errorf("store has %d manga, want 2", len(full.BackupManga))
	}
}

func TestMerge_SameCategoryNameDifferentUIDs(t *testing.T) {
	svc, _ := newTestService(t)

	catsA := []*pb.BackupCategory{{Name: "Reading", Order: 0, Uid: 10, Version: 1, LastModifiedAt: 100}}
	mA := mangaOf(1, "/m", 1, true)
	mA.Categories = []int64{0}
	sync2(t, svc, "A", 0, true, &pb.Backup{BackupCategories: catsA, BackupManga: []*pb.BackupManga{mA}})

	catsB := []*pb.BackupCategory{{Name: "Reading", Order: 0, Uid: 20, Version: 1, LastModifiedAt: 200}}
	mB := mangaOf(1, "/m", 1, true)
	mB.Categories = []int64{0}
	b := sync2(t, svc, "B", 0, true, &pb.Backup{BackupCategories: catsB, BackupManga: []*pb.BackupManga{mB}})

	m := urls(b.Backup)["/m"]
	if m == nil {
		t.Fatalf("B has no manga /m")
	}
	if len(m.Categories) != 1 {
		t.Fatalf("B manga lost its categories: categories=%v, all cats=%v", m.Categories, b.Backup.BackupCategories)
	}

	a := sync2(t, svc, "A", 0, true, &pb.Backup{})
	m = urls(a.Backup)["/m"]
	if m == nil || len(m.Categories) != 1 {
		t.Fatalf("A manga lost its categories on follow-up sync: categories=%v", m.Categories)
	}
}

func TestMerge_ReadStateAndUnfavoriteFlow(t *testing.T) {
	svc, _ := newTestService(t)

	a := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true, chapterOf("/c1", 1, false), chapterOf("/c2", 1, false))}})
	b := sync2(t, svc, "B", 0, true, &pb.Backup{})
	if urls(b.Backup)["/m"] == nil || len(urls(b.Backup)["/m"].Chapters) != 2 {
		t.Fatalf("B full sync = %v", b.Backup.BackupManga)
	}

	// B reads c1 (chapter version bump) and sends only that chapter
	b = sync2(t, svc, "B", b.Cursor, false, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true, chapterOf("/c1", 2, true))}})
	if b.Changed {
		t.Errorf("B own read reported changed")
	}

	// A's delta: gets /m with its complete chapter list, c1 now read
	a = sync2(t, svc, "A", a.Cursor, false, &pb.Backup{})
	m := urls(a.Backup)["/m"]
	if !a.Changed || m == nil || len(m.Chapters) != 2 {
		t.Fatalf("A delta = changed=%v %v", a.Changed, a.Backup.BackupManga)
	}
	read := map[string]bool{}
	for _, ch := range m.Chapters {
		read[ch.Url] = ch.Read
	}
	if !read["/c1"] || read["/c2"] {
		t.Errorf("chapter read state = %v", read)
	}

	// A unfavorites (manga version bump), B receives favorite=false
	a = sync2(t, svc, "A", a.Cursor, false, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 2, false)}})
	b = sync2(t, svc, "B", b.Cursor, false, &pb.Backup{})
	m = urls(b.Backup)["/m"]
	if !b.Changed || m == nil || backup.IsFavorite(m) {
		t.Fatalf("B did not receive unfavorite: %v", b.Backup.BackupManga)
	}

	// B's stale copy (version 1, favorite) loses and B gets the server copy back
	b = sync2(t, svc, "B", b.Cursor, false, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	m = urls(b.Backup)["/m"]
	if !b.Changed || m == nil || m.Version != 2 {
		t.Fatalf("stale resend: changed=%v %v", b.Changed, b.Backup.BackupManga)
	}
}

func TestMerge_HistoryReachesOtherDeviceWithoutMangaBump(t *testing.T) {
	svc, _ := newTestService(t)
	seed := mangaOf(1, "/m", 5, true, chapterOf("/c1", 2, false))
	seed.LastModifiedAt = 100
	a := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{seed}})
	b := sync2(t, svc, "B", 0, true, &pb.Backup{})

	read := mangaOf(1, "/m", 5, true, chapterOf("/c1", 3, true))
	read.LastModifiedAt = 100
	read.History = []*pb.BackupHistory{{Url: "/c1", LastRead: 1_700_000_000_000, ReadDuration: 60}}
	sync2(t, svc, "A", a.Cursor, false, &pb.Backup{BackupManga: []*pb.BackupManga{read}})
	b = sync2(t, svc, "B", b.Cursor, false, &pb.Backup{})

	m := urls(b.Backup)["/m"]
	if !b.Changed || m == nil {
		t.Fatalf("B delta = changed=%v %v", b.Changed, b.Backup.BackupManga)
	}
	if len(m.History) != 1 || m.History[0].LastRead != 1_700_000_000_000 {
		t.Errorf("B history = %v, want the entry A recorded", m.History)
	}
}

func TestMerge_HistoryOnlyChangeIsDelivered(t *testing.T) {
	svc, _ := newTestService(t)
	first := mangaOf(1, "/m", 5, true, chapterOf("/c1", 3, true))
	first.History = []*pb.BackupHistory{{Url: "/c1", LastRead: 100}}
	a := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{first}})
	b := sync2(t, svc, "B", 0, true, &pb.Backup{})

	reread := mangaOf(1, "/m", 5, true)
	reread.History = []*pb.BackupHistory{{Url: "/c1", LastRead: 200}}
	sync2(t, svc, "A", a.Cursor, false, &pb.Backup{BackupManga: []*pb.BackupManga{reread}})
	b = sync2(t, svc, "B", b.Cursor, false, &pb.Backup{})

	m := urls(b.Backup)["/m"]
	if m == nil || len(m.Chapters) != 1 || len(m.History) != 1 || m.History[0].LastRead != 200 {
		t.Fatalf("B delta = %v, want /m with its chapter and the newer history", b.Backup.BackupManga)
	}
}

func TestMerge_CategoryDeleteAndRefs(t *testing.T) {
	svc, _ := newTestService(t)

	cats := []*pb.BackupCategory{{Name: "Reading", Order: 0, Uid: 10, Version: 1}, {Name: "Done", Order: 1, Uid: 20, Version: 1}}
	m := mangaOf(1, "/m", 1, true)
	m.Categories = []int64{1} // Done, by order
	a := sync2(t, svc, "A", 0, true, &pb.Backup{BackupCategories: cats, BackupManga: []*pb.BackupManga{m}})

	// B has the categories in another order: membership must follow the category, not the number
	bcats := []*pb.BackupCategory{{Name: "Done", Order: 0, Uid: 20, Version: 1}, {Name: "Reading", Order: 1, Uid: 10, Version: 1}}
	b := sync2(t, svc, "B", 0, true, &pb.Backup{BackupCategories: bcats})
	got := urls(b.Backup)["/m"]
	if got == nil || len(got.Categories) != 1 {
		t.Fatalf("B manga = %v", b.Backup.BackupManga)
	}
	var doneOrder int64 = -1
	for _, c := range b.Backup.BackupCategories {
		if c.Name == "Done" {
			doneOrder = c.Order
		}
	}
	if got.Categories[0] != doneOrder {
		t.Errorf("manga category order = %d, want Done's order %d", got.Categories[0], doneOrder)
	}

	// B deletes "Done"
	b = sync2(t, svc, "B", b.Cursor, false, &pb.Backup{BackupCategories: []*pb.BackupCategory{bcats[1]}}, 20)
	a = sync2(t, svc, "A", a.Cursor, false, &pb.Backup{BackupCategories: cats})
	if !a.Changed || len(a.Backup.BackupCategories) != 1 || a.Backup.BackupCategories[0].Name != "Reading" {
		t.Fatalf("A after delete: changed=%v cats=%v", a.Changed, a.Backup.BackupCategories)
	}
	if mm := urls(a.Backup)["/m"]; mm != nil && len(mm.Categories) != 0 {
		t.Errorf("manga still references deleted category: %v", mm.Categories)
	}
}

func TestMerge_CategoryTombstoneMarksStoreRow(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	cats := []*pb.BackupCategory{{Name: "Done", Order: 0, Uid: 20, Version: 1}}
	sync2(t, svc, "A", 0, true, &pb.Backup{BackupCategories: cats})
	b := sync2(t, svc, "B", 0, true, &pb.Backup{BackupCategories: cats})

	b = sync2(t, svc, "B", b.Cursor, false, &pb.Backup{}, 20)

	var row *merge.Item
	if err := svc.store.ReadTx(ctx, "key1", func(tx domain.SyncStoreReader) error {
		found, err := tx.GetItems(ctx, merge.KindCategory, []string{"uid:20"})
		if err != nil {
			return err
		}
		row = found["uid:20"]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if row == nil || !row.Deleted || row.Seq != b.Cursor || row.OriginDevice != "B" {
		t.Fatalf("tombstoned category row = %+v (cursor %d)", row, b.Cursor)
	}
	now := time.Now().Unix()
	if row.ModifiedAt <= 0 || row.ModifiedAt > now || row.ModifiedAt < now-60 {
		t.Errorf("modified_at = %d, want unix seconds near %d", row.ModifiedAt, now)
	}

	c := sync2(t, svc, "C", 0, true, &pb.Backup{})
	if len(c.Backup.BackupCategories) != 0 {
		t.Errorf("render kept the deleted category: %v", c.Backup.BackupCategories)
	}
}

func mustMarshal(t *testing.T, m proto.Message) []byte {
	t.Helper()
	data, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDeleteItemsAppliesAllKinds(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	dev := domain.DeviceInfo{ID: "B", Name: "B"}

	seed := []*merge.Item{
		{Kind: merge.KindManga, Key: "1|/m", Payload: mustMarshal(t, &pb.BackupManga{Source: 1, Url: "/m", Title: "/m"})},
		{Kind: merge.KindChapter, Key: "1|/m\x1f/c", ParentKey: "1|/m", Payload: mustMarshal(t, &pb.BackupChapter{Url: "/c", Name: "/c"})},
		{Kind: merge.KindHistory, Key: "1|/m\x1f/h", ParentKey: "1|/m", Payload: mustMarshal(t, &pb.BackupHistory{Url: "/h", LastRead: 1})},
		{Kind: merge.KindCategory, Key: "uid:1", Name: "R", Payload: mustMarshal(t, &pb.BackupCategory{Name: "R", Uid: 1})},
		{Kind: merge.KindSource, Key: "1", Payload: mustMarshal(t, &pb.BackupSource{SourceId: 1})},
		{Kind: merge.KindAppPref, Key: "theme", Payload: mustMarshal(t, &pb.BackupPreference{Key: "theme"})},
		{Kind: merge.KindSourcePref, Key: "theme", ParentKey: "1", Payload: mustMarshal(t, &pb.BackupPreference{Key: "theme"})},
		{Kind: merge.KindExtStore, Key: "ext", Payload: mustMarshal(t, &pb.BackupExtensionStore{})},
		{Kind: merge.KindSavedSearch, Key: "q", Payload: mustMarshal(t, &pb.BackupSavedSearch{Name: "q"})},
		{Kind: merge.KindExtra, Key: merge.ExtraItemKey, Payload: []byte{0xc2, 0xb2, 0x04, 0x01, 0x41}},
	}
	if err := svc.store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		_, _, err := tx.Apply(ctx, &merge.Result{Writes: seed, ReturnKeys: map[merge.Kind][]string{}}, "A")
		return err
	}); err != nil {
		t.Fatal(err)
	}

	tombstones := make([]merge.Tombstone, 0, len(seed)+1)
	for _, it := range seed {
		tombstones = append(tombstones, merge.Tombstone{Kind: it.Kind, Key: it.Key})
	}
	tombstones = append(tombstones, merge.Tombstone{Kind: merge.KindManga, Key: "missing"})

	applied, err := svc.DeleteItems(ctx, "key1", dev, tombstones)
	if err != nil {
		t.Fatal(err)
	}
	if applied != len(seed) {
		t.Fatalf("applied = %d, want %d (unknown key must not count)", applied, len(seed))
	}

	deleted := map[merge.Kind]int{}
	if err := svc.store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		all, err := tx.AllItems(ctx)
		if err != nil {
			return err
		}
		for _, it := range all {
			if !it.Deleted || it.OriginDevice != "B" {
				t.Errorf("%s %s not tombstoned: %+v", it.Kind, it.Key, it)
			}
			deleted[it.Kind]++
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, it := range seed {
		if deleted[it.Kind] == 0 {
			t.Errorf("%s row missing after delete", it.Kind)
		}
	}

	snap, err := svc.Snapshot(ctx, "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := backup.Decode(snap.Data)
	if err != nil {
		t.Fatal(err)
	}
	if len(rendered.BackupManga) != 0 || len(rendered.BackupCategories) != 0 || len(rendered.BackupSources) != 0 ||
		len(rendered.BackupPreferences) != 0 || len(rendered.BackupSourcePreferences) != 0 ||
		len(rendered.BackupExtensionStores) != 0 || len(rendered.BackupSavedSearches) != 0 ||
		len(rendered.ProtoReflect().GetUnknown()) != 0 {
		t.Errorf("deleted rows rendered: %+v", rendered)
	}
}

// A deletion that moves the seq must rewrite the render cache, or v1 clients and the
// history keep serving the pre-delete library.
func TestDeleteItemsRefreshRenderCache(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})

	if _, err := svc.DeleteItems(ctx, "key1", domain.DeviceInfo{ID: "B", Name: "B"},
		[]merge.Tombstone{{Kind: merge.KindManga, Key: "1|/m"}}); err != nil {
		t.Fatal(err)
	}

	if err := svc.store.ReadTx(ctx, "key1", func(tx domain.SyncStoreReader) error {
		rc, err := tx.RenderCache(ctx)
		if err != nil {
			return err
		}
		if rc == nil || rc.RenderedSeq == nil || *rc.RenderedSeq != tx.Seq() {
			t.Errorf("render cache not refreshed to seq %d: %+v", tx.Seq(), rc)
			return nil
		}
		b, err := backup.Decode(rc.Data)
		if err != nil {
			return err
		}
		if len(b.BackupManga) != 0 {
			t.Errorf("deleted manga still in the render cache: %v", b.BackupManga)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestMerge_ChapterDeletePropagates(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	m := mangaOf(1, "/m", 1, true,
		chapterOf("/c1", 1, false),
		&pb.BackupChapter{Url: "/c2", Name: "/c2", Version: 1, LastModifiedAt: 500},
	)
	a := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{m}})

	b := sync2(t, svc, "B", 0, true, &pb.Backup{})
	if len(b.Backup.BackupManga) != 1 || len(b.Backup.BackupManga[0].Chapters) != 2 {
		t.Fatalf("B chapters = %v", b.Backup.BackupManga)
	}

	if _, err := svc.DeleteItems(ctx, "key1", domain.DeviceInfo{ID: "B", Name: "B"},
		[]merge.Tombstone{{Kind: merge.KindChapter, Key: backup.ChapterKey("1|/m", "/c2")}}); err != nil {
		t.Fatal(err)
	}

	a = sync2(t, svc, "A", a.Cursor, false, &pb.Backup{})
	mm := urls(a.Backup)["/m"]
	if mm == nil {
		t.Fatal("manga missing from delta")
	}
	if len(mm.Chapters) != 1 || mm.Chapters[0].Url != "/c1" {
		t.Fatalf("A chapters = %v, want only /c1", mm.Chapters)
	}

	snap, err := svc.Snapshot(ctx, "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	sb, err := backup.Decode(snap.Data)
	if err != nil {
		t.Fatal(err)
	}
	if sm := urls(sb)["/m"]; sm == nil || len(sm.Chapters) != 1 || sm.Chapters[0].Url != "/c1" {
		t.Fatalf("snapshot chapters = %v", sm)
	}

	b = sync2(t, svc, "B", b.Cursor, false, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(
		1, "/m", 1, true, &pb.BackupChapter{
			Url: "/c2", Name: "/c2", Version: 1,
			LastModifiedAt: 1_000_000_000, DateFetch: 1_700_000_000_000,
		},
	)}})
	a = sync2(t, svc, "A", a.Cursor, false, &pb.Backup{})
	snap, err = svc.Snapshot(ctx, "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	sb, err = backup.Decode(snap.Data)
	if err != nil {
		t.Fatal(err)
	}
	if sm := urls(sb)["/m"]; sm == nil || len(sm.Chapters) != 1 || sm.Chapters[0].Url != "/c1" {
		t.Fatalf("the stale copy must not resurrect /c2: %v", sm)
	}

	b = sync2(t, svc, "B", b.Cursor, false, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(
		1, "/m", 1, true, &pb.BackupChapter{Url: "/c2", Name: "/c2", Version: 1, LastModifiedAt: time.Now().Unix() + 1},
	)}})
	a = sync2(t, svc, "A", a.Cursor, false, &pb.Backup{})
	mm = urls(a.Backup)["/m"]
	if mm == nil || len(mm.Chapters) != 2 {
		t.Fatalf("A chapters after the re-add = %v, want /c1 and /c2", mm)
	}
}

func historyURLs(m *pb.BackupManga) []string {
	out := make([]string, 0, len(m.History))
	for _, h := range m.History {
		out = append(out, h.Url)
	}
	return out
}

func mustPayload(t *testing.T, m proto.Message) []byte {
	t.Helper()
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func applyTombstones(t testing.TB, svc *service, device string, tbs ...merge.Tombstone) {
	t.Helper()
	ctx := context.Background()
	if err := svc.store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		_, _, err := tx.Apply(ctx, &merge.Result{Tombstones: tbs}, device)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteItems_ActionTimeDecidesOverReceiptTime(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	const (
		mangaKey        = "1|/m"
		writtenAt int64 = 2000
	)
	if err := svc.store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		_, _, err := tx.Apply(ctx, &merge.Result{
			Writes:     []*merge.Item{{Kind: merge.KindManga, Key: mangaKey, Version: 1, ModifiedAt: writtenAt, Payload: mustPayload(t, mangaOf(1, "/m", 1, true))}},
			ReturnKeys: map[merge.Kind][]string{},
		}, "A")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	peer := sync2(t, svc, "B", 0, true, &pb.Backup{})
	if m := urls(peer.Backup)["/m"]; m == nil {
		t.Fatalf("B did not receive the manga: %v", peer.Backup.BackupManga)
	}

	applied, err := svc.DeleteItems(ctx, "key1", domain.DeviceInfo{ID: "C", Name: "C"},
		[]merge.Tombstone{{Kind: merge.KindManga, Key: mangaKey, At: writtenAt - 1000}})
	if err != nil {
		t.Fatal(err)
	}
	if applied != 0 {
		t.Errorf("applied = %d, want 0: the stored row is newer than the deletion", applied)
	}
	stale := sync2(t, svc, "B", peer.Cursor, false, &pb.Backup{})
	if len(stale.Backup.Deletions) != 0 {
		t.Errorf("delta deletions = %v, want none for a superseded deletion", stale.Backup.Deletions)
	}
	if stale.Changed {
		t.Error("delta reports a change for a superseded deletion")
	}
	if m := urls(stale.Backup)["/m"]; m != nil && m.Version != 1 {
		t.Errorf("superseded deletion altered the manga: %v", m)
	}

	applied, err = svc.DeleteItems(ctx, "key1", domain.DeviceInfo{ID: "C", Name: "C"},
		[]merge.Tombstone{{Kind: merge.KindManga, Key: mangaKey, At: writtenAt + 1000}})
	if err != nil {
		t.Fatal(err)
	}
	if applied != 1 {
		t.Errorf("applied = %d, want 1", applied)
	}
	resp := sync2(t, svc, "B", peer.Cursor, false, &pb.Backup{})
	if resp.FullRequested {
		t.Error("the tombstone asked for a full sync; it travels in deletions")
	}
	if len(resp.Backup.Deletions) != 1 || resp.Backup.Deletions[0].Kind != string(merge.KindManga) || resp.Backup.Deletions[0].Key != mangaKey {
		t.Errorf("delta deletions = %v, want the manga tombstone", resp.Backup.Deletions)
	}
	if got := resp.Backup.Deletions[0].At; got != writtenAt+1000 {
		t.Errorf("delta deletion time = %d, want the action time %d, not the receipt time", got, writtenAt+1000)
	}
	if len(resp.Backup.BackupManga) != 0 {
		t.Errorf("delta still renders the deleted manga: %v", resp.Backup.BackupManga)
	}
}

func TestDeleteItems_MillisecondActionTimeIsNormalized(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	const (
		mangaKey        = "1|/m"
		writtenAt int64 = 1_700_000_500
	)
	if err := svc.store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		_, _, err := tx.Apply(ctx, &merge.Result{
			Writes:     []*merge.Item{{Kind: merge.KindManga, Key: mangaKey, Version: 1, ModifiedAt: writtenAt, Payload: mustPayload(t, mangaOf(1, "/m", 1, true))}},
			ReturnKeys: map[merge.Kind][]string{},
		}, "A")
		return err
	}); err != nil {
		t.Fatal(err)
	}

	applied, err := svc.DeleteItems(ctx, "key1", domain.DeviceInfo{ID: "C", Name: "C"},
		[]merge.Tombstone{{Kind: merge.KindManga, Key: mangaKey, At: 1_700_000_000_000}})
	if err != nil {
		t.Fatal(err)
	}
	if applied != 0 {
		t.Errorf("applied = %d, want 0: a millisecond deletion time must be read as seconds", applied)
	}
	if err := svc.store.ReadTx(ctx, "key1", func(tx domain.SyncStoreReader) error {
		got, err := tx.GetItems(ctx, merge.KindManga, []string{mangaKey})
		if err != nil {
			return err
		}
		if it := got[mangaKey]; it == nil || it.Deleted || it.ModifiedAt != writtenAt {
			t.Errorf("manga = %+v, want it live at %d", it, writtenAt)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// Only a delta carries the deletions list. A full merge response and the snapshot render the
// whole store, so a client sees the deletion by the row's absence and gets no list.
func TestMerge_FullResponseCarriesNoDeletions(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	const (
		mangaKey = "1|/m"
		at       = int64(1_700_000_000)
	)
	if err := svc.store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		_, _, err := tx.Apply(ctx, &merge.Result{
			Writes:     []*merge.Item{{Kind: merge.KindManga, Key: mangaKey, Version: 1, ModifiedAt: at - 500, Payload: mustPayload(t, mangaOf(1, "/m", 1, true))}},
			ReturnKeys: map[merge.Kind][]string{},
		}, "A")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	peer := sync2(t, svc, "B", 0, true, &pb.Backup{})
	if err := svc.store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		_, _, err := tx.Apply(ctx, &merge.Result{
			Tombstones: []merge.Tombstone{{Kind: merge.KindManga, Key: mangaKey, At: at}},
			ReturnKeys: map[merge.Kind][]string{},
		}, "C")
		return err
	}); err != nil {
		t.Fatal(err)
	}

	delta := sync2(t, svc, "B", peer.Cursor, false, &pb.Backup{})
	if len(delta.Backup.Deletions) != 1 || delta.Backup.Deletions[0].Key != mangaKey {
		t.Fatalf("delta deletions = %v, want the one tombstone", delta.Backup.Deletions)
	}

	full := sync2(t, svc, "D", 0, true, &pb.Backup{})
	if len(full.Backup.Deletions) != 0 {
		t.Errorf("full response deletions = %v, want none: only a delta carries the list", full.Backup.Deletions)
	}

	snap, err := svc.Snapshot(ctx, "key1", full.Cursor)
	if err != nil {
		t.Fatal(err)
	}
	b, err := backup.Decode(snap.Data)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Deletions) != 0 {
		t.Errorf("snapshot deletions = %v, want none", b.Deletions)
	}
}

func TestMerge_HistoryDeletePropagatesToDelta(t *testing.T) {
	svc, _ := newTestService(t)

	seed := mangaOf(1, "/m", 1, true, chapterOf("/c1", 1, true), chapterOf("/c2", 1, false))
	seed.History = []*pb.BackupHistory{{Url: "/c1", LastRead: 100}, {Url: "/c2", LastRead: 200}}
	a := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{seed}})
	b := sync2(t, svc, "B", 0, true, &pb.Backup{})
	if m := urls(b.Backup)["/m"]; m == nil || len(m.History) != 2 {
		t.Fatalf("B history = %v", b.Backup.BackupManga)
	}

	applyTombstones(t, svc, "B", merge.Tombstone{Kind: merge.KindHistory, Key: backup.HistoryKey("1|/m", "/c1")})

	a = sync2(t, svc, "A", a.Cursor, false, &pb.Backup{})
	m := urls(a.Backup)["/m"]
	if m == nil {
		t.Fatalf("manga missing from the delta after a history tombstone: %v", a.Backup.BackupManga)
	}
	if a.FullRequested {
		t.Error("history tombstone asked for a full sync; it is delta-observable")
	}
	if got := historyURLs(m); len(got) != 1 || got[0] != "/c2" {
		t.Errorf("delta history = %v, want only the surviving /c2", got)
	}
	if len(m.Chapters) != 2 {
		t.Errorf("delta chapters = %v, want the unchanged chapter list", m.Chapters)
	}
	if len(a.Backup.Deletions) != 1 {
		t.Fatalf("delta deletions = %v, want the one history tombstone", a.Backup.Deletions)
	}
	if d := a.Backup.Deletions[0]; d.Kind != string(merge.KindHistory) || d.Key != backup.HistoryKey("1|/m", "/c1") || d.Seq == 0 {
		t.Errorf("delta deletion = {%s %s %d}, want {history %s <seq>}",
			d.Kind, d.Key, d.Seq, backup.HistoryKey("1|/m", "/c1"))
	}
}

func TestMerge_DeltaCarriesTombstones(t *testing.T) {
	seed := []*merge.Item{
		{Kind: merge.KindManga, Key: "1|/m", Payload: mustPayload(t, &pb.BackupManga{Source: 1, Url: "/m", Title: "/m"})},
		{Kind: merge.KindChapter, Key: "1|/m\x1f/c", ParentKey: "1|/m", Payload: mustPayload(t, &pb.BackupChapter{Url: "/c"})},
		{Kind: merge.KindHistory, Key: "1|/m\x1f/h", ParentKey: "1|/m", Payload: mustPayload(t, &pb.BackupHistory{Url: "/h", LastRead: 1})},
		{Kind: merge.KindCategory, Key: "uid:1", Name: "R", Payload: mustPayload(t, &pb.BackupCategory{Name: "R", Uid: 1})},
		{Kind: merge.KindSource, Key: "1", Payload: mustPayload(t, &pb.BackupSource{SourceId: 1})},
		{Kind: merge.KindAppPref, Key: "theme", Payload: mustPayload(t, &pb.BackupPreference{Key: "theme"})},
		{Kind: merge.KindSourcePref, Key: "1\x1ftheme", ParentKey: "1", Payload: mustPayload(t, &pb.BackupPreference{Key: "theme"})},
		{Kind: merge.KindExtStore, Key: "ext", Payload: mustPayload(t, &pb.BackupExtensionStore{})},
		{Kind: merge.KindSavedSearch, Key: "q|1", Payload: mustPayload(t, &pb.BackupSavedSearch{Name: "q", Source: 1})},
		{Kind: merge.KindExtra, Key: merge.ExtraItemKey, Payload: []byte{0xc2, 0xb2, 0x04, 0x01, 0x41}},
	}

	cases := []struct {
		name string
		tb   merge.Tombstone
	}{
		{"manga", merge.Tombstone{Kind: merge.KindManga, Key: "1|/m"}},
		{"source", merge.Tombstone{Kind: merge.KindSource, Key: "1"}},
		{"app_pref", merge.Tombstone{Kind: merge.KindAppPref, Key: "theme"}},
		{"source_pref", merge.Tombstone{Kind: merge.KindSourcePref, Key: "1\x1ftheme"}},
		{"ext_store", merge.Tombstone{Kind: merge.KindExtStore, Key: "ext"}},
		{"saved_search", merge.Tombstone{Kind: merge.KindSavedSearch, Key: "q|1"}},
		{"extra", merge.Tombstone{Kind: merge.KindExtra, Key: merge.ExtraItemKey}},
		{"chapter", merge.Tombstone{Kind: merge.KindChapter, Key: "1|/m\x1f/c"}},
		{"category", merge.Tombstone{Kind: merge.KindCategory, Key: "uid:1"}},
		{"history", merge.Tombstone{Kind: merge.KindHistory, Key: "1|/m\x1f/h"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			ctx := context.Background()
			if err := svc.store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
				_, _, err := tx.Apply(ctx, &merge.Result{Writes: seed, ReturnKeys: map[merge.Kind][]string{}}, "A")
				return err
			}); err != nil {
				t.Fatal(err)
			}

			peer := sync2(t, svc, "B", 0, true, &pb.Backup{})
			applyTombstones(t, svc, "C", tc.tb)

			// the tombstone is the second write batch on the store, so its row carries seq 2
			resp := sync2(t, svc, "B", peer.Cursor, false, &pb.Backup{})
			if resp.FullRequested {
				t.Errorf("%s tombstone: fullRequested = true, want false: the tombstone is in deletions", tc.name)
			}
			want := []*pb.BackupDeletedItem{{Kind: string(tc.tb.Kind), Key: tc.tb.Key, Seq: 2}}
			if !slices.EqualFunc(resp.Backup.Deletions, want, func(a, b *pb.BackupDeletedItem) bool {
				return a.Kind == b.Kind && a.Key == b.Key && a.Seq == b.Seq
			}) {
				t.Errorf("%s tombstone: deletions = %v, want %v", tc.name, resp.Backup.Deletions, want)
			}
			if len(resp.Backup.Deletions) != 1 {
				t.Errorf("%s tombstone: %d deletions, want exactly 1", tc.name, len(resp.Backup.Deletions))
			}
		})
	}
}

func TestMerge_LegacyImportAndV1(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()

	// a blob written by a pre-v2 server
	legacy := &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/legacy", 3, true, chapterOf("/c", 1, true))}, BackupCategories: []*pb.BackupCategory{{Name: "Old", Uid: 5}}}
	raw, _ := backup.Encode(legacy)
	repo := database.NewSyncRepo(logger.Mock(), db, 3)
	legacyETag, err := repo.SetSyncData(ctx, "key1", raw)
	if err != nil {
		t.Fatal(err)
	}

	// v1 GET serves the legacy blob byte-for-byte under its original etag
	snap, err := svc.GetContent(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(snap.Data, raw) {
		t.Fatal("v1 get did not echo the legacy blob verbatim")
	}
	if snap.ETag != *legacyETag {
		t.Errorf("etag after promotion = %q, want the original %q", snap.ETag, *legacyETag)
	}

	// a v2 client starting fresh gets the imported data
	resp := sync2(t, svc, "N", 0, false, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(2, "/new", 1, true)}})
	if urls(resp.Backup)["/legacy"] == nil {
		t.Errorf("imported manga missing from v2 response: %v", resp.Backup.BackupManga)
	}

	// the v2 write made the raw blob stale: v1 GET falls back to a render of everything
	snap, err = svc.GetContent(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(snap.ETag, "seq=") {
		t.Errorf("render fallback etag = %q", snap.ETag)
	}
	got, _ := backup.Decode(snap.Data)
	if len(got.BackupManga) != 2 {
		t.Fatalf("render fallback manga = %v", got.BackupManga)
	}

	// a v1 client uploads its client-merged state: If-Match honoured, then echoed verbatim
	v1blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{
		mangaOf(1, "/legacy", 3, true, chapterOf("/c", 1, true)), mangaOf(2, "/new", 1, true), mangaOf(3, "/v1only", 1, true),
	}})
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{Name: "Old phone"}, "uuid=stale", v1blob); err != ErrPreconditionFailed {
		t.Errorf("stale If-Match err = %v", err)
	}
	etag, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{Name: "Old phone"}, snap.ETag, v1blob)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(etag, "uuid=") {
		t.Errorf("v1 put etag = %q", etag)
	}
	snap, _ = svc.GetContent(ctx, "key1")
	if snap.ETag != etag {
		t.Errorf("etag after put %q != get %q", etag, snap.ETag)
	}
	if !bytes.Equal(snap.Data, v1blob) {
		t.Error("v1 get did not echo the uploaded blob verbatim")
	}

	// the upload was also imported for v2 devices
	resp = sync2(t, svc, "N", resp.Cursor, false, &pb.Backup{})
	if urls(resp.Backup)["/v1only"] == nil {
		t.Errorf("v1 upload missing from v2 delta: %v", resp.Backup.BackupManga)
	}

	// garbage is stored and echoed like 1.1.14, never imported
	gtag, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", []byte("garbage"))
	if err != nil {
		t.Fatalf("garbage rejected: %v", err)
	}
	snap, _ = svc.GetContent(ctx, "key1")
	if string(snap.Data) != "garbage" || snap.ETag != gtag {
		t.Errorf("garbage echo = %q etag %q want %q", snap.Data, snap.ETag, gtag)
	}
	v2snap, err := svc.Snapshot(ctx, "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if v2got, _ := backup.Decode(v2snap.Data); len(v2got.BackupManga) != 3 {
		t.Errorf("garbage leaked into the item store: %v", v2got.BackupManga)
	}

	// history captured the uploads; restoring one serves those bytes verbatim again
	history, _ := svc.ListHistory(ctx, "key1")
	if len(history) < 2 {
		t.Fatalf("history = %v", history)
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
	if _, err := svc.RestoreHistory(ctx, "key1", restoreID, gtag); err != nil {
		t.Fatal(err)
	}
	snap, _ = svc.GetContent(ctx, "key1")
	if !bytes.Equal(snap.Data, v1blob) {
		t.Error("restore did not serve the restored payload verbatim")
	}
	// devices with an old cursor get everything again
	resp = sync2(t, svc, "N", resp.Cursor, false, &pb.Backup{})
	if !resp.Changed || len(resp.Backup.BackupManga) == 0 {
		t.Errorf("after restore delta = changed=%v %d manga", resp.Changed, len(resp.Backup.BackupManga))
	}
}

// An undecodable pre-v2 blob must keep being served verbatim forever and never be
// replaced by a render, even as v1 and v2 writes continue on the same key.
func TestV1_UndecodableLegacyPreserved(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()

	garbage := []byte{0xde, 0xad, 0xbe, 0xef, 0x01}
	repo := database.NewSyncRepo(logger.Mock(), db, 3)
	gtag, err := repo.SetSyncData(ctx, "key1", garbage)
	if err != nil {
		t.Fatal(err)
	}

	snap, err := svc.GetContent(ctx, "key1")
	if err != nil {
		t.Fatalf("v1 get on undecodable legacy blob: %v", err)
	}
	if !bytes.Equal(snap.Data, garbage) || snap.ETag != *gtag {
		t.Fatal("undecodable legacy blob not served verbatim")
	}

	// v2 has nothing: the store is empty, but the blob must survive that
	if _, err := svc.Snapshot(ctx, "key1", 0); err != ErrNoData {
		t.Errorf("v2 snapshot on empty store err = %v, want ErrNoData", err)
	}
	snap, err = svc.GetContent(ctx, "key1")
	if err != nil || !bytes.Equal(snap.Data, garbage) {
		t.Fatalf("legacy blob lost after v2 snapshot: %v", err)
	}

	// a valid v1 upload takes over without having destroyed anything in between
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	etag, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", blob)
	if err != nil {
		t.Fatal(err)
	}
	snap, _ = svc.GetContent(ctx, "key1")
	if !bytes.Equal(snap.Data, blob) || snap.ETag != etag {
		t.Error("valid upload after undecodable legacy not echoed")
	}
}

// A v1 upload must not disturb what v2 clients see beyond its imported items, and a
// v2 write makes the raw blob stale until the next v1 upload.
func TestV1_V2Interplay(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/a", 1, true)}})
	before, err := svc.Snapshot(ctx, "key1", 0)
	if err != nil {
		t.Fatal(err)
	}

	// a v1 upload that adds nothing new: the v2 snapshot must be untouched
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/a", 1, true)}})
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatal(err)
	}
	after, err := svc.Snapshot(ctx, "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before.Data, after.Data) || before.ETag != after.ETag {
		t.Error("no-op v1 upload changed the v2 snapshot")
	}

	// the raw blob is current, so v1 gets the echo
	snap, _ := svc.GetContent(ctx, "key1")
	if !bytes.Equal(snap.Data, blob) {
		t.Error("v1 get did not echo while raw is current")
	}

	// a v2 write invalidates it: v1 falls back to the render until the next upload
	sync2(t, svc, "B", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(2, "/b", 1, true)}})
	snap, _ = svc.GetContent(ctx, "key1")
	if !strings.HasPrefix(snap.ETag, "seq=") {
		t.Errorf("etag after v2 write = %q, want render fallback", snap.ETag)
	}
	if got, _ := backup.Decode(snap.Data); len(got.BackupManga) != 2 {
		t.Errorf("render fallback = %v", got.BackupManga)
	}
	etag2, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, snap.ETag, blob)
	if err != nil {
		t.Fatal(err)
	}
	snap, _ = svc.GetContent(ctx, "key1")
	if !bytes.Equal(snap.Data, blob) || snap.ETag != etag2 {
		t.Error("echo did not resume after v1 upload")
	}
}

// Restoring an entry that decodes to an empty backup writes no items and cannot bump seq;
// the render must still be rewritten or v2 readers keep the pre-restore content.
func TestRestore_EmptyBackupRefreshesRender(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	empty, _ := backup.Encode(&pb.Backup{})
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", empty); err != nil {
		t.Fatal(err)
	}
	full, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", full); err != nil {
		t.Fatal(err)
	}
	if snap, err := svc.Snapshot(ctx, "key1", 0); err != nil {
		t.Fatal(err)
	} else if got, _ := backup.Decode(snap.Data); len(got.BackupManga) != 1 {
		t.Fatalf("pre-restore snapshot = %v", got.BackupManga)
	}

	history, _ := svc.ListHistory(ctx, "key1")
	emptyID := history[len(history)-1].ID
	// the full upload is current: its etag is the precondition the restore has to satisfy
	current, err := svc.GetContent(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RestoreHistory(ctx, "key1", emptyID, current.ETag); err != nil {
		t.Fatal(err)
	}

	snap, err := svc.Snapshot(ctx, "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := backup.Decode(snap.Data); len(got.BackupManga) != 0 {
		t.Errorf("v2 snapshot after empty restore still has %v", got.BackupManga)
	}
	v1snap, _ := svc.GetContent(ctx, "key1")
	if !bytes.Equal(v1snap.Data, empty) {
		t.Error("v1 get did not serve the restored empty payload")
	}
}

// readMangaItems reads manga rows through a fresh read transaction, so the assertion sees
// what is stored rather than what a service call computed.
func readMangaItems(t *testing.T, store domain.SyncStore, apiKey string, keys ...string) map[string]*merge.Item {
	t.Helper()
	ctx := context.Background()
	var found map[string]*merge.Item
	if err := store.ReadTx(ctx, apiKey, func(tx domain.SyncStoreReader) error {
		var err error
		found, err = tx.GetItems(ctx, merge.KindManga, keys)
		return err
	}); err != nil {
		t.Fatalf("read items: %v", err)
	}
	return found
}

// countSyncStateRows counts the key's sync_state rows straight from the table, so an
// assertion sees what was committed and not what a transaction wrote on its way to a refusal.
func countSyncStateRows(t *testing.T, db *database.DB, apiKey string) int {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	var n int
	if err := tx.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM sync_state WHERE user_api_key = $1`, apiKey).Scan(&n); err != nil {
		t.Fatalf("count sync_state: %v", err)
	}
	return n
}

// servedRow is the sync_data content a v1 client is served, read straight from the table: the
// raw upload a restore rewrites, and the render cache a v2 read would be served.
type servedRow struct {
	rawData  []byte
	rawETag  string
	rawSeq   int64
	data     []byte
	dataETag string
}

func readServedRow(t *testing.T, db *database.DB, apiKey string) servedRow {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()

	var r servedRow
	err = tx.QueryRowContext(context.Background(),
		`SELECT raw_data, COALESCE(raw_etag, ''), COALESCE(raw_seq, -1), data, COALESCE(data_etag, '') FROM sync_data WHERE user_api_key = $1`,
		apiKey).Scan(&r.rawData, &r.rawETag, &r.rawSeq, &r.data, &r.dataETag)
	if err != nil {
		t.Fatalf("read sync_data: %v", err)
	}
	return r
}

func (r servedRow) String() string {
	return fmt.Sprintf("raw_etag=%q raw_seq=%d raw_bytes=%d data_etag=%q data_bytes=%d",
		r.rawETag, r.rawSeq, len(r.rawData), r.dataETag, len(r.data))
}

func (r servedRow) same(o servedRow) bool {
	return r.rawETag == o.rawETag && r.rawSeq == o.rawSeq && bytes.Equal(r.rawData, o.rawData) &&
		r.dataETag == o.dataETag && bytes.Equal(r.data, o.data)
}

// A restore clears the store before it re-applies the payload, so a retry of a restore whose
// response the client never saw used to wipe everything another device wrote in between. The
// If-Match precondition makes the replay fail without touching the store.
func TestRestore_ReplayWithStaleEtagIsRejected(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()

	before, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/before", 1, true)}})
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", before); err != nil {
		t.Fatal(err)
	}
	snap, err := svc.GetContent(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	held := snap.ETag

	history, _ := svc.ListHistory(ctx, "key1")
	var restoreID int
	for _, h := range history {
		if h.ETag == held {
			restoreID = h.ID
		}
	}
	if restoreID == 0 {
		t.Fatalf("current payload not in history: %v", history)
	}

	// the restore commits but the client never receives the response, so it retries later
	if _, err := svc.RestoreHistory(ctx, "key1", restoreID, held); err != nil {
		t.Fatalf("restore: %v", err)
	}
	// in the meantime another device writes an item the restore knows nothing about
	sync2(t, svc, "B", 0, false, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/after-restore", 1, true)}})

	// what the store holds when the stale retry arrives, read from the tables themselves
	payloadBefore := readServedRow(t, db, "key1")
	stateRowsBefore := countSyncStateRows(t, db, "key1")

	// the retry still holds the pre-restore etag: it must not clear the newer write
	if _, err := svc.RestoreHistory(ctx, "key1", restoreID, held); !errors.Is(err, ErrPreconditionFailed) {
		t.Fatalf("replayed restore err = %v, want ErrPreconditionFailed", err)
	}
	store := database.NewSyncStore(logger.Mock(), db, 3)
	if items := readMangaItems(t, store, "key1", "1|/after-restore"); items["1|/after-restore"] == nil {
		t.Fatal("the rejected retry cleared the item another device wrote after the restore")
	}
	// a 412 wrote nothing: the served payload is byte-for-byte what it was, and the restore's
	// EnsureState left no sync_state row behind either
	if payloadAfter := readServedRow(t, db, "key1"); !payloadAfter.same(payloadBefore) {
		t.Errorf("rejected retry changed sync_data: before %s, after %s", payloadBefore, payloadAfter)
	}
	if n := countSyncStateRows(t, db, "key1"); n != stateRowsBefore {
		t.Errorf("sync_state rows after the rejected retry = %d, want %d", n, stateRowsBefore)
	}

	// with the etag the payload has now the same restore is accepted and does replace it
	current, err := svc.GetContent(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	if current.ETag == held {
		t.Fatalf("etag did not move after another device wrote: %q", held)
	}
	if _, err := svc.RestoreHistory(ctx, "key1", restoreID, current.ETag); err != nil {
		t.Fatalf("restore with the current etag: %v", err)
	}
	if items := readMangaItems(t, store, "key1", "1|/after-restore"); items["1|/after-restore"] != nil {
		t.Error("accepted restore left the newer item behind")
	}
	if items := readMangaItems(t, store, "key1", "1|/before"); items["1|/before"] == nil {
		t.Error("accepted restore did not re-apply the payload")
	}
	// the same read does report a change for the accepted restore, so the assertion above is
	// not blind to a rewritten sync_data
	if payloadAfter := readServedRow(t, db, "key1"); payloadAfter.same(payloadBefore) {
		t.Error("accepted restore left sync_data exactly as it was, so the row read above proves nothing")
	}
}

// A key that only ever saw a v1 upload has a raw blob but no sync_state row, because the
// upload writes no items. The restore precondition relies on locking that row, so the
// handler must create it before the check or the check is not serialised on Postgres.
func TestRestore_LocksStateRowOfV1OnlyKey(t *testing.T) {
	store := &ensureRecordingStore{}
	svc, db := newTestServiceWithStore(t, func(s domain.SyncStore) domain.SyncStore {
		store.SyncStore = s
		return store
	})
	ctx := context.Background()
	// keep the upload pending, so nothing is imported and no state row is created
	svc.scheduleImport = func(string) {}

	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatal(err)
	}
	if err := database.NewSyncStore(logger.Mock(), db, 3).Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if tx.Exists() {
			t.Error("the v1-only key already has a sync_state row, so this test proves nothing")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	current, err := svc.ContentETag(ctx, "key1")
	if err != nil || current == "" {
		t.Fatalf("content etag = %q, %v", current, err)
	}
	history, err := svc.ListHistory(ctx, "key1")
	if err != nil || len(history) == 0 {
		t.Fatalf("history = %v, %v", history, err)
	}
	// the reads above ran without a state row; only the restore's own transaction counts
	store.reset()
	if _, err := svc.RestoreHistory(ctx, "key1", history[0].ID, current); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if store.calls == 0 {
		t.Error("RestoreHistory compared the etag without EnsureState: on Postgres the key has no sync_state row to lock")
	}
	if store.readBeforeEnsure {
		t.Error("RestoreHistory read the item store before EnsureState: the etag check is not serialised by the row lock")
	}
}

// EnsureState runs before the restore's precondition so a key that was never written has a row
// Postgres can lock. A refusal must not commit that row: the next merge on the key would then
// believe the store was written at seq 0. The whole transaction, the row included, rolls back,
// and sync_data keeps the payload the client is still holding.
func TestRestore_RefusedOnUnwrittenKeyLeavesNoStateRow(t *testing.T) {
	store := &ensureRecordingStore{}
	svc, db := newTestServiceWithStore(t, func(s domain.SyncStore) domain.SyncStore {
		store.SyncStore = s
		return store
	})
	ctx := context.Background()
	// keep the upload pending, so the store has a v1 payload but no items and no state row
	svc.scheduleImport = func(string) {}

	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatal(err)
	}
	if n := countSyncStateRows(t, db, "key1"); n != 0 {
		t.Fatalf("sync_state rows before the restore = %d, want 0", n)
	}

	held, err := svc.ContentETag(ctx, "key1")
	if err != nil || held == "" {
		t.Fatalf("content etag = %q, %v", held, err)
	}
	history, err := svc.ListHistory(ctx, "key1")
	if err != nil || len(history) == 0 {
		t.Fatalf("history = %v, %v", history, err)
	}
	var restoreID int
	for _, h := range history {
		if h.ETag == held {
			restoreID = h.ID
		}
	}
	if restoreID == 0 {
		t.Fatalf("current payload not in history: %v", history)
	}
	payloadBefore := readServedRow(t, db, "key1")

	store.reset()
	if _, err := svc.RestoreHistory(ctx, "key1", restoreID, "uuid=stale"); !errors.Is(err, ErrPreconditionFailed) {
		t.Fatalf("restore with a stale etag err = %v, want ErrPreconditionFailed", err)
	}
	if store.calls == 0 {
		t.Fatal("the restore never called EnsureState, so this test proves nothing about its row")
	}
	if store.readBeforeEnsure {
		t.Error("the restore read the item store before EnsureState: the etag check is not serialised by the row lock")
	}
	if n := countSyncStateRows(t, db, "key1"); n != 0 {
		t.Errorf("the refused restore committed %d sync_state row(s), want 0: the row EnsureState creates has to roll back", n)
	}
	if payloadAfter := readServedRow(t, db, "key1"); !payloadAfter.same(payloadBefore) {
		t.Errorf("the refused restore changed sync_data: before %s, after %s", payloadBefore, payloadAfter)
	}
}

// ensureRecordingStore counts EnsureState calls reaching the real store, so a test can prove
// the restore takes the lock instead of trusting that it does, and records whether the
// transaction read the item store before EnsureState ran.
type ensureRecordingStore struct {
	domain.SyncStore
	calls            int
	ensured          bool
	readBeforeEnsure bool
}

// reset forgets what earlier transactions recorded, so the next one is judged alone.
func (s *ensureRecordingStore) reset() {
	s.ensured, s.readBeforeEnsure = false, false
}

func (s *ensureRecordingStore) Tx(ctx context.Context, key string, fn func(domain.SyncStoreTx) error) error {
	return s.SyncStore.Tx(ctx, key, func(tx domain.SyncStoreTx) error {
		return fn(&ensureRecordingTx{SyncStoreTx: tx, store: s})
	})
}

type ensureRecordingTx struct {
	domain.SyncStoreTx
	store *ensureRecordingStore
}

func (t *ensureRecordingTx) EnsureState(ctx context.Context) error {
	t.store.calls++
	t.store.ensured = true
	return t.SyncStoreTx.EnsureState(ctx)
}

// RawBlob is the first item-store read before the restore compares the etag.
func (t *ensureRecordingTx) RawBlob(ctx context.Context) (*domain.RawBlob, error) {
	if !t.store.ensured {
		t.store.readBeforeEnsure = true
	}
	return t.SyncStoreTx.RawBlob(ctx)
}

// A restore sends the etag ContentETag reports, so it has to be exactly the etag GetContent
// serves for the same store state: a branch GetContent takes that v1ETag does not would make
// every restore answer 412 forever.
func TestContentETag_MatchesServedETag(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()

	// check returns the etag both sides agree on
	check := func(name string) string {
		t.Helper()
		want, err := svc.ContentETag(ctx, "key1")
		if err != nil {
			t.Fatalf("%s: content etag: %v", name, err)
		}
		snap, err := svc.GetContent(ctx, "key1")
		if err != nil {
			t.Fatalf("%s: get content: %v", name, err)
		}
		if want != snap.ETag {
			t.Errorf("%s: ContentETag = %q but GetContent serves %q", name, want, snap.ETag)
		}
		return want
	}

	// nothing stored: no etag to hold, and nothing to get
	if etag, err := svc.ContentETag(ctx, "key1"); err != nil || etag != "" {
		t.Fatalf("empty key ContentETag = %q, %v, want \"\"", etag, err)
	}
	if _, err := svc.GetContent(ctx, "key1"); !errors.Is(err, ErrNoData) {
		t.Fatalf("empty key GetContent err = %v, want ErrNoData", err)
	}

	// the v1 upload is current, so the GET echoes it
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	putETag, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", blob)
	if err != nil {
		t.Fatal(err)
	}
	if got := check("raw current"); got != putETag || !strings.HasPrefix(got, "uuid=") {
		t.Errorf("raw current etag = %q, want the upload's %q", got, putETag)
	}

	// a v2 write makes the raw blob stale, so the GET serves the render
	sync2(t, svc, "B", 0, false, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(2, "/b", 1, true)}})
	render := check("render current")
	if !strings.HasPrefix(render, "seq=") {
		t.Errorf("render current etag = %q, want a render etag", render)
	}
	if snap, err := svc.Snapshot(ctx, "key1", 0); err != nil || snap.ETag != render {
		t.Errorf("Snapshot etag = %v, %v, want the same %q", snap, err, render)
	}

	// a v1 upload that adds nothing lands at the seq the render cache already covers: the
	// GET must still prefer the raw blob, so a cached-render shortcut (which Snapshot has)
	// would answer a different etag here than the one this reports
	noop, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true), mangaOf(2, "/b", 1, true)}})
	noopETag, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", noop)
	if err != nil {
		t.Fatal(err)
	}
	var rawBesideRender bool
	if err := database.NewSyncStore(logger.Mock(), db, 3).ReadTx(ctx, "key1", func(tx domain.SyncStoreReader) error {
		raw, err := tx.RawBlob(ctx)
		if err != nil {
			return err
		}
		rc, err := tx.RenderCache(ctx)
		if err != nil {
			return err
		}
		rawBesideRender = raw != nil && raw.Seq == tx.Seq() && rc != nil && rc.RenderedSeq != nil && *rc.RenderedSeq == tx.Seq()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !rawBesideRender {
		t.Fatal("fixture did not produce a current raw blob beside a render of the same seq")
	}
	if got := check("raw current beside a render of the same seq"); got != noopETag || !strings.HasPrefix(got, "uuid=") {
		t.Errorf("etag beside a render of the same seq = %q, want the upload's %q", got, noopETag)
	}

	// every item deleted: the store exists, but what it renders is empty
	if _, err := svc.DeleteItems(ctx, "key1", domain.DeviceInfo{ID: "C"}, []merge.Tombstone{
		{Kind: merge.KindManga, Key: "1|/m"},
		{Kind: merge.KindManga, Key: "2|/b"},
	}); err != nil {
		t.Fatal(err)
	}
	empty := check("empty render")
	if !strings.HasPrefix(empty, "seq=") {
		t.Errorf("empty render etag = %q, want a render etag", empty)
	}
	snap, err := svc.GetContent(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := backup.Decode(snap.Data); err != nil || len(got.BackupManga) != 0 {
		t.Errorf("empty render payload = %v, %v, want no manga", got, err)
	}
}

// A v1 phone shows up twice — an anonymous upload row and a named event row — unless the
// event tags the named row with the protocol.
func TestV1_EventTagsDeviceProtocol(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatal(err)
	}
	// the handler records the access (and with it the protocol) after every v1 PUT
	svc.RecordContentAccess(ctx, "key1", domain.DeviceInfo{}, true, ProtocolV1)
	if err := svc.ReportSyncEvent(ctx, "key1", "SYNC_SUCCESS", domain.DeviceInfo{Name: "My Phone"}, ""); err != nil {
		t.Fatal(err)
	}
	svc.Flush()

	devices, err := svc.ListDevices(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]string{}
	for _, d := range devices {
		byID[d.DeviceID] = d.Protocol
	}
	if byID["My Phone"] != "v1" {
		t.Errorf("event device protocol = %q, want v1 (devices: %+v)", byID["My Phone"], devices)
	}

	// a later v2 sync from the same device overrides the tag
	sync2(t, svc, "My Phone", 0, true, &pb.Backup{})
	devices, _ = svc.ListDevices(ctx, "key1")
	for _, d := range devices {
		if d.DeviceID == "My Phone" && d.Protocol != "v2" {
			t.Errorf("protocol after v2 sync = %q", d.Protocol)
		}
	}
}

func TestV1_IfMatch(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})

	// If-Match against an empty key fails like 1.1.14 did
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "uuid=anything", blob); err != ErrPreconditionFailed {
		t.Errorf("If-Match on empty key err = %v", err)
	}
	etag, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", blob)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "uuid=stale", blob); err != ErrPreconditionFailed {
		t.Errorf("stale If-Match err = %v", err)
	}
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, etag, blob); err != nil {
		t.Errorf("matching If-Match err = %v", err)
	}
}

func TestMerge_CursorAheadAsksForFull(t *testing.T) {
	svc, _ := newTestService(t)
	resp := sync2(t, svc, "A", 999, false, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	if !resp.FullRequested || resp.Cursor != 1 {
		t.Errorf("resp = %+v", resp)
	}
}

func TestMerge_FixtureRoundTrip(t *testing.T) {
	svc, _ := newTestService(t)
	fixture := loadFixture(t)

	resp := sync2(t, svc, "A", 0, true, fixture)
	if len(resp.Backup.BackupManga) != len(fixture.BackupManga) {
		t.Fatalf("manga = %d, want %d", len(resp.Backup.BackupManga), len(fixture.BackupManga))
	}
	again := sync2(t, svc, "A", resp.Cursor, false, fixture)
	if again.Changed || again.Cursor != resp.Cursor {
		t.Errorf("full resend not idempotent: changed=%v cursor %d -> %d", again.Changed, resp.Cursor, again.Cursor)
	}
	snap, err := svc.Snapshot(context.Background(), "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := backup.Decode(snap.Data)
	if !proto.Equal(sortBackup(fixture), sortBackup(got)) {
		t.Error("snapshot differs from the uploaded fixture")
	}
}

func rawState(t *testing.T, svc *service) (pending bool, current bool, exists bool) {
	t.Helper()
	err := svc.store.Tx(context.Background(), "key1", func(tx domain.SyncStoreTx) error {
		raw, err := tx.RawBlob(context.Background())
		if err != nil {
			return err
		}
		if raw != nil {
			pending, current = raw.Pending, raw.Seq == tx.Seq()
		}
		exists = tx.Exists()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return pending, current, exists
}

func TestV1_PutDefersImport(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	ctx := context.Background()

	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true, chapterOf("/c", 1, false))}})
	etag, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", blob)
	if err != nil {
		t.Fatal(err)
	}
	if pending, current, exists := rawState(t, svc); !pending || !current || exists {
		t.Fatalf("after put: pending=%v current=%v exists=%v", pending, current, exists)
	}
	snap, err := svc.GetContent(ctx, "key1")
	if err != nil || !bytes.Equal(snap.Data, blob) || snap.ETag != etag {
		t.Fatalf("echo before import: %v %q", err, snap.ETag)
	}

	if imported, err := svc.ImportPending(ctx, "key1"); err != nil || !imported {
		t.Fatalf("import = %v, %v", imported, err)
	}
	if imported, err := svc.ImportPending(ctx, "key1"); err != nil || imported {
		t.Fatalf("second import = %v, %v", imported, err)
	}
	if pending, current, exists := rawState(t, svc); pending || !current || !exists {
		t.Fatalf("after import: pending=%v current=%v exists=%v", pending, current, exists)
	}
	v2, err := svc.Snapshot(ctx, "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := backup.Decode(v2.Data); len(got.BackupManga) != 1 || len(got.BackupManga[0].Chapters) != 1 {
		t.Errorf("snapshot after import = %v", got.BackupManga)
	}
	snap, _ = svc.GetContent(ctx, "key1")
	if !bytes.Equal(snap.Data, blob) || snap.ETag != etag {
		t.Error("echo lost after import")
	}
}

func TestV1_SecondPutSupersedesPending(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	ctx := context.Background()

	first, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/a", 1, true)}})
	second, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/b", 1, true)}})
	etag1, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", first)
	if err != nil {
		t.Fatal(err)
	}
	etag2, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, etag1, second)
	if err != nil {
		t.Fatal(err)
	}
	if imported, err := svc.ImportPending(ctx, "key1"); err != nil || !imported {
		t.Fatalf("import = %v, %v", imported, err)
	}
	v2, err := svc.Snapshot(ctx, "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := backup.Decode(v2.Data); len(got.BackupManga) != 1 || got.BackupManga[0].Url != "/b" {
		t.Errorf("store after two uploads = %v", got.BackupManga)
	}
	history, _ := svc.ListHistory(ctx, "key1")
	tags := map[string]bool{}
	for _, h := range history {
		tags[h.ETag] = true
	}
	if !tags[etag1] || !tags[etag2] {
		t.Errorf("history missing an upload: %v", history)
	}
}

func TestV1_PendingGarbageClearsFlag(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	ctx := context.Background()

	etag, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", []byte("garbage"))
	if err != nil {
		t.Fatal(err)
	}
	if imported, err := svc.ImportPending(ctx, "key1"); err != nil || imported {
		t.Fatalf("garbage import = %v, %v", imported, err)
	}
	if pending, current, exists := rawState(t, svc); pending || !current || exists {
		t.Fatalf("after garbage import: pending=%v current=%v exists=%v", pending, current, exists)
	}
	snap, _ := svc.GetContent(ctx, "key1")
	if string(snap.Data) != "garbage" || snap.ETag != etag {
		t.Error("garbage not echoed")
	}
	if _, err := svc.Snapshot(ctx, "key1", 0); err != ErrNoData {
		t.Errorf("snapshot err = %v, want ErrNoData", err)
	}
}

func TestV1_LegacyPromotionIsPending(t *testing.T) {
	svc, db := newTestService(t)
	svc.scheduleImport = func(string) {}
	ctx := context.Background()

	legacy, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/legacy", 1, true)}})
	repo := database.NewSyncRepo(logger.Mock(), db, 3)
	legacyETag, err := repo.SetSyncData(ctx, "key1", legacy)
	if err != nil {
		t.Fatal(err)
	}

	snap, err := svc.GetContent(ctx, "key1")
	if err != nil || !bytes.Equal(snap.Data, legacy) || snap.ETag != *legacyETag {
		t.Fatalf("legacy get: %v", err)
	}
	if pending, current, exists := rawState(t, svc); !pending || !current || exists {
		t.Fatalf("after promotion: pending=%v current=%v exists=%v", pending, current, exists)
	}

	resp := sync2(t, svc, "N", 0, false, &pb.Backup{})
	if !resp.FullRequested || urls(resp.Backup)["/legacy"] == nil {
		t.Errorf("v2 after promotion: full=%v manga=%v", resp.FullRequested, resp.Backup.BackupManga)
	}
	if pending, _, exists := rawState(t, svc); pending || !exists {
		t.Errorf("after v2 merge: pending=%v exists=%v", pending, exists)
	}
}

func TestV2_MergeAfterPendingDoesNotRequestFull(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	ctx := context.Background()

	a := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/a", 1, true)}})
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/a", 1, true), mangaOf(1, "/v1", 1, true)}})
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatal(err)
	}

	a = sync2(t, svc, "A", a.Cursor, false, &pb.Backup{})
	if a.FullRequested || !a.Changed || urls(a.Backup)["/v1"] == nil {
		t.Errorf("delta after pending upload: full=%v changed=%v manga=%v", a.FullRequested, a.Changed, a.Backup.BackupManga)
	}
	if pending, _, _ := rawState(t, svc); pending {
		t.Error("v2 merge left the upload pending")
	}
}

func TestMerge_DeltaAgainstLargeStoreStaysExact(t *testing.T) {
	svc, _ := newTestService(t)
	lib := &pb.Backup{}
	for i := 0; i < 100; i++ {
		var chapters []*pb.BackupChapter
		for c := 0; c < 60; c++ {
			chapters = append(chapters, chapterOf(fmt.Sprintf("/m%d/c%d", i, c), 1, false))
		}
		lib.BackupManga = append(lib.BackupManga, mangaOf(1, fmt.Sprintf("/m%d", i), 1, true, chapters...))
	}
	a := sync2(t, svc, "A", 0, true, lib)
	b := sync2(t, svc, "B", 0, true, &pb.Backup{})
	if len(b.Backup.BackupManga) != 100 {
		t.Fatalf("B full = %d manga", len(b.Backup.BackupManga))
	}

	changed := &pb.Backup{}
	for i := 0; i < 10; i++ {
		m := proto.Clone(lib.BackupManga[i]).(*pb.BackupManga)
		m.Version = 2
		for _, ch := range m.Chapters {
			ch.Read, ch.Version = true, 2
		}
		changed.BackupManga = append(changed.BackupManga, m)
	}
	sync2(t, svc, "A", a.Cursor, false, changed)
	b = sync2(t, svc, "B", b.Cursor, false, &pb.Backup{})
	if !b.Changed || len(b.Backup.BackupManga) != 10 {
		t.Fatalf("B delta = changed=%v %d manga, want the 10 changed", b.Changed, len(b.Backup.BackupManga))
	}
	for _, m := range b.Backup.BackupManga {
		if m.Version != 2 || len(m.Chapters) != 60 || !m.Chapters[0].Read {
			t.Errorf("delta manga %s = v%d %d chapters read=%v", m.Url, m.Version, len(m.Chapters), m.Chapters[0].Read)
		}
	}
}

func TestV1_BackgroundImport(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = newImporter(5*time.Millisecond, svc.runImport).schedule
	ctx := context.Background()

	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if pending, _, exists := rawState(t, svc); !pending && exists {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("background import did not run")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestKeyLocks_RespectContext(t *testing.T) {
	var locks keyLocks
	unlock, err := locks.lock(context.Background(), "k")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := locks.lock(ctx, "k"); err == nil {
		t.Fatal("second lock did not fail on a cancelled context")
	}
	unlock()
	if unlock, err := locks.lock(context.Background(), "k"); err != nil {
		t.Fatal(err)
	} else {
		unlock()
	}
}

func TestV1_GetEchoDoesNotTakeKeyLock(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	etag, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", blob)
	if err != nil {
		t.Fatal(err)
	}

	unlock, err := svc.locks.lock(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	getCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	snap, err := svc.GetContent(getCtx, "key1")
	if err != nil || !bytes.Equal(snap.Data, blob) || snap.ETag != etag {
		t.Fatalf("echo while the key is locked: %v", err)
	}
}

func TestSnapshot_FastPathMatchesLockedPath(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	ctx := context.Background()

	sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/a", 1, true)}})
	first, err := svc.Snapshot(ctx, "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Snapshot(ctx, "key1", 0)
	if err != nil || !bytes.Equal(first.Data, second.Data) || first.ETag != second.ETag {
		t.Fatalf("cached snapshot differs: %v", err)
	}

	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/a", 1, true), mangaOf(1, "/v1", 1, true)}})
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatal(err)
	}
	third, err := svc.Snapshot(ctx, "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := backup.Decode(third.Data); len(got.BackupManga) != 2 {
		t.Errorf("snapshot after a pending upload = %v", got.BackupManga)
	}
}
