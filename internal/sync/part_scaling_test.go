package sync

import (
	"context"
	"fmt"
	gosync "sync"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
)

const partGuardCount = 4

type partReadGuard struct {
	domain.SyncStore
	part Part

	mu         gosync.Mutex
	reads      int
	violations []string
}

func (g *partReadGuard) violate(format string, args ...any) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.violations = append(g.violations, fmt.Sprintf(format, args...))
}

func (g *partReadGuard) read(items ...*merge.Item) {
	g.mu.Lock()
	g.reads += len(items)
	g.mu.Unlock()
	for _, it := range items {
		if !g.allows(it) {
			g.violate("read %s %q outside part %s", it.Kind, it.Key, g.part)
		}
	}
}

func (g *partReadGuard) allows(it *merge.Item) bool {
	switch {
	case it.Kind == merge.KindManga:
		return g.part.contains(it.Key)
	case it.Kind == merge.KindChapter || it.Kind == merge.KindHistory:
		return g.part.contains(it.ParentKey)
	case it.Kind == merge.KindCategory:
		return true
	default:
		return g.part.Index == 0
	}
}

func (g *partReadGuard) ReadTx(ctx context.Context, apiKey string, fn func(tx domain.SyncStoreReader) error) error {
	return g.SyncStore.ReadTx(ctx, apiKey, func(tx domain.SyncStoreReader) error {
		return fn(&guardedReader{SyncStoreReader: tx, guard: g})
	})
}

type guardedReader struct {
	domain.SyncStoreReader
	guard *partReadGuard
}

func (r *guardedReader) GetItems(ctx context.Context, kind merge.Kind, keys []string) (map[string]*merge.Item, error) {
	found, err := r.SyncStoreReader.GetItems(ctx, kind, keys)
	for _, it := range found {
		r.guard.read(it)
	}
	return found, err
}

func (r *guardedReader) ChildrenOf(ctx context.Context, mangaKeys []string) ([]*merge.Item, error) {
	found, err := r.SyncStoreReader.ChildrenOf(ctx, mangaKeys)
	r.guard.read(found...)
	return found, err
}

func (r *guardedReader) ItemsByKeys(ctx context.Context, keys map[merge.Kind][]string) ([]*merge.Item, error) {
	found, err := r.SyncStoreReader.ItemsByKeys(ctx, keys)
	r.guard.read(found...)
	return found, err
}

func (r *guardedReader) ItemsOfKind(ctx context.Context, kind merge.Kind) ([]*merge.Item, error) {
	found, err := r.SyncStoreReader.ItemsOfKind(ctx, kind)
	r.guard.read(found...)
	return found, err
}

func (r *guardedReader) AllItems(ctx context.Context) ([]*merge.Item, error) {
	r.guard.violate("AllItems called")
	return r.SyncStoreReader.AllItems(ctx)
}

func (r *guardedReader) ItemsSince(ctx context.Context, seq int64) ([]*merge.Item, error) {
	r.guard.violate("ItemsSince called")
	return r.SyncStoreReader.ItemsSince(ctx, seq)
}

func (r *guardedReader) LiveItemRefsOfKind(ctx context.Context, kind merge.Kind) ([]domain.ItemRef, error) {
	if kind != merge.KindManga {
		r.guard.violate("refs of every %s listed", kind)
	}
	return r.SyncStoreReader.LiveItemRefsOfKind(ctx, kind)
}

func (r *guardedReader) ChildRefsOf(ctx context.Context, mangaKeys []string) ([]domain.ItemRef, error) {
	for _, key := range mangaKeys {
		if !r.guard.part.contains(key) {
			r.guard.violate("child refs of %q outside part %s", key, r.guard.part)
		}
	}
	return r.SyncStoreReader.ChildRefsOf(ctx, mangaKeys)
}

func TestPartScaling_APartRequestReadsNoPayloadOutsideItsPart(t *testing.T) {
	lib := benchBackup(guardLibrarySize, guardChaptersPerManga)
	missing := lib.BackupManga[0]

	scenarios := []struct {
		name string
		body func(part Part) *pb.Backup
	}{
		{name: "in sync", body: func(part Part) *pb.Backup { return bodyForPart(lib, part) }},
		{name: "a manga missing from the body", body: func(part Part) *pb.Backup { return bodyForPart(withoutManga(lib, missing), part) }},
		{name: "an empty body", body: func(Part) *pb.Backup { return &pb.Backup{} }},
	}
	for _, sc := range scenarios {
		for _, index := range []int{0, 1, partGuardCount - 1} {
			part := Part{Index: index, Count: partGuardCount}
			t.Run(fmt.Sprintf("%s part %s", sc.name, part), func(t *testing.T) {
				svc, cursor := seededByParts(t, lib, partGuardCount)
				guard := &partReadGuard{SyncStore: svc.store, part: part}
				svc.store = guard

				syncPart(t, svc, "B", cursor, part, sc.body(part))

				if guard.reads == 0 {
					t.Error("guard saw no item reads, want it wired into the merge")
				}
				for _, violation := range guard.violations {
					t.Error(violation)
				}
			})
		}
	}
}
