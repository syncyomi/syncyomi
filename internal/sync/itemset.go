package sync

import (
	"context"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
)

type itemSet map[merge.Kind]map[string]*merge.Item

func (s itemSet) add(it *merge.Item) {
	if s[it.Kind] == nil {
		s[it.Kind] = map[string]*merge.Item{}
	}
	s[it.Kind][it.Key] = it
}

func (s itemSet) has(kind merge.Kind, key string) bool {
	return s[kind][key] != nil
}

func (s itemSet) render(ctx context.Context, tx domain.SyncStoreReader) (*pb.Backup, error) {
	if err := s.completeFamilies(ctx, tx); err != nil {
		return nil, err
	}
	var items []*merge.Item
	for _, byKey := range s {
		for _, it := range byKey {
			items = append(items, it)
		}
	}
	out, err := backup.Render(items)
	if err != nil {
		return nil, err
	}
	out.Deletions = backup.DeletedItems(items)
	return out, nil
}

func (s itemSet) completeFamilies(ctx context.Context, tx domain.SyncStoreReader) error {
	var parents []string
	for _, kind := range []merge.Kind{merge.KindChapter, merge.KindHistory} {
		for _, child := range s[kind] {
			if !s.has(merge.KindManga, child.ParentKey) {
				parents = append(parents, child.ParentKey)
			}
		}
	}
	if len(parents) > 0 {
		mangas, err := tx.GetItems(ctx, merge.KindManga, parents)
		if err != nil {
			return err
		}
		for _, m := range mangas {
			s.add(m)
		}
	}
	if len(s[merge.KindManga]) == 0 {
		return nil
	}
	keys := make([]string, 0, len(s[merge.KindManga]))
	for key := range s[merge.KindManga] {
		keys = append(keys, key)
	}
	children, err := tx.ChildrenOf(ctx, keys)
	if err != nil {
		return err
	}
	for _, child := range children {
		s.add(child)
	}
	return nil
}
