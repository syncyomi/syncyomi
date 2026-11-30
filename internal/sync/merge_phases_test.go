package sync

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	gosync "sync"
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

type recordingStore struct {
	domain.SyncStore
	mu          gosync.Mutex
	writes      [][]string
	reads       [][]string
	rows        int
	applied     int
	rawBytes    int
	renderBytes int
	afterRead   func(calls []string)
	failRead    func(writesDone int) error

	rewriteRawBlob     func(raw *domain.RawBlob)
	rewriteRenderCache func(rc *domain.RenderCache)

	firstCall   gosync.Once
	onFirstCall func()
}

func (r *recordingStore) enter() {
	r.firstCall.Do(func() {
		if r.onFirstCall != nil {
			r.onFirstCall()
		}
	})
}

func (r *recordingStore) Tx(ctx context.Context, apiKey string, fn func(tx domain.SyncStoreTx) error) error {
	r.enter()
	calls := r.newCallLog()
	err := r.SyncStore.Tx(ctx, apiKey, func(tx domain.SyncStoreTx) error {
		return fn(&recordingTx{SyncStoreTx: tx, log: calls})
	})
	r.mu.Lock()
	r.writes = append(r.writes, calls.names)
	r.rows += calls.rows
	r.applied += calls.applied
	r.rawBytes += calls.rawBytes
	r.renderBytes += calls.renderBytes
	r.mu.Unlock()
	return err
}

func (r *recordingStore) newCallLog() *callLog {
	r.mu.Lock()
	defer r.mu.Unlock()
	return &callLog{rewriteRawBlob: r.rewriteRawBlob, rewriteRenderCache: r.rewriteRenderCache}
}

func (r *recordingStore) rowsReturned() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.rows
}

func (r *recordingStore) itemsApplied() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.applied
}

func (r *recordingStore) rawBytesReturned() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.rawBytes
}

func (r *recordingStore) renderBytesReturned() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.renderBytes
}

func (r *recordingStore) callCount(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, calls := range append(slices.Clone(r.reads), r.writes...) {
		for _, call := range calls {
			if call == name {
				n++
			}
		}
	}
	return n
}

func (r *recordingStore) ReadTx(ctx context.Context, apiKey string, fn func(tx domain.SyncStoreReader) error) error {
	r.enter()
	r.mu.Lock()
	failRead, writesDone := r.failRead, len(r.writes)
	r.mu.Unlock()
	if failRead != nil {
		if err := failRead(writesDone); err != nil {
			return err
		}
	}
	calls := r.newCallLog()
	err := r.SyncStore.ReadTx(ctx, apiKey, func(tx domain.SyncStoreReader) error {
		return fn(&recordingReader{SyncStoreReader: tx, log: calls})
	})
	r.mu.Lock()
	r.reads = append(r.reads, calls.names)
	r.rows += calls.rows
	r.rawBytes += calls.rawBytes
	r.renderBytes += calls.renderBytes
	hook := r.afterRead
	r.mu.Unlock()
	if hook != nil && err == nil {
		hook(calls.names)
	}
	return err
}

type callLog struct {
	names       []string
	rows        int
	applied     int
	rawBytes    int
	renderBytes int

	rewriteRawBlob     func(raw *domain.RawBlob)
	rewriteRenderCache func(rc *domain.RenderCache)
}

func (c *callLog) returnedRaw(raw *domain.RawBlob, err error) (*domain.RawBlob, error) {
	if raw != nil {
		if c.rewriteRawBlob != nil {
			c.rewriteRawBlob(raw)
		}
		c.rawBytes += len(raw.Data)
	}
	return raw, err
}

func (c *callLog) returnedRender(rc *domain.RenderCache, err error) (*domain.RenderCache, error) {
	if rc != nil {
		if c.rewriteRenderCache != nil {
			c.rewriteRenderCache(rc)
		}
		c.renderBytes += len(rc.Data)
	}
	return rc, err
}

func (c *callLog) note(name string) { c.names = append(c.names, name) }

func (c *callLog) returnedItems(items []*merge.Item, err error) ([]*merge.Item, error) {
	c.rows += len(items)
	return items, err
}

func (c *callLog) returnedMap(items map[string]*merge.Item, err error) (map[string]*merge.Item, error) {
	c.rows += len(items)
	return items, err
}

type recordingTx struct {
	domain.SyncStoreTx
	log *callLog
}

func (r *recordingTx) Seq() int64 { r.log.note("Seq"); return r.SyncStoreTx.Seq() }
func (r *recordingTx) Exists() bool {
	r.log.note("Exists")
	return r.SyncStoreTx.Exists()
}
func (r *recordingTx) GetItems(ctx context.Context, kind merge.Kind, keys []string) (map[string]*merge.Item, error) {
	r.log.note("GetItems")
	return r.log.returnedMap(r.SyncStoreTx.GetItems(ctx, kind, keys))
}
func (r *recordingTx) Categories(ctx context.Context) ([]*merge.Item, error) {
	r.log.note("Categories")
	return r.log.returnedItems(r.SyncStoreTx.Categories(ctx))
}
func (r *recordingTx) CountOfKind(ctx context.Context, kind merge.Kind) (int, error) {
	r.log.note("CountOfKind")
	return r.SyncStoreTx.CountOfKind(ctx, kind)
}
func (r *recordingTx) ItemsOfKind(ctx context.Context, kind merge.Kind) ([]*merge.Item, error) {
	r.log.note("ItemsOfKind")
	return r.log.returnedItems(r.SyncStoreTx.ItemsOfKind(ctx, kind))
}
func (r *recordingTx) Apply(ctx context.Context, res *merge.Result, device string) (int64, int, error) {
	r.log.note("Apply")
	r.log.applied += len(res.Writes) + len(res.Tombstones)
	return r.SyncStoreTx.Apply(ctx, res, device)
}
func (r *recordingTx) AllItems(ctx context.Context) ([]*merge.Item, error) {
	r.log.note("AllItems")
	return r.log.returnedItems(r.SyncStoreTx.AllItems(ctx))
}
func (r *recordingTx) ItemsSince(ctx context.Context, seq int64) ([]*merge.Item, error) {
	r.log.note("ItemsSince")
	return r.log.returnedItems(r.SyncStoreTx.ItemsSince(ctx, seq))
}
func (r *recordingTx) ItemsByKeys(ctx context.Context, keys map[merge.Kind][]string) ([]*merge.Item, error) {
	r.log.note("ItemsByKeys")
	return r.log.returnedItems(r.SyncStoreTx.ItemsByKeys(ctx, keys))
}
func (r *recordingTx) ChildrenOf(ctx context.Context, mangaKeys []string) ([]*merge.Item, error) {
	r.log.note("ChildrenOf")
	return r.log.returnedItems(r.SyncStoreTx.ChildrenOf(ctx, mangaKeys))
}
func (r *recordingTx) RenderCache(ctx context.Context) (*domain.RenderCache, error) {
	r.log.note("RenderCache")
	return r.log.returnedRender(r.SyncStoreTx.RenderCache(ctx))
}
func (r *recordingTx) RawBlob(ctx context.Context) (*domain.RawBlob, error) {
	r.log.note("RawBlob")
	return r.log.returnedRaw(r.SyncStoreTx.RawBlob(ctx))
}
func (r *recordingTx) SetDeviceCursor(ctx context.Context, dc domain.DeviceCursor) error {
	r.log.note("SetDeviceCursor")
	return r.SyncStoreTx.SetDeviceCursor(ctx, dc)
}

type recordingReader struct {
	domain.SyncStoreReader
	log *callLog
}

func (r *recordingReader) Seq() int64 { r.log.note("Seq"); return r.SyncStoreReader.Seq() }
func (r *recordingReader) Exists() bool {
	r.log.note("Exists")
	return r.SyncStoreReader.Exists()
}
func (r *recordingReader) Categories(ctx context.Context) ([]*merge.Item, error) {
	r.log.note("Categories")
	return r.log.returnedItems(r.SyncStoreReader.Categories(ctx))
}
func (r *recordingReader) RenderCache(ctx context.Context) (*domain.RenderCache, error) {
	r.log.note("RenderCache")
	return r.log.returnedRender(r.SyncStoreReader.RenderCache(ctx))
}
func (r *recordingReader) RawBlob(ctx context.Context) (*domain.RawBlob, error) {
	r.log.note("RawBlob")
	return r.log.returnedRaw(r.SyncStoreReader.RawBlob(ctx))
}
func (r *recordingReader) GetItems(ctx context.Context, kind merge.Kind, keys []string) (map[string]*merge.Item, error) {
	r.log.note("GetItems")
	return r.log.returnedMap(r.SyncStoreReader.GetItems(ctx, kind, keys))
}
func (r *recordingReader) CountOfKind(ctx context.Context, kind merge.Kind) (int, error) {
	r.log.note("CountOfKind")
	return r.SyncStoreReader.CountOfKind(ctx, kind)
}
func (r *recordingReader) ItemsOfKind(ctx context.Context, kind merge.Kind) ([]*merge.Item, error) {
	r.log.note("ItemsOfKind")
	return r.log.returnedItems(r.SyncStoreReader.ItemsOfKind(ctx, kind))
}
func (r *recordingReader) AllItems(ctx context.Context) ([]*merge.Item, error) {
	r.log.note("AllItems")
	return r.log.returnedItems(r.SyncStoreReader.AllItems(ctx))
}
func (r *recordingReader) ItemsSince(ctx context.Context, seq int64) ([]*merge.Item, error) {
	r.log.note("ItemsSince")
	return r.log.returnedItems(r.SyncStoreReader.ItemsSince(ctx, seq))
}
func (r *recordingReader) ItemsByKeys(ctx context.Context, keys map[merge.Kind][]string) ([]*merge.Item, error) {
	r.log.note("ItemsByKeys")
	return r.log.returnedItems(r.SyncStoreReader.ItemsByKeys(ctx, keys))
}
func (r *recordingReader) ChildrenOf(ctx context.Context, mangaKeys []string) ([]*merge.Item, error) {
	r.log.note("ChildrenOf")
	return r.log.returnedItems(r.SyncStoreReader.ChildrenOf(ctx, mangaKeys))
}

func recordStore(svc *service) *recordingStore {
	rec := &recordingStore{SyncStore: svc.store}
	svc.store = rec
	return rec
}

func writeThroughPlainStore(t *testing.T, svc *service, plain domain.SyncStore, device string, b *pb.Backup) {
	t.Helper()
	ctx := context.Background()
	items, err := splitBackup(b)
	if err != nil {
		t.Fatal(err)
	}
	err = plain.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		res, err := svc.mergeBackup(ctx, tx, items, device, nil)
		if err != nil {
			return err
		}
		_, _, err = tx.Apply(ctx, res, device)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMerge_RetryAfterLostResponseConverges(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{
		mangaOf(1, "/m", 1, true, chapterOf("/c1", 1, false)),
	}})
	sync2(t, svc, "C", seed.Cursor, false, &pb.Backup{BackupManga: []*pb.BackupManga{
		mangaOf(1, "/m", 2, true, chapterOf("/c1", 3, true)),
	}})
	caughtUp := sync2(t, svc, "A", seed.Cursor, false, &pb.Backup{})
	sync2(t, svc, "B", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/b", 1, true)}})
	staleUpload := &pb.Backup{BackupManga: []*pb.BackupManga{
		mangaOf(1, "/m", 1, true, chapterOf("/c1", 1, false), chapterOf("/c2", 1, false)),
	}}

	first := sync2(t, svc, "A", caughtUp.Cursor, false, staleUpload)
	seqAfterFirst := readRenderedState(t, svc).seq
	second := sync2(t, svc, "A", caughtUp.Cursor, false, staleUpload)

	if len(first.Backup.BackupManga) != 2 {
		t.Fatalf("first response manga = %v, want /b from device B and the server copy of /m", first.Backup.BackupManga)
	}
	if !proto.Equal(sortedByUrl(second.Backup), sortedByUrl(first.Backup)) {
		t.Errorf("retry response differs from the first:\nfirst  %v\nsecond %v", first.Backup, second.Backup)
	}
	if second.Cursor != first.Cursor || second.Changed != first.Changed || second.FullRequested != first.FullRequested {
		t.Errorf("retry = {cursor %d changed %v full %v}, first = {cursor %d changed %v full %v}",
			second.Cursor, second.Changed, second.FullRequested, first.Cursor, first.Changed, first.FullRequested)
	}
	if got := readRenderedState(t, svc).seq; got != seqAfterFirst {
		t.Errorf("seq after the retry = %d, want it unchanged at %d", got, seqAfterFirst)
	}
	third := sync2(t, svc, "D", 0, true, &pb.Backup{})
	m := urls(third.Backup)["/m"]
	if m == nil || len(third.Backup.BackupManga) != 2 || len(m.Chapters) != 2 {
		t.Fatalf("third device sees %v, want /b and one /m with two chapters", third.Backup.BackupManga)
	}
	if states := chapterReadStates(t, mustEncode(t, third.Backup)); !states["/c1"] || states["/c2"] {
		t.Errorf("third device chapter states = %v, want the newer /c1 read and /c2 unread", states)
	}
}

func sortedByUrl(b *pb.Backup) *pb.Backup {
	sorted := proto.Clone(b).(*pb.Backup)
	slices.SortFunc(sorted.BackupManga, func(x, y *pb.BackupManga) int { return strings.Compare(x.Url, y.Url) })
	return sorted
}

func mustEncode(t *testing.T, b *pb.Backup) []byte {
	t.Helper()
	data, err := backup.Encode(b)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestMerge_ReadsTheStoreOutsideTheWriteTransaction(t *testing.T) {
	tests := []struct {
		name string
		full bool
	}{
		{name: "delta", full: false},
		{name: "full", full: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			seed := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{
				mangaOf(1, "/m", 1, true, chapterOf("/c1", 1, false)),
			}})
			rec := recordStore(svc)

			sync2(t, svc, "A", seed.Cursor, tt.full, &pb.Backup{BackupManga: []*pb.BackupManga{
				mangaOf(1, "/m", 2, true, chapterOf("/c1", 2, true)),
			}})

			if len(rec.writes) != 1 {
				t.Fatalf("write transactions = %d, want 1", len(rec.writes))
			}
			allowed := []string{"Seq", "Exists", "Apply", "SetDeviceCursor"}
			for _, call := range rec.writes[0] {
				if !slices.Contains(allowed, call) {
					t.Errorf("write transaction called %s, want only %v (calls: %v)", call, allowed, rec.writes[0])
				}
			}
		})
	}
}

func TestMerge_RecomputesWhenTheStoreMovedBetweenPrepareAndWrite(t *testing.T) {
	svc, _ := newTestService(t)
	plain := svc.store
	seed := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{
		mangaOf(1, "/m", 1, true, chapterOf("/c1", 1, false), chapterOf("/c2", 1, false)),
	}})
	rec := recordStore(svc)
	fired := false
	rec.afterRead = func(calls []string) {
		if fired || !slices.Contains(calls, "Categories") {
			return
		}
		fired = true
		writeThroughPlainStore(t, svc, plain, "C", &pb.Backup{BackupManga: []*pb.BackupManga{
			mangaOf(1, "/m", 1, true, chapterOf("/c2", 5, true)),
		}})
	}

	resp := sync2(t, svc, "B", seed.Cursor, false, &pb.Backup{BackupManga: []*pb.BackupManga{
		mangaOf(1, "/m", 2, true, chapterOf("/c1", 2, true), chapterOf("/c2", 2, false)),
	}})

	if !fired {
		t.Fatal("the merge never prepared against a read transaction")
	}
	stored, err := svc.Snapshot(context.Background(), "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if states := chapterReadStates(t, stored.Data); !states["/c1"] || !states["/c2"] {
		t.Errorf("stored chapter states = %v, want C's newer /c2 kept and B's /c1 applied", states)
	}
	m := urls(resp.Backup)["/m"]
	if m == nil {
		t.Fatalf("response lacks /m: %v", resp.Backup.BackupManga)
	}
	for _, c := range m.Chapters {
		if c.Url == "/c2" && !c.Read {
			t.Error("response carries a stale /c2, want the newer one from device C")
		}
	}
	if resp.Cursor != readRenderedState(t, svc).seq {
		t.Errorf("response cursor = %d, want the committed seq %d", resp.Cursor, readRenderedState(t, svc).seq)
	}
}

func TestMerge_FirstSyncOnPendingV1UploadImportsAndAsksForFull(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/v1", 1, true)}})
	if _, err := svc.PutContent(context.Background(), "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatal(err)
	}

	resp := sync2(t, svc, "N", 0, false, &pb.Backup{})

	if !resp.FullRequested || urls(resp.Backup)["/v1"] == nil {
		t.Errorf("first v2 sync: full=%v manga=%v, want a full request carrying the imported upload", resp.FullRequested, resp.Backup.BackupManga)
	}
	if pending, _, exists := rawState(t, svc); pending || !exists {
		t.Errorf("after the merge: pending=%v exists=%v", pending, exists)
	}
}

func TestMerge_ImportsAPendingUploadOutsideTheWriteTransaction(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/v1", 1, true, chapterOf("/c1", 1, true))}})
	if _, err := svc.PutContent(context.Background(), "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatal(err)
	}
	rec := recordStore(svc)

	sync2(t, svc, "N", 0, false, &pb.Backup{})

	if len(rec.writes) < 2 {
		t.Fatalf("write transactions = %d, want the import and the merge", len(rec.writes))
	}
	allowed := []string{"Seq", "Exists", "Apply", "SetDeviceCursor"}
	for i, calls := range rec.writes {
		for _, call := range calls {
			if !slices.Contains(allowed, call) {
				t.Errorf("write transaction %d called %s, want only %v (calls: %v)", i, call, allowed, calls)
			}
		}
	}
}

func TestMerge_RecomputeStartsFromTheUploadNotFromThePreparedMerge(t *testing.T) {
	svc, _ := newTestService(t)
	plain := svc.store
	seed := sync2(t, svc, "A", 0, true, &pb.Backup{BackupCategories: []*pb.BackupCategory{
		{Name: "Fav", Order: 0, Uid: 9, Version: 1},
	}})
	rec := recordStore(svc)
	fired := false
	rec.afterRead = func(calls []string) {
		if fired || !slices.Contains(calls, "Categories") {
			return
		}
		fired = true
		writeThroughPlainStore(t, svc, plain, "C", &pb.Backup{BackupCategories: []*pb.BackupCategory{
			{Name: "Reading", Order: 0, Uid: 9, Version: 2},
		}})
	}
	upload := mangaOf(1, "/m", 1, true)
	upload.Categories = []int64{0}

	sync2(t, svc, "B", seed.Cursor, false, &pb.Backup{
		BackupCategories: []*pb.BackupCategory{{Name: "Fav", Order: 0, Uid: 5, Version: 1}},
		BackupManga:      []*pb.BackupManga{upload},
	})

	if !fired {
		t.Fatal("the merge never prepared against a read transaction")
	}
	ctx := context.Background()
	err := plain.ReadTx(ctx, "key1", func(tx domain.SyncStoreReader) error {
		cats, err := tx.Categories(ctx)
		if err != nil {
			return err
		}
		keyByName := map[string]string{}
		for _, c := range cats {
			keyByName[c.Name] = c.Key
		}
		if keyByName["Fav"] == "" {
			t.Errorf("categories = %v, want a Fav category", keyByName)
		}
		mangas, err := tx.GetItems(ctx, merge.KindManga, []string{"1|/m"})
		if err != nil {
			return err
		}
		refs := mangas["1|/m"].Refs
		if !slices.Equal(refs, []string{keyByName["Fav"]}) {
			t.Errorf("manga refs = %v, want the Fav category %q (categories: %v)", refs, keyByName["Fav"], keyByName)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func failReadsAfterAWrite(rec *recordingStore) {
	rec.failRead = func(writesDone int) error {
		if writesDone >= 1 {
			return errors.New("read failed")
		}
		return nil
	}
}

func TestMerge_SchedulesASnapshotWhenTheResponseReadFailsAfterTheWrite(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true, chapterOf("/c1", 1, false))}})
	var scheduled []string
	svc.scheduleSnapshot = func(apiKey string) { scheduled = append(scheduled, apiKey) }
	failReadsAfterAWrite(recordStore(svc))

	_, err := svc.Merge(context.Background(), MergeRequest{
		APIKey: "key1", Device: domain.DeviceInfo{ID: "A"}, Cursor: seed.Cursor,
		Backup: &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 2, true, chapterOf("/c1", 2, true))}},
	})

	if err == nil {
		t.Fatal("merge succeeded, want the failed response read")
	}
	if !slices.Equal(scheduled, []string{"key1"}) {
		t.Errorf("scheduled keys = %v, want [key1] for the committed write", scheduled)
	}
}

func TestMerge_SchedulesASnapshotWhenTheMergeFailsAfterTheImport(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/v1", 1, true)}})
	if _, err := svc.PutContent(context.Background(), "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatal(err)
	}
	var scheduled []string
	svc.scheduleSnapshot = func(apiKey string) { scheduled = append(scheduled, apiKey) }
	failReadsAfterAWrite(recordStore(svc))

	_, err := svc.Merge(context.Background(), MergeRequest{APIKey: "key1", Device: domain.DeviceInfo{ID: "N"}, Backup: &pb.Backup{}})

	if err == nil {
		t.Fatal("merge succeeded, want the failed read after the import")
	}
	if !slices.Equal(scheduled, []string{"key1"}) {
		t.Errorf("scheduled keys = %v, want [key1] for the committed import", scheduled)
	}
}

func TestMerge_RetryOfAFirstSyncOnAPendingUploadStillAsksForFull(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/v1", 1, true)}})
	if _, err := svc.PutContent(context.Background(), "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatal(err)
	}
	req := MergeRequest{APIKey: "key1", Device: domain.DeviceInfo{ID: "N"}, Backup: &pb.Backup{}}

	first, err := svc.Merge(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := svc.Merge(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}

	if !first.FullRequested || !retry.FullRequested {
		t.Errorf("full requested: first = %v, retry = %v, want both true", first.FullRequested, retry.FullRequested)
	}
	if urls(retry.Backup)["/v1"] == nil {
		t.Errorf("retry lacks the imported upload: %v", retry.Backup.BackupManga)
	}
}

func cancelOnceTheLockIsHeld(svc *service) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	recordStore(svc).onFirstCall = cancel
	return ctx
}

func TestMerge_CommitsWhenTheCallerCancelsAfterTheLockIsHeld(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := cancelOnceTheLockIsHeld(svc)

	_, err := svc.Merge(ctx, MergeRequest{
		APIKey: "key1", Device: domain.DeviceInfo{ID: "A"}, Full: true,
		Backup: &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}},
	})

	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if state := readRenderedState(t, svc); state.seq != 1 {
		t.Errorf("seq = %d, want the merge committed", state.seq)
	}
}

func TestDeleteItems_CommitsWhenTheCallerCancelsAfterTheLockIsHeld(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "A", 0, true, &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})
	ctx := cancelOnceTheLockIsHeld(svc)

	applied, err := svc.DeleteItems(ctx, "key1", domain.DeviceInfo{ID: "B"}, []merge.Tombstone{{Kind: merge.KindManga, Key: "1|/m"}})

	if err != nil || applied != 1 {
		t.Fatalf("delete: applied = %d, err = %v", applied, err)
	}
}

func TestPutContent_StoresWhenTheCallerCancelsAfterTheLockIsHeld(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	ctx := cancelOnceTheLockIsHeld(svc)
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}})

	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatalf("put: %v", err)
	}

	snap, err := svc.GetContent(context.Background(), "key1")
	if err != nil || !bytes.Equal(snap.Data, blob) {
		t.Errorf("stored content = %v, err = %v, want the uploaded blob", snap, err)
	}
}

func TestWrites_GiveUpWhenTheClientLeavesWhileQueuedForTheKeyLock(t *testing.T) {
	writes := map[string]func(ctx context.Context, svc *service) error{
		"merge": func(ctx context.Context, svc *service) error {
			_, err := svc.Merge(ctx, MergeRequest{APIKey: "key1", Device: domain.DeviceInfo{ID: "A"}, Full: true,
				Backup: &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}}})
			return err
		},
		"deletions": func(ctx context.Context, svc *service) error {
			_, err := svc.DeleteItems(ctx, "key1", domain.DeviceInfo{ID: "A"}, []merge.Tombstone{{Kind: merge.KindManga, Key: "1|/m"}})
			return err
		},
		"put": func(ctx context.Context, svc *service) error {
			_, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", []byte("blob"))
			return err
		},
	}
	for name, write := range writes {
		t.Run(name, func(t *testing.T) {
			svc, _ := newTestService(t)
			svc.scheduleImport = func(string) {}
			release, err := svc.locks.lock(context.Background(), "key1")
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() { done <- write(ctx, svc) }()

			cancel()
			select {
			case err = <-done:
			case <-time.After(5 * time.Second):
				release()
				t.Fatal("the queued write kept waiting for the key lock after its client left")
			}
			release()

			if !errors.Is(err, context.Canceled) {
				t.Errorf("queued write err = %v, want context.Canceled", err)
			}
			if pending, _, exists := rawState(t, svc); pending || exists {
				t.Errorf("a write landed after the client left: pending=%v exists=%v", pending, exists)
			}
			if got := readRenderedState(t, svc).seq; got != 0 {
				t.Errorf("seq = %d, want 0", got)
			}
		})
	}
}

func TestKeyLocks_TakeAFreeLockEvenWhenTheContextIsDone(t *testing.T) {
	var locks keyLocks
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for i := 0; i < 50; i++ {
		unlock, err := locks.lock(ctx, "key1")
		if err != nil {
			t.Fatalf("attempt %d: free lock refused with a done context: %v", i, err)
		}
		unlock()
	}
}

func TestMerge_ImportFollowsAnUploadStoredAfterItWasPrepared(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	ctx := context.Background()
	first, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/first", 1, true)}})
	second, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/second", 1, true)}})
	if _, err := svc.PutContent(ctx, "key1", domain.DeviceInfo{}, "", first); err != nil {
		t.Fatal(err)
	}
	plain := svc.store
	rec := recordStore(svc)
	fired := false
	rec.afterRead = func(calls []string) {
		if fired || !slices.Contains(calls, "Categories") {
			return
		}
		fired = true
		err := plain.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
			return tx.SetRawBlob(ctx, second, "uuid=second", tx.Seq(), true)
		})
		if err != nil {
			t.Error(err)
		}
	}

	sync2(t, svc, "N", 0, false, &pb.Backup{})

	if !fired {
		t.Fatal("the import never prepared against a read transaction")
	}
	if pending, _, _ := rawState(t, svc); pending {
		t.Error("the replaced upload is still pending")
	}
	snap, err := svc.Snapshot(ctx, "key1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := mangaUrls(t, snap.Data); !slices.Contains(got, "/second") {
		t.Errorf("stored manga = %v, want the second upload's /second", got)
	}
}

func mangaUrls(t *testing.T, data []byte) []string {
	t.Helper()
	b, err := backup.Decode(data, backup.NoLimit)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range b.BackupManga {
		out = append(out, m.Url)
	}
	return out
}

func TestDeleteItems_ImportsAPendingUploadOutsideTheWriteTransaction(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	var scheduled []string
	svc.scheduleSnapshot = func(apiKey string) { scheduled = append(scheduled, apiKey) }
	blob, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/v1", 1, true)}})
	if _, err := svc.PutContent(context.Background(), "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatal(err)
	}
	rec := recordStore(svc)

	applied, err := svc.DeleteItems(context.Background(), "key1", domain.DeviceInfo{ID: "N"}, []merge.Tombstone{{Kind: merge.KindManga, Key: "1|/v1"}})

	if err != nil || applied != 1 {
		t.Fatalf("delete: applied = %d, err = %v, want the imported manga deleted", applied, err)
	}
	if len(rec.writes) < 2 {
		t.Fatalf("write transactions = %d, want the import and the deletion", len(rec.writes))
	}
	allowed := []string{"Seq", "Exists", "Apply", "SetDeviceCursor"}
	for _, call := range rec.writes[0] {
		if !slices.Contains(allowed, call) {
			t.Errorf("import transaction called %s, want only %v (calls: %v)", call, allowed, rec.writes[0])
		}
	}
	for i, calls := range rec.writes {
		if slices.Contains(calls, "RawBlob") {
			t.Errorf("write transaction %d read the raw upload: %v", i, calls)
		}
	}
	if !slices.Equal(scheduled, []string{"key1", "key1"}) {
		t.Errorf("scheduled snapshots = %v, want one for the import and one for the deletion", scheduled)
	}
}

func TestMerge_SchedulesNoSnapshotForAnImportThatWroteNothing(t *testing.T) {
	svc, _ := newTestService(t)
	svc.scheduleImport = func(string) {}
	same := &pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/m", 1, true)}}
	first := sync2(t, svc, "A", 0, true, same)
	blob, _ := backup.Encode(same)
	if _, err := svc.PutContent(context.Background(), "key1", domain.DeviceInfo{}, "", blob); err != nil {
		t.Fatal(err)
	}
	var scheduled []string
	svc.scheduleSnapshot = func(apiKey string) { scheduled = append(scheduled, apiKey) }

	sync2(t, svc, "A", first.Cursor, false, &pb.Backup{})

	if len(scheduled) != 0 {
		t.Errorf("scheduled snapshots = %v, want none: nothing changed in the store", scheduled)
	}
}

func TestMerge_FirstRequestOnAPre13PayloadPromotesAndImportsIt(t *testing.T) {
	svc, db := newTestService(t)
	svc.scheduleImport = func(string) {}
	legacy, _ := backup.Encode(&pb.Backup{BackupManga: []*pb.BackupManga{mangaOf(1, "/legacy", 1, true)}})
	if _, err := database.NewSyncRepo(logger.Mock(), db, 3).SetSyncData(context.Background(), "key1", legacy); err != nil {
		t.Fatal(err)
	}

	resp := sync2(t, svc, "N", 0, false, &pb.Backup{})

	if urls(resp.Backup)["/legacy"] == nil {
		t.Errorf("response manga = %v, want the pre-1.3 payload's /legacy", resp.Backup.BackupManga)
	}
	if !resp.FullRequested {
		t.Error("full sync not requested after importing a pre-1.3 payload")
	}
	if pending, _, exists := rawState(t, svc); pending || !exists {
		t.Errorf("after the merge: pending=%v exists=%v, want the payload imported", pending, exists)
	}
}
