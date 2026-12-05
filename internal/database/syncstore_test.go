package database

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"github.com/rs/zerolog"
	"google.golang.org/protobuf/proto"
)

func newTestStore(t *testing.T) (*SyncStoreRepo, *DB) {
	t.Helper()
	db := newTestDB(t)
	insertTestAPIKey(t, db, "key1")
	return &SyncStoreRepo{
		log:     zerolog.Nop(),
		db:      db,
		history: SyncRepo{log: zerolog.Nop(), db: db, historyLimit: 3},
	}, db
}

func write(items ...*merge.Item) *merge.Result {
	return &merge.Result{Writes: items, ReturnKeys: map[merge.Kind][]string{}}
}

func TestSyncStore_ApplyAndRead(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if tx.Exists() || tx.Seq() != 0 {
			t.Errorf("fresh store exists=%v seq=%d", tx.Exists(), tx.Seq())
		}
		seq, _, err := tx.Apply(ctx, write(
			&merge.Item{Kind: merge.KindCategory, Key: "uid:1", Name: "Read", Version: 1, Payload: []byte("c")},
			&merge.Item{Kind: merge.KindManga, Key: "1|/m", Version: 2, Refs: []string{"uid:1", "uid:2"}, Payload: []byte("m")},
			&merge.Item{Kind: merge.KindChapter, Key: "1|/m\x1f/c", ParentKey: "1|/m", Version: 3, Payload: []byte("ch")},
		), "A")
		if err != nil {
			return err
		}
		if seq != 1 {
			t.Errorf("seq = %d, want 1", seq)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	err = store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if !tx.Exists() || tx.Seq() != 1 {
			t.Errorf("exists=%v seq=%d", tx.Exists(), tx.Seq())
		}
		got, err := tx.GetItems(ctx, merge.KindManga, []string{"1|/m", "missing"})
		if err != nil {
			return err
		}
		m := got["1|/m"]
		if m == nil || m.Version != 2 || len(m.Refs) != 2 || m.Refs[1] != "uid:2" || m.Seq != 1 || m.OriginDevice != "A" || !bytes.Equal(m.Payload, []byte("m")) {
			t.Errorf("manga = %+v", m)
		}
		if got["missing"] != nil {
			t.Error("unknown key returned")
		}

		all, err := tx.AllItems(ctx)
		if err != nil {
			return err
		}
		if len(all) != 3 {
			t.Errorf("all = %d items", len(all))
		}

		seq, _, err := tx.Apply(ctx, write(&merge.Item{Kind: merge.KindManga, Key: "1|/m", Version: 5, Payload: []byte("m2")}), "B")
		if err != nil {
			return err
		}
		if seq != 2 {
			t.Errorf("seq = %d, want 2", seq)
		}
		since, err := tx.ItemsSince(ctx, 1)
		if err != nil {
			return err
		}
		kinds := map[merge.Kind]int{}
		for _, it := range since {
			kinds[it.Kind]++
		}
		if kinds[merge.KindManga] != 1 || kinds[merge.KindChapter] != 0 || kinds[merge.KindCategory] != 1 {
			t.Errorf("ItemsSince(1) kinds = %v (categories always included)", kinds)
		}

		seq, _, err = tx.Apply(ctx, write(), "B")
		if err != nil || seq != 2 {
			t.Errorf("empty apply seq=%d err=%v", seq, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_TombstoneAndResurrect(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(&merge.Item{Kind: merge.KindCategory, Key: "uid:1", Name: "R", Version: 1, Payload: []byte("c")}), "A"); err != nil {
			return err
		}
		if _, _, err := tx.Apply(ctx, &merge.Result{Tombstones: []merge.Tombstone{{Kind: merge.KindCategory, Key: "uid:1"}}, ReturnKeys: map[merge.Kind][]string{}}, "B"); err != nil {
			return err
		}
		cats, err := tx.Categories(ctx)
		if err != nil {
			return err
		}
		if len(cats) != 1 || !cats[0].Deleted || cats[0].Seq != 2 || cats[0].OriginDevice != "B" {
			t.Errorf("after tombstone: %+v", cats[0])
		}
		if _, _, err := tx.Apply(ctx, write(&merge.Item{Kind: merge.KindCategory, Key: "uid:1", Name: "R2", Version: 2, Payload: []byte("c2")}), "A"); err != nil {
			return err
		}
		cats, _ = tx.Categories(ctx)
		if cats[0].Deleted || cats[0].Name != "R2" {
			t.Errorf("after resurrect: %+v", cats[0])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

type mergeStore struct {
	ctx context.Context
	tx  domain.SyncStoreTx
}

func (s *mergeStore) Get(kind merge.Kind, key string) *merge.Item {
	items, err := s.tx.GetItems(s.ctx, kind, []string{key})
	if err != nil {
		return nil
	}
	return items[key]
}

func (s *mergeStore) CategoryByName(name string) *merge.Item {
	cats, err := s.tx.Categories(s.ctx)
	if err != nil {
		return nil
	}
	for _, c := range cats {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func (s *mergeStore) SameContent(a, b *merge.Item) bool {
	return bytes.Equal(a.Payload, b.Payload) && slices.Equal(a.Refs, b.Refs)
}

func renderChapterCount(t *testing.T, tx domain.SyncStoreTx) int {
	t.Helper()
	all, err := tx.AllItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	b, err := backup.Render(all)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.BackupManga) != 1 {
		t.Fatalf("rendered manga = %d, want 1", len(b.BackupManga))
	}
	return len(b.BackupManga[0].Chapters)
}

func TestSyncStore_ChapterReAddResurrectsTombstone(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	const (
		mangaKey         = "1|/m"
		chapterKey       = "1|/m\x1f/c"
		t0         int64 = 1000
	)
	mangaItem := &merge.Item{Kind: merge.KindManga, Key: mangaKey, Version: 1, ModifiedAt: t0, Payload: pbPayload(t, &pb.BackupManga{Source: 1, Url: "/m", Title: "/m"})}
	chapterItem := &merge.Item{Kind: merge.KindChapter, Key: chapterKey, ParentKey: mangaKey, Version: 3, ModifiedAt: t0, Payload: pbPayload(t, &pb.BackupChapter{Url: "/c", Name: "/c"})}

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		view := &mergeStore{ctx: ctx, tx: tx}
		if _, _, err := tx.Apply(ctx, write(mangaItem, chapterItem), "A"); err != nil {
			return err
		}

		tombstone := func() (int64, error) {
			res := merge.Merge(view, merge.Request{DeviceID: "B", Tombstones: []merge.Tombstone{{Kind: merge.KindChapter, Key: chapterKey}}})
			if _, _, err := tx.Apply(ctx, res, "B"); err != nil {
				return 0, err
			}
			items, err := tx.GetItems(ctx, merge.KindChapter, []string{chapterKey})
			if err != nil {
				return 0, err
			}
			if !items[chapterKey].Deleted {
				t.Fatalf("chapter not tombstoned: %+v", items[chapterKey])
			}
			return items[chapterKey].ModifiedAt, nil
		}

		deletedAt, err := tombstone()
		if err != nil {
			return err
		}
		now := time.Now().Unix()
		if deletedAt < now-5 || deletedAt > now+5 {
			t.Fatalf("tombstone modified_at = %d, want the server clock near %d", deletedAt, now)
		}
		if got := renderChapterCount(t, tx); got != 0 {
			t.Errorf("tombstoned chapter rendered: %d chapters", got)
		}

		readd := &merge.Item{Kind: merge.KindChapter, Key: chapterKey, ParentKey: mangaKey, Version: 1, ModifiedAt: deletedAt + 1, Payload: pbPayload(t, &pb.BackupChapter{Url: "/c", Name: "/c", Read: true})}
		res := merge.Merge(view, merge.Request{DeviceID: "A", Items: []*merge.Item{readd}})
		if len(res.Writes) != 1 {
			t.Fatalf("re-add writes = %v, want 1", res.Writes)
		}
		if _, _, err := tx.Apply(ctx, res, "A"); err != nil {
			return err
		}
		if got := renderChapterCount(t, tx); got != 1 {
			t.Errorf("resurrected chapter did not render: %d chapters", got)
		}

		if _, err := tombstone(); err != nil {
			return err
		}
		stale := &merge.Item{Kind: merge.KindChapter, Key: chapterKey, ParentKey: mangaKey, Version: 1, ModifiedAt: deletedAt - 100, Payload: pbPayload(t, &pb.BackupChapter{Url: "/c", Name: "/c", Read: true})}
		res = merge.Merge(view, merge.Request{DeviceID: "A", Items: []*merge.Item{stale}})
		if len(res.Writes) != 0 {
			t.Fatalf("older re-add wrote: %v", res.Writes)
		}
		if _, _, err := tx.Apply(ctx, res, "A"); err != nil {
			return err
		}
		if got := renderChapterCount(t, tx); got != 0 {
			t.Errorf("older re-add rendered: %d chapters", got)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func pbPayload(t *testing.T, m proto.Message) []byte {
	t.Helper()
	b, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSyncStore_TombstoneKinds(t *testing.T) {
	const (
		mangaKey   = "1|/m"
		chapterKey = "1|/m\x1f/c"
		catKey     = "uid:7"
	)
	mangaItem := &merge.Item{Kind: merge.KindManga, Key: mangaKey, Payload: pbPayload(t, &pb.BackupManga{Source: 1, Url: "/m", Title: "/m"})}

	cases := []struct {
		name    string
		kind    merge.Kind
		key     string
		seed    []*merge.Item
		omitted func(t *testing.T, b *pb.Backup)
	}{
		{
			name: "manga",
			kind: merge.KindManga,
			key:  mangaKey,
			seed: []*merge.Item{mangaItem},
			omitted: func(t *testing.T, b *pb.Backup) {
				if len(b.BackupManga) != 0 {
					t.Errorf("render kept the tombstoned manga: %v", b.BackupManga)
				}
			},
		},
		{
			name: "chapter",
			kind: merge.KindChapter,
			key:  chapterKey,
			seed: []*merge.Item{
				mangaItem,
				{Kind: merge.KindChapter, Key: chapterKey, ParentKey: mangaKey, Payload: pbPayload(t, &pb.BackupChapter{Url: "/c", Name: "/c"})},
			},
			omitted: func(t *testing.T, b *pb.Backup) {
				if len(b.BackupManga) != 1 || len(b.BackupManga[0].Chapters) != 0 {
					t.Errorf("render kept the tombstoned chapter: %v", b.BackupManga)
				}
			},
		},
		{
			name: "category",
			kind: merge.KindCategory,
			key:  catKey,
			seed: []*merge.Item{{Kind: merge.KindCategory, Key: catKey, Name: "Reading", Payload: pbPayload(t, &pb.BackupCategory{Name: "Reading", Uid: 7})}},
			omitted: func(t *testing.T, b *pb.Backup) {
				if len(b.BackupCategories) != 0 {
					t.Errorf("render kept the tombstoned category: %v", b.BackupCategories)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, _ := newTestStore(t)
			ctx := context.Background()

			err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
				if _, _, err := tx.Apply(ctx, write(tc.seed...), "A"); err != nil {
					return err
				}
				seq, _, err := tx.Apply(ctx, &merge.Result{Tombstones: []merge.Tombstone{{Kind: tc.kind, Key: tc.key}}}, "B")
				if err != nil {
					return err
				}
				if seq != 2 {
					t.Errorf("apply seq = %d, want 2 (one increment per Apply)", seq)
				}

				got, err := tx.GetItems(ctx, tc.kind, []string{tc.key})
				if err != nil {
					return err
				}
				it := got[tc.key]
				if it == nil {
					t.Fatalf("%s %s missing after tombstone", tc.kind, tc.key)
				}
				if !it.Deleted || it.Seq != 2 || it.OriginDevice != "B" {
					t.Errorf("tombstoned row = kind=%s key=%s deleted=%v seq=%d origin=%s", it.Kind, it.Key, it.Deleted, it.Seq, it.OriginDevice)
				}
				now := time.Now().Unix()
				if it.ModifiedAt <= 0 || it.ModifiedAt > now || it.ModifiedAt < now-60 {
					t.Errorf("modified_at = %d, want unix seconds near %d", it.ModifiedAt, now)
				}

				since, err := tx.ItemsSince(ctx, 1)
				if err != nil {
					return err
				}
				var seen *merge.Item
				for _, s := range since {
					if s.Kind == tc.kind && s.Key == tc.key {
						seen = s
					}
				}
				if seen == nil || seen.Seq != 2 {
					t.Errorf("ItemsSince(1) = %+v, want the tombstoned row at seq 2", seen)
				}

				all, err := tx.AllItems(ctx)
				if err != nil {
					return err
				}
				b, err := backup.Render(all)
				if err != nil {
					return err
				}
				tc.omitted(t, b)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSyncStore_TombstoneUnknownKeyIsNoop(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(&merge.Item{Kind: merge.KindManga, Key: "1|/m", ModifiedAt: 100, Payload: []byte("m")}), "A"); err != nil {
			return err
		}
		if _, _, err := tx.Apply(ctx, &merge.Result{Tombstones: []merge.Tombstone{{Kind: merge.KindManga, Key: "missing"}}}, "B"); err != nil {
			return err
		}
		all, err := tx.AllItems(ctx)
		if err != nil {
			return err
		}
		if len(all) != 1 || all[0].Deleted || all[0].Seq != 1 || all[0].OriginDevice != "A" || all[0].ModifiedAt != 100 {
			t.Errorf("unknown key tombstone touched rows: %+v", all)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_TombstoneComparesActionTime(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	const (
		mangaKey        = "1|/m"
		writtenAt int64 = 2000
	)

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(&merge.Item{Kind: merge.KindManga, Key: mangaKey, Version: 1, ModifiedAt: writtenAt, Payload: []byte("m")}), "A"); err != nil {
			return err
		}
		row := func(t *testing.T) *merge.Item {
			t.Helper()
			got, err := tx.GetItems(ctx, merge.KindManga, []string{mangaKey})
			if err != nil {
				t.Fatalf("get items: %v", err)
			}
			if got[mangaKey] == nil {
				t.Fatalf("manga %s vanished", mangaKey)
			}
			return got[mangaKey]
		}

		stale := &merge.Result{Tombstones: []merge.Tombstone{{Kind: merge.KindManga, Key: mangaKey, At: writtenAt - 1000}}}
		seq, applied, err := tx.Apply(ctx, stale, "B")
		if err != nil {
			return err
		}
		if seq != 1 || tx.Seq() != 1 {
			t.Errorf("stale tombstone seq = %d tx.seq = %d, want 1", seq, tx.Seq())
		}
		if applied != 0 {
			t.Errorf("stale tombstone applied = %d, want 0", applied)
		}
		if it := row(t); it.Deleted || it.ModifiedAt != writtenAt || it.Seq != 1 || it.OriginDevice != "A" {
			t.Errorf("stale tombstone touched the row: %+v", it)
		}

		fresh := &merge.Result{Tombstones: []merge.Tombstone{{Kind: merge.KindManga, Key: mangaKey, At: writtenAt + 1000}}}
		seq, applied, err = tx.Apply(ctx, fresh, "B")
		if err != nil {
			return err
		}
		if seq != 2 {
			t.Errorf("fresh tombstone seq = %d, want 2", seq)
		}
		if applied != 1 {
			t.Errorf("fresh tombstone applied = %d, want 1", applied)
		}
		if it := row(t); !it.Deleted || it.ModifiedAt != writtenAt+1000 || it.Seq != 2 || it.OriginDevice != "B" {
			t.Errorf("applied tombstone = %+v, want deleted at %d", it, writtenAt+1000)
		}

		retry := &merge.Result{Tombstones: []merge.Tombstone{{Kind: merge.KindManga, Key: mangaKey, At: writtenAt + 1000}}}
		seq, applied, err = tx.Apply(ctx, retry, "C")
		if err != nil {
			return err
		}
		if seq != 3 || applied != 1 {
			t.Errorf("retried tombstone seq = %d applied = %d, want 3 and 1", seq, applied)
		}
		if it := row(t); !it.Deleted || it.ModifiedAt != writtenAt+1000 || it.Seq != 3 || it.OriginDevice != "C" {
			t.Errorf("retried tombstone = %+v", it)
		}

		older := &merge.Result{Tombstones: []merge.Tombstone{{Kind: merge.KindManga, Key: mangaKey, At: writtenAt}}}
		seq, applied, err = tx.Apply(ctx, older, "D")
		if err != nil {
			return err
		}
		if seq != 3 || tx.Seq() != 3 || applied != 0 {
			t.Errorf("older tombstone seq = %d tx.seq = %d applied = %d, want 3 and 0", seq, tx.Seq(), applied)
		}
		if len(older.Tombstones) != 1 {
			t.Errorf("Apply rewrote res.Tombstones = %+v", older.Tombstones)
		}
		if it := row(t); !it.Deleted || it.ModifiedAt != writtenAt+1000 || it.OriginDevice != "C" {
			t.Errorf("older tombstone rewrote the row: %+v", it)
		}

		if _, _, err := tx.Apply(ctx, write(&merge.Item{Kind: merge.KindManga, Key: "1|/untimed", Version: 1, ModifiedAt: time.Now().Unix() + 3600, Payload: []byte("n")}), "A"); err != nil {
			return err
		}
		untimed := &merge.Result{Tombstones: []merge.Tombstone{{Kind: merge.KindManga, Key: "1|/untimed"}}}
		_, applied, err = tx.Apply(ctx, untimed, "B")
		if err != nil {
			return err
		}
		if applied != 1 {
			t.Errorf("untimed tombstone applied = %d, want 1", applied)
		}
		got, err := tx.GetItems(ctx, merge.KindManga, []string{"1|/untimed"})
		if err != nil {
			return err
		}
		if it := got["1|/untimed"]; it == nil || !it.Deleted {
			t.Errorf("untimed tombstone = %+v, want the row deleted as before", it)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_TombstoneTime(t *testing.T) {
	cases := []struct {
		name string
		tb   merge.Tombstone
		now  int64
		want int64
	}{
		{"untimed", merge.Tombstone{}, 5000, 5000},
		{"past", merge.Tombstone{At: 1000}, 5000, 1000},
		{"future", merge.Tombstone{At: 9000}, 5000, 5000},
		{"negative", merge.Tombstone{At: -5}, 5000, -5},
	}
	for _, tc := range cases {
		if got := tombstoneTime(tc.tb, tc.now); got != tc.want {
			t.Errorf("%s: tombstoneTime = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestSyncStore_TombstoneClampsActionTimeToServerClock(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	const (
		aheadKey = "1|/ahead"
		pastKey  = "1|/past"
	)
	now := time.Now().Unix()
	future := now + 3600

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(
			&merge.Item{Kind: merge.KindManga, Key: aheadKey, Version: 1, ModifiedAt: now + 600, Payload: []byte("a")},
			&merge.Item{Kind: merge.KindManga, Key: pastKey, Version: 1, ModifiedAt: now - 1000, Payload: []byte("p")},
		), "A"); err != nil {
			return err
		}

		res := &merge.Result{Tombstones: []merge.Tombstone{
			{Kind: merge.KindManga, Key: aheadKey, At: future},
			{Kind: merge.KindManga, Key: pastKey, At: future},
		}}
		seq, applied, err := tx.Apply(ctx, res, "B")
		if err != nil {
			return err
		}
		if seq != 2 || applied != 1 {
			t.Errorf("seq = %d applied = %d, want 2 and 1", seq, applied)
		}

		got, err := tx.GetItems(ctx, merge.KindManga, []string{aheadKey, pastKey})
		if err != nil {
			return err
		}
		if it := got[aheadKey]; it == nil || it.Deleted || it.ModifiedAt != now+600 {
			t.Errorf("ahead row = %+v, want it untouched at %d", it, now+600)
		}
		it := got[pastKey]
		if it == nil || !it.Deleted {
			t.Fatalf("past row = %+v, want it tombstoned", it)
		}
		if it.ModifiedAt == future || it.ModifiedAt > time.Now().Unix()+2 || it.ModifiedAt < now-5 {
			t.Errorf("tombstone modified_at = %d, want the server clock near %d, not %d", it.ModifiedAt, now, future)
		}

		view := &mergeStore{ctx: ctx, tx: tx}
		readd := merge.Merge(view, merge.Request{DeviceID: "A", Items: []*merge.Item{
			{Kind: merge.KindManga, Key: pastKey, Version: 1, ModifiedAt: now + 60, Payload: []byte("p")},
		}})
		if len(readd.Writes) != 1 {
			t.Fatalf("re-add writes = %v, want the row resurrected despite the deletion", readd.Writes)
		}
		if _, _, err := tx.Apply(ctx, readd, "A"); err != nil {
			return err
		}
		if got, err := tx.GetItems(ctx, merge.KindManga, []string{pastKey}); err != nil {
			return err
		} else if it := got[pastKey]; it == nil || it.Deleted {
			t.Errorf("re-added row = %+v, want it live", it)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_NegativeActionTimeLoses(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(&merge.Item{Kind: merge.KindManga, Key: "1|/m", Version: 1, ModifiedAt: 2000, Payload: []byte("m")}), "A"); err != nil {
			return err
		}
		res := &merge.Result{Tombstones: []merge.Tombstone{{Kind: merge.KindManga, Key: "1|/m", At: -5}}}
		seq, applied, err := tx.Apply(ctx, res, "B")
		if err != nil {
			return err
		}
		if seq != 1 || tx.Seq() != 1 || applied != 0 {
			t.Errorf("negative at: seq = %d tx.seq = %d applied = %d, want 1 and 0", seq, tx.Seq(), applied)
		}
		got, err := tx.GetItems(ctx, merge.KindManga, []string{"1|/m"})
		if err != nil {
			return err
		}
		if it := got["1|/m"]; it == nil || it.Deleted || it.ModifiedAt != 2000 {
			t.Errorf("negative at row = %+v, want it untouched", it)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_NoOpTombstoneKeepsSeq(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(&merge.Item{Kind: merge.KindManga, Key: "1|/m", Payload: []byte("m")}), "A"); err != nil {
			return err
		}
		seq, _, err := tx.Apply(ctx, &merge.Result{Tombstones: []merge.Tombstone{{Kind: merge.KindManga, Key: "missing"}}}, "B")
		if err != nil {
			return err
		}
		if seq != 1 || tx.Seq() != 1 {
			t.Errorf("seq = %d tx.seq = %d, want 1 (no bump for an unmatched tombstone)", seq, tx.Seq())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if tx.Seq() != 1 {
			t.Errorf("reloaded seq = %d, want 1", tx.Seq())
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_MultipleTombstonesBumpSeqOnce(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(
			&merge.Item{Kind: merge.KindManga, Key: "m1", Payload: []byte("a")},
			&merge.Item{Kind: merge.KindManga, Key: "m2", Payload: []byte("b")},
			&merge.Item{Kind: merge.KindSource, Key: "s", Payload: []byte("c")},
		), "A"); err != nil {
			return err
		}
		seq, _, err := tx.Apply(ctx, &merge.Result{Tombstones: []merge.Tombstone{
			{Kind: merge.KindManga, Key: "m1"},
			{Kind: merge.KindManga, Key: "m2"},
			{Kind: merge.KindSource, Key: "s"},
		}}, "B")
		if err != nil {
			return err
		}
		if seq != 2 {
			t.Errorf("seq = %d, want 2 (one increment for the whole call)", seq)
		}
		for _, kind := range []merge.Kind{merge.KindManga, merge.KindSource} {
			keys := []string{"m1", "m2"}
			if kind == merge.KindSource {
				keys = []string{"s"}
			}
			got, err := tx.GetItems(ctx, kind, keys)
			if err != nil {
				return err
			}
			for _, key := range keys {
				it := got[key]
				if it == nil || !it.Deleted || it.Seq != 2 || it.OriginDevice != "B" {
					t.Errorf("%s %s after tombstone = %+v", kind, key, it)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_RenderCacheAndHistory(t *testing.T) {
	store, db := newTestStore(t)
	ctx := context.Background()

	if _, err := db.handler.Exec(`INSERT INTO sync_data (user_api_key, data, data_etag) VALUES ('key1', X'01', 'uuid=old')`); err != nil {
		t.Fatal(err)
	}

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		rc, err := tx.RenderCache(ctx)
		if err != nil {
			return err
		}
		if rc == nil || rc.RenderedSeq != nil || rc.ETag != "uuid=old" {
			t.Errorf("legacy cache = %+v", rc)
		}
		if err := tx.SetRenderCache(ctx, []byte("rendered"), "seq=3", 3); err != nil {
			return err
		}
		rc, _ = tx.RenderCache(ctx)
		if rc == nil || rc.RenderedSeq == nil || *rc.RenderedSeq != 3 || !bytes.Equal(rc.Data, []byte("rendered")) {
			t.Errorf("cache = %+v", rc)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	history, err := store.history.ListHistory(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].ETag != "seq=3" {
		t.Errorf("history = %+v", history)
	}

	insertTestAPIKey(t, db, "key2")
	err = store.Tx(ctx, "key2", func(tx domain.SyncStoreTx) error {
		rc, err := tx.RenderCache(ctx)
		if err != nil || rc != nil {
			t.Errorf("empty cache = %+v, %v", rc, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_RawState(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if st, err := tx.RawState(ctx); err != nil || st != nil {
			t.Errorf("state without a raw blob = %+v, %v", st, err)
		}
		if err := tx.SetRawBlob(ctx, []byte("client bytes"), "uuid=a", 2, true); err != nil {
			return err
		}
		want := domain.RawState{ETag: "uuid=a", Seq: 2, Pending: true}
		if st, err := tx.RawState(ctx); err != nil || st == nil || *st != want {
			t.Errorf("state after a raw write = %+v, %v, want %+v", st, err, want)
		}
		if err := tx.SetRenderCache(ctx, []byte("rendered"), "seq=3", 3); err != nil {
			return err
		}
		if st, err := tx.RawState(ctx); err != nil || st == nil || *st != want {
			t.Errorf("state after a render = %+v, %v, want %+v", st, err, want)
		}
		if err := tx.MarkRawCurrent(ctx, 3); err != nil {
			return err
		}
		want = domain.RawState{ETag: "uuid=a", Seq: 3}
		if st, err := tx.RawState(ctx); err != nil || st == nil || *st != want {
			t.Errorf("state after marking current = %+v, %v, want %+v", st, err, want)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_RenderState(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if st, err := tx.RenderState(ctx); err != nil || st != nil {
			t.Errorf("state without a row = %+v, %v", st, err)
		}
		if err := tx.SetRawBlob(ctx, []byte("client bytes"), "uuid=a", 2, true); err != nil {
			return err
		}
		if st, err := tx.RenderState(ctx); err != nil || st == nil || st.RenderedSeq != nil {
			t.Errorf("state with only a raw blob = %+v, %v, want no rendered seq", st, err)
		}
		if err := tx.SetRenderCache(ctx, []byte("rendered"), "seq=3", 3); err != nil {
			return err
		}
		st, err := tx.RenderState(ctx)
		if err != nil || st == nil || st.ETag != "seq=3" || st.RenderedSeq == nil || *st.RenderedSeq != 3 {
			t.Errorf("state after a render = %+v, %v, want seq=3 rendered at 3", st, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_RawBlob(t *testing.T) {
	store, db := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		raw, err := tx.RawBlob(ctx)
		if err != nil || raw != nil {
			t.Errorf("empty raw blob = %+v, %v", raw, err)
		}
		if err := tx.SetRawBlob(ctx, []byte("client bytes"), "uuid=a", 2, true); err != nil {
			return err
		}
		raw, err = tx.RawBlob(ctx)
		if err != nil {
			return err
		}
		if raw == nil || !bytes.Equal(raw.Data, []byte("client bytes")) || raw.ETag != "uuid=a" || raw.Seq != 2 || !raw.Pending {
			t.Errorf("raw blob = %+v", raw)
		}

		if err := tx.SetRenderCache(ctx, []byte("rendered"), "seq=3", 3); err != nil {
			return err
		}
		raw, _ = tx.RawBlob(ctx)
		if raw == nil || !bytes.Equal(raw.Data, []byte("client bytes")) || raw.Seq != 2 {
			t.Errorf("raw blob after render = %+v", raw)
		}
		if err := tx.SetRawBlob(ctx, []byte("newer"), "uuid=b", 4, true); err != nil {
			return err
		}
		rc, _ := tx.RenderCache(ctx)
		if rc == nil || !bytes.Equal(rc.Data, []byte("rendered")) || *rc.RenderedSeq != 3 {
			t.Errorf("render cache after raw write = %+v", rc)
		}

		if err := tx.MarkRawCurrent(ctx, 9); err != nil {
			return err
		}
		raw, _ = tx.RawBlob(ctx)
		if raw == nil || raw.Seq != 9 || raw.Pending || !bytes.Equal(raw.Data, []byte("newer")) {
			t.Errorf("raw blob after mark = %+v", raw)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	history, err := store.history.ListHistory(ctx, "key1")
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 3 || history[0].ETag != "uuid=b" {
		t.Errorf("history = %+v", history)
	}

	insertTestAPIKey(t, db, "key2")
	err = store.Tx(ctx, "key2", func(tx domain.SyncStoreTx) error {
		if err := tx.SetRenderCache(ctx, []byte("r"), "seq=1", 1); err != nil {
			return err
		}
		raw, err := tx.RawBlob(ctx)
		if err != nil || raw != nil {
			t.Errorf("render-only raw blob = %+v, %v", raw, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_DeviceCursor(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if err := tx.SetDeviceCursor(ctx, domain.DeviceCursor{Device: domain.DeviceInfo{ID: "d1", Name: "Phone"}, Cursor: 4, Protocol: "v2"}); err != nil {
			return err
		}
		return tx.SetDeviceCursor(ctx, domain.DeviceCursor{Device: domain.DeviceInfo{ID: "d1"}, Cursor: 5, Protocol: "v2"})
	})
	if err != nil {
		t.Fatal(err)
	}
	var name, protocol string
	var cursor int64
	if err := store.db.handler.QueryRow(`SELECT device_name, last_cursor, protocol FROM sync_device WHERE user_api_key = 'key1' AND device_id = 'd1'`).Scan(&name, &cursor, &protocol); err != nil {
		t.Fatal(err)
	}
	if name != "Phone" || cursor != 5 || protocol != "v2" {
		t.Errorf("device = %s %d %s", name, cursor, protocol)
	}
}

func TestSyncStore_RollbackOnError(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(&merge.Item{Kind: merge.KindManga, Key: "1|/m", Payload: []byte("m")}), "A"); err != nil {
			return err
		}
		return fmt.Errorf("boom")
	})
	if err == nil {
		t.Fatal("error swallowed")
	}
	store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if tx.Exists() || tx.Seq() != 0 {
			t.Errorf("rolled back tx left state exists=%v seq=%d", tx.Exists(), tx.Seq())
		}
		return nil
	})
}

func TestSyncStore_LargeBatch(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	var items []*merge.Item
	for i := 0; i < 1234; i++ {
		items = append(items, &merge.Item{Kind: merge.KindChapter, Key: fmt.Sprintf("1|/m\x1f/c%d", i), ParentKey: "1|/m", Payload: []byte{byte(i)}})
	}
	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(items...), "A"); err != nil {
			return err
		}
		keys := make([]string, 0, len(items))
		for _, it := range items {
			keys = append(keys, it.Key)
		}
		got, err := tx.GetItems(ctx, merge.KindChapter, keys)
		if err != nil {
			return err
		}
		if len(got) != len(items) {
			t.Errorf("got %d of %d", len(got), len(items))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_KindQueries(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(
			&merge.Item{Kind: merge.KindManga, Key: "1|/a", Payload: []byte("a")},
			&merge.Item{Kind: merge.KindManga, Key: "1|/b", Payload: []byte("b")},
			&merge.Item{Kind: merge.KindChapter, Key: "1|/a\x1f/c", ParentKey: "1|/a", Payload: []byte("c")},
		), "A"); err != nil {
			return err
		}
		for kind, want := range map[merge.Kind]int{merge.KindManga: 2, merge.KindChapter: 1, merge.KindCategory: 0} {
			n, err := tx.CountOfKind(ctx, kind)
			if err != nil {
				return err
			}
			items, err := tx.ItemsOfKind(ctx, kind)
			if err != nil {
				return err
			}
			if n != want || len(items) != want {
				t.Errorf("%s: count=%d items=%d, want %d", kind, n, len(items), want)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_ChildrenOfIncludesHistory(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(
			&merge.Item{Kind: merge.KindManga, Key: "1|/a", Payload: []byte("a")},
			&merge.Item{Kind: merge.KindManga, Key: "1|/b", Payload: []byte("b")},
			&merge.Item{Kind: merge.KindChapter, Key: "1|/a\x1f/c", ParentKey: "1|/a", Payload: []byte("c")},
			&merge.Item{Kind: merge.KindHistory, Key: "1|/a\x1f/c", ParentKey: "1|/a", Payload: []byte("h1")},
			&merge.Item{Kind: merge.KindHistory, Key: "1|/a\x1f/d", ParentKey: "1|/a", Payload: []byte("h2")},
			&merge.Item{Kind: merge.KindHistory, Key: "1|/b\x1f/c", ParentKey: "1|/b", Payload: []byte("h3")},
			&merge.Item{Kind: merge.KindSource, Key: "1", Payload: []byte("s")},
		), "A"); err != nil {
			return err
		}

		got, err := tx.ChildrenOf(ctx, []string{"1|/a"})
		if err != nil {
			return err
		}
		kinds := map[merge.Kind][]string{}
		for _, it := range got {
			kinds[it.Kind] = append(kinds[it.Kind], it.Key)
		}
		slices.Sort(kinds[merge.KindChapter])
		slices.Sort(kinds[merge.KindHistory])
		if !slices.Equal(kinds[merge.KindChapter], []string{"1|/a\x1f/c"}) {
			t.Errorf("chapters = %v, want the one chapter of 1|/a", kinds[merge.KindChapter])
		}
		if !slices.Equal(kinds[merge.KindHistory], []string{"1|/a\x1f/c", "1|/a\x1f/d"}) {
			t.Errorf("history = %v, want both history entries of 1|/a and none of 1|/b", kinds[merge.KindHistory])
		}
		if len(kinds) != 2 {
			t.Errorf("children kinds = %v, want chapter and history only", kinds)
		}

		var many []*merge.Item
		parents := make([]string, 0, sqlBatchSize+100)
		for i := 0; i < sqlBatchSize+100; i++ {
			key := fmt.Sprintf("1|/p%d", i)
			parents = append(parents, key)
			many = append(many,
				&merge.Item{Kind: merge.KindChapter, Key: key + "\x1f/c", ParentKey: key, Payload: []byte("c")},
				&merge.Item{Kind: merge.KindHistory, Key: key + "\x1f/c", ParentKey: key, Payload: []byte("h")},
			)
		}
		if _, _, err := tx.Apply(ctx, write(many...), "A"); err != nil {
			return err
		}
		chunked, err := tx.ChildrenOf(ctx, parents)
		if err != nil {
			return err
		}
		if len(chunked) != 2*len(parents) {
			t.Errorf("chunked children = %d, want %d", len(chunked), 2*len(parents))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_ReadTxDoesNotWaitForWriters(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(&merge.Item{Kind: merge.KindManga, Key: "1|/m", Payload: []byte("m")}), "A"); err != nil {
			return err
		}
		return tx.SetRawBlob(ctx, []byte("raw"), "uuid=a", 1, true)
	})
	if err != nil {
		t.Fatal(err)
	}

	release := make(chan struct{})
	writing := make(chan struct{})
	go func() {
		_ = store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
			close(writing)
			<-release
			return nil
		})
	}()
	<-writing
	defer close(release)

	readCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	err = store.ReadTx(readCtx, "key1", func(tx domain.SyncStoreReader) error {
		raw, err := tx.RawBlob(readCtx)
		if err != nil {
			return err
		}
		if !tx.Exists() || tx.Seq() != 1 || raw == nil || !raw.Pending || raw.Seq != 1 {
			t.Errorf("read tx state: exists=%v seq=%d raw=%+v", tx.Exists(), tx.Seq(), raw)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("read tx while a writer holds the store: %v", err)
	}
}

func TestSyncStore_ClientKindsStoreTombstoneAndQueryApart(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(
			&merge.Item{Kind: merge.KindManga, Key: "1|/m", Payload: []byte("m")},
			&merge.Item{Kind: merge.KindExtra, Key: merge.ExtraItemKey, Payload: []byte("x")},
			&merge.Item{Kind: "source_category", Key: "uid:1", Version: 3, ModifiedAt: 100, Payload: []byte("one")},
			&merge.Item{Kind: "source_category", Key: "uid:2", Payload: []byte{}},
			&merge.Item{Kind: "note", Key: "k", Payload: []byte("n")},
		), "A"); err != nil {
			return err
		}
		if _, applied, err := tx.Apply(ctx, &merge.Result{Tombstones: []merge.Tombstone{{Kind: "note", Key: "k", At: 100}}}, "B"); err != nil || applied != 1 {
			t.Errorf("tombstone applied=%d err=%v", applied, err)
		}

		items, err := tx.ItemsOfCustomKinds(ctx)
		if err != nil {
			return err
		}
		got := map[string]*merge.Item{}
		for _, it := range items {
			got[string(it.Kind)+" "+it.Key] = it
		}
		if len(got) != 3 {
			t.Fatalf("custom items = %d, want the three client rows and none of the built-in ones: %+v", len(got), got)
		}
		if it := got["source_category uid:1"]; it == nil || it.Version != 3 || it.ModifiedAt != 100 || string(it.Payload) != "one" || it.Deleted {
			t.Errorf("uid:1 = %+v", it)
		}
		if it := got["source_category uid:2"]; it == nil || len(it.Payload) != 0 {
			t.Errorf("an empty payload must be stored and read back: %+v", it)
		}
		if it := got["note k"]; it == nil || !it.Deleted || it.OriginDevice != "B" || it.Seq != 2 {
			t.Errorf("tombstoned note = %+v", it)
		}

		n, err := tx.CountOfKind(ctx, "source_category")
		if err != nil || n != 2 {
			t.Errorf("CountOfKind = %d, %v; want 2", n, err)
		}
		since, err := tx.ItemsSince(ctx, 1)
		if err != nil || len(since) != 1 || since[0].Key != "k" {
			t.Errorf("ItemsSince(1) = %+v, %v; want only the tombstone", since, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

type statementCounter struct {
	driver.Driver
	count *atomic.Int64
}

func (d statementCounter) Open(name string) (driver.Conn, error) {
	conn, err := d.Driver.Open(name)
	return statementCountingConn{Conn: conn, count: d.count}, err
}

type statementCountingConn struct {
	driver.Conn
	count *atomic.Int64
}

func (c statementCountingConn) Prepare(query string) (driver.Stmt, error) {
	c.count.Add(1)
	return c.Conn.Prepare(query)
}

func countStatements(t *testing.T, db *DB) *atomic.Int64 {
	t.Helper()
	count := &atomic.Int64{}
	name := "sqlite-counting-" + t.Name()
	sql.Register(name, statementCounter{Driver: db.handler.Driver(), count: count})
	counted, err := sql.Open(name, sqliteDSN(db.DSN, sqliteSynchronousWAL))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = counted.Close() })
	db.handler = counted
	return count
}

func mixedKeys(clientKinds, keysPerKind int) map[merge.Kind][]string {
	keys := map[merge.Kind][]string{
		merge.KindManga:   {"1|/a", "1|/missing"},
		merge.KindChapter: {"1|/a\x1f/c1"},
	}
	for i := range clientKinds {
		kind := merge.Kind(fmt.Sprintf("kind%04d", i))
		for j := range keysPerKind {
			keys[kind] = append(keys[kind], fmt.Sprintf("k%d", j))
		}
	}
	return keys
}

func TestSyncStore_ItemsByKeysFindsTheSameRowsAsPerKindLookups(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()
	seeded := []*merge.Item{
		{Kind: merge.KindManga, Key: "1|/a", Payload: []byte("a")},
		{Kind: merge.KindChapter, Key: "1|/a\x1f/c1", ParentKey: "1|/a", Payload: []byte("c")},
		{Kind: merge.KindChapter, Key: "1|/a\x1f/other", ParentKey: "1|/a", Payload: []byte("o")},
		{Kind: "kind0001", Key: "k0", Version: 2, Payload: []byte("live")},
		{Kind: "kind0001", Key: "k1", Payload: []byte("same key, other row")},
		{Kind: "kind0002", Key: "k0", Payload: []byte("same key, other kind")},
		{Kind: "kind0002", Key: "unrequested", Payload: []byte("x")},
		{Kind: "kind0003", Key: "k0", Payload: []byte("to delete")},
	}
	wanted := map[merge.Kind][]string{
		merge.KindManga:   {"1|/a", "1|/missing"},
		merge.KindChapter: {"1|/a\x1f/c1"},
		"kind0001":        {"k0", "k1", "k1", "absent"},
		"kind0002":        {"k0"},
		"kind0003":        {"k0"},
		"kind0004":        {"k0"},
	}

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(seeded...), "A"); err != nil {
			return err
		}
		if _, _, err := tx.Apply(ctx, &merge.Result{Tombstones: []merge.Tombstone{{Kind: "kind0003", Key: "k0"}}}, "B"); err != nil {
			return err
		}

		got, err := tx.ItemsByKeys(ctx, wanted)
		if err != nil {
			return err
		}
		var want []*merge.Item
		for kind, keys := range wanted {
			found, err := tx.GetItems(ctx, kind, keys)
			if err != nil {
				return err
			}
			for _, it := range found {
				want = append(want, it)
			}
		}

		order := func(a, b *merge.Item) int {
			return cmp.Or(strings.Compare(string(a.Kind), string(b.Kind)), strings.Compare(a.Key, b.Key))
		}
		slices.SortFunc(got, order)
		slices.SortFunc(want, order)
		if !slices.EqualFunc(got, want, func(a, b *merge.Item) bool { return reflect.DeepEqual(a, b) }) {
			t.Errorf("ItemsByKeys = %+v\nwant %+v", got, want)
		}
		if len(got) != 6 || !slices.ContainsFunc(got, func(it *merge.Item) bool { return it.Kind == "kind0003" && it.Deleted }) {
			t.Errorf("rows = %d, want the six requested rows that exist, tombstone included", len(got))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_ItemsByKeysIssuesAFixedNumberOfStatements(t *testing.T) {
	tests := []struct {
		name        string
		clientKinds int
		keysPerKind int
		maxQueries  int64
	}{
		{"one query for a few kinds", 3, 2, 1},
		{"2000 kinds with one key each", 2000, 1, 12},
		{"one kind with 3000 keys", 1, 3000, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, db := newTestStore(t)
			ctx := context.Background()
			statements := countStatements(t, db)

			err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
				before := statements.Load()
				if _, err := tx.ItemsByKeys(ctx, mixedKeys(tt.clientKinds, tt.keysPerKind)); err != nil {
					return err
				}
				if used := statements.Load() - before; used > tt.maxQueries {
					t.Errorf("ItemsByKeys issued %d statements, want at most %d", used, tt.maxQueries)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBatchKeysCoversEveryPairOnceWithinTheBounds(t *testing.T) {
	keys := mixedKeys(700, 3)
	keys["wide"] = make([]string, 2500)
	for i := range keys["wide"] {
		keys["wide"][i] = fmt.Sprintf("w%d", i)
	}

	batches := batchKeys(keys)

	seen := map[[2]string]int{}
	for _, batch := range batches {
		params, groups := 0, len(batch)
		for _, group := range batch {
			params += 1 + len(group.keys)
			for _, key := range group.keys {
				seen[[2]string{string(group.kind), key}]++
			}
		}
		if params > maxLookupParams || groups > maxLookupKinds {
			t.Errorf("batch holds %d parameters in %d kind groups, limits %d and %d", params, groups, maxLookupParams, maxLookupKinds)
		}
	}
	for kind, ks := range keys {
		for _, key := range ks {
			if seen[[2]string{string(kind), key}] != 1 {
				t.Fatalf("(%s, %s) covered %d times, want once", kind, key, seen[[2]string{string(kind), key}])
			}
		}
	}
}
