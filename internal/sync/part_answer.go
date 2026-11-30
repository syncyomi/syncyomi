package sync

import (
	"context"
	"fmt"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/proto"
)

type keySet map[merge.Kind]map[string]struct{}

func indexKeys(items []*merge.Item) keySet {
	keys := keySet{}
	for _, it := range items {
		if keys[it.Kind] == nil {
			keys[it.Kind] = map[string]struct{}{}
		}
		keys[it.Kind][it.Key] = struct{}{}
	}
	return keys
}

func (k keySet) has(kind merge.Kind, key string) bool {
	_, ok := k[kind][key]
	return ok
}

func checkMangaInPart(part Part, items []*merge.Item) error {
	for _, it := range items {
		if it.Kind == merge.KindManga && !part.Contains(it.Key) {
			return fmt.Errorf("%w %s", ErrMangaOutsidePart, part)
		}
	}
	return nil
}

type partQuery struct {
	part    Part
	cursor  int64
	device  string
	body    keySet
	applied *merge.Result
}

type partMember struct {
	ref        domain.ItemRef
	inBody     bool
	changedSeq int64
	lacksChild bool
}

func (s *service) partAnswer(ctx context.Context, tx domain.SyncStoreReader, q partQuery) (*pb.Backup, bool, error) {
	want := itemSet{}
	changed := q.applied.ChangedForClient

	categories, err := tx.Categories(ctx)
	if err != nil {
		return nil, false, err
	}
	for _, c := range categories {
		if !c.Deleted {
			want.add(c)
		}
		if c.Seq > q.cursor && c.OriginDevice != q.device {
			changed = true
		}
	}

	if len(q.applied.ReturnKeys) > 0 {
		returned, err := tx.ItemsByKeys(ctx, q.applied.ReturnKeys)
		if err != nil {
			return nil, false, err
		}
		for _, it := range returned {
			want.add(it)
		}
	}

	members, err := s.partMembers(ctx, tx, q)
	if err != nil {
		return nil, false, err
	}
	if err := addMissingManga(ctx, tx, q, members, want); err != nil {
		return nil, false, err
	}

	if q.part.Index == 0 {
		if err := addMissingSettings(ctx, tx, q.body, want); err != nil {
			return nil, false, err
		}
	}

	out, err := want.render(ctx, tx)
	if err != nil {
		return nil, false, err
	}
	return out, changed || carriesMoreThanCategories(want), nil
}

func carriesMoreThanCategories(want itemSet) bool {
	for kind, byKey := range want {
		if kind != merge.KindCategory && len(byKey) > 0 {
			return true
		}
	}
	return false
}

func (s *service) partMembers(ctx context.Context, tx domain.SyncStoreReader, q partQuery) (map[string]*partMember, error) {
	refs, err := tx.ItemRefsOfKind(ctx, merge.KindManga)
	if err != nil {
		return nil, err
	}
	members := map[string]*partMember{}
	var keys []string
	for _, ref := range refs {
		if ref.Deleted || !q.part.Contains(ref.Key) {
			continue
		}
		members[ref.Key] = &partMember{ref: ref, inBody: q.body.has(merge.KindManga, ref.Key), changedSeq: ref.Seq}
		keys = append(keys, ref.Key)
	}

	children, err := tx.ChildRefsOf(ctx, keys)
	if err != nil {
		return nil, err
	}
	for _, child := range children {
		member := members[child.ParentKey]
		member.changedSeq = max(member.changedSeq, child.Seq)
		if !child.Deleted && !q.body.has(child.Kind, child.Key) {
			member.lacksChild = true
		}
	}
	return members, nil
}

func addMissingManga(ctx context.Context, tx domain.SyncStoreReader, q partQuery, members map[string]*partMember, want itemSet) error {
	var keys []string
	for key, member := range members {
		if member.inBody && member.lacksChild || !member.inBody {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	stored, err := tx.GetItems(ctx, merge.KindManga, keys)
	if err != nil {
		return err
	}
	for key, it := range stored {
		member := members[key]
		if member.inBody || member.changedSeq > q.cursor {
			want.add(it)
			continue
		}
		favorite, err := isFavoritePayload(it.Payload)
		if err != nil {
			return err
		}
		if favorite {
			want.add(it)
		}
	}
	return nil
}

func isFavoritePayload(payload []byte) (bool, error) {
	var m pb.BackupManga
	if err := proto.Unmarshal(payload, &m); err != nil {
		return false, fmt.Errorf("decode manga: %w", err)
	}
	return backup.IsFavorite(&m), nil
}

func addMissingSettings(ctx context.Context, tx domain.SyncStoreReader, body keySet, want itemSet) error {
	for _, kind := range merge.SectionKinds {
		stored, err := tx.ItemsOfKind(ctx, kind)
		if err != nil {
			return err
		}
		for _, it := range stored {
			if !it.Deleted && !body.has(kind, it.Key) {
				want.add(it)
			}
		}
	}
	return nil
}
