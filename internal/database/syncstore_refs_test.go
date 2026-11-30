package database

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
)

func seedRefsLibrary(t *testing.T, store *SyncStoreRepo) {
	t.Helper()
	ctx := context.Background()
	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(
			&merge.Item{Kind: merge.KindManga, Key: "1|/a", Payload: []byte("a")},
			&merge.Item{Kind: merge.KindManga, Key: "1|/b", Payload: []byte("b")},
			&merge.Item{Kind: merge.KindChapter, Key: "1|/a\x1f/c1", ParentKey: "1|/a", Payload: []byte("c")},
			&merge.Item{Kind: merge.KindChapter, Key: "1|/a\x1f/c2", ParentKey: "1|/a", Payload: []byte("c")},
			&merge.Item{Kind: merge.KindHistory, Key: "1|/a\x1f/c1", ParentKey: "1|/a", Payload: []byte("h")},
			&merge.Item{Kind: merge.KindChapter, Key: "1|/b\x1f/c1", ParentKey: "1|/b", Payload: []byte("c")},
			&merge.Item{Kind: merge.KindSource, Key: "1", Payload: []byte("s")},
		), "A"); err != nil {
			return err
		}
		tombstones := &merge.Result{Tombstones: []merge.Tombstone{
			{Kind: merge.KindChapter, Key: "1|/a\x1f/c2"},
			{Kind: merge.KindManga, Key: "1|/b"},
		}}
		_, _, err := tx.Apply(ctx, tombstones, "B")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_CountLiveOfKindSkipsTombstones(t *testing.T) {
	store, _ := newTestStore(t)
	seedRefsLibrary(t, store)

	err := store.ReadTx(context.Background(), "key1", func(tx domain.SyncStoreReader) error {
		live, err := tx.CountLiveOfKind(context.Background(), merge.KindChapter)
		if err != nil {
			return err
		}
		all, err := tx.CountOfKind(context.Background(), merge.KindChapter)
		if err != nil {
			return err
		}
		if live != 2 || all != 3 {
			t.Errorf("live chapters = %d, all chapters = %d, want 2 and 3", live, all)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSyncStore_ItemRefsOfKindListsKeysWithSeqAndDeletedFlag(t *testing.T) {
	store, _ := newTestStore(t)
	seedRefsLibrary(t, store)

	var got []domain.ItemRef
	err := store.ReadTx(context.Background(), "key1", func(tx domain.SyncStoreReader) error {
		var err error
		got, err = tx.ItemRefsOfKind(context.Background(), merge.KindManga)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	slices.SortFunc(got, func(a, b domain.ItemRef) int { return strings.Compare(a.Key, b.Key) })
	want := []domain.ItemRef{
		{Kind: merge.KindManga, Key: "1|/a", Seq: 1},
		{Kind: merge.KindManga, Key: "1|/b", Seq: 2, Deleted: true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("manga refs = %+v, want %+v", got, want)
	}
}

func TestSyncStore_ChildRefsOfListsChaptersAndHistoryOfTheGivenManga(t *testing.T) {
	store, _ := newTestStore(t)
	seedRefsLibrary(t, store)

	var got []domain.ItemRef
	err := store.ReadTx(context.Background(), "key1", func(tx domain.SyncStoreReader) error {
		var err error
		got, err = tx.ChildRefsOf(context.Background(), []string{"1|/a"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	slices.SortFunc(got, func(a, b domain.ItemRef) int {
		if c := strings.Compare(string(a.Kind), string(b.Kind)); c != 0 {
			return c
		}
		return strings.Compare(a.Key, b.Key)
	})
	want := []domain.ItemRef{
		{Kind: merge.KindChapter, Key: "1|/a\x1f/c1", ParentKey: "1|/a", Seq: 1},
		{Kind: merge.KindChapter, Key: "1|/a\x1f/c2", ParentKey: "1|/a", Seq: 2, Deleted: true},
		{Kind: merge.KindHistory, Key: "1|/a\x1f/c1", ParentKey: "1|/a", Seq: 1},
	}
	if !slices.Equal(got, want) {
		t.Errorf("child refs = %+v, want %+v", got, want)
	}
}

func TestSyncStore_ChildRefsOfBatchesLargeKeyLists(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()
	var items []*merge.Item
	parents := make([]string, 0, sqlBatchSize+100)
	for i := 0; i < sqlBatchSize+100; i++ {
		key := fmt.Sprintf("1|/p%d", i)
		parents = append(parents, key)
		items = append(items, &merge.Item{Kind: merge.KindChapter, Key: key + "\x1f/c", ParentKey: key, Payload: []byte("c")})
	}

	err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if _, _, err := tx.Apply(ctx, write(items...), "A"); err != nil {
			return err
		}
		got, err := tx.ChildRefsOf(ctx, parents)
		if err != nil {
			return err
		}
		if len(got) != len(parents) {
			t.Errorf("child refs = %d, want %d", len(got), len(parents))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
