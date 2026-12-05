package sync

import (
	"context"
	"fmt"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
)

func checkMangaInPart(part Part, items []*merge.Item) error {
	for _, it := range items {
		if it.Kind == merge.KindManga && !part.contains(it.Key) {
			return fmt.Errorf("%w %s", ErrMangaOutsidePart, part)
		}
	}
	return nil
}

type partQuery struct {
	part    Part
	cursor  int64
	device  string
	body    itemSet
	applied *merge.Result
}

type partMember struct {
	inBody     bool
	changedSeq int64
	lacksChild bool
}

func (m *partMember) needsStored() bool {
	return !m.inBody || m.lacksChild
}

func partAnswer(ctx context.Context, tx domain.SyncStoreReader, q partQuery) (*pb.Backup, bool, error) {
	want := itemSet{}
	changed := q.applied.ChangedForClient

	categories, err := tx.Categories(ctx)
	if err != nil {
		return nil, false, err
	}
	for _, c := range categories {
		want.addLiveCategory(c)
		if changedByAnotherDevice(c, q.cursor, q.device) {
			changed = true
		}
	}

	if err := want.addReturned(ctx, tx, q.applied); err != nil {
		return nil, false, err
	}

	members, err := partMembers(ctx, tx, q)
	if err != nil {
		return nil, false, err
	}
	if err := addMissingManga(ctx, tx, q, members, want); err != nil {
		return nil, false, err
	}

	if q.part.Index == 0 {
		if err := addSettings(ctx, tx, q, want); err != nil {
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

func partMembers(ctx context.Context, tx domain.SyncStoreReader, q partQuery) (map[string]*partMember, error) {
	refs, err := tx.LiveItemRefsOfKind(ctx, merge.KindManga)
	if err != nil {
		return nil, err
	}
	members := map[string]*partMember{}
	var keys []string
	for _, ref := range refs {
		if !q.part.contains(ref.Key) {
			continue
		}
		members[ref.Key] = &partMember{inBody: q.body.has(merge.KindManga, ref.Key), changedSeq: ref.Seq}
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
		if member.needsStored() {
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
		favorite, err := backup.IsFavoritePayload(it.Payload)
		if err != nil {
			return err
		}
		if favorite {
			want.add(it)
		}
	}
	return nil
}

func addSettings(ctx context.Context, tx domain.SyncStoreReader, q partQuery, want itemSet) error {
	for _, kind := range merge.SectionKinds {
		stored, err := tx.ItemsOfKind(ctx, kind)
		if err != nil {
			return err
		}
		addMissingFromBody(q, want, stored)
	}
	clientItems, err := tx.ItemsOfCustomKinds(ctx)
	if err != nil {
		return err
	}
	addMissingFromBody(q, want, clientItems)
	return nil
}

func addMissingFromBody(q partQuery, want itemSet, stored []*merge.Item) {
	for _, it := range stored {
		if it.Deleted && changedByAnotherDevice(it, q.cursor, q.device) || !it.Deleted && !q.body.has(it.Kind, it.Key) {
			want.add(it)
		}
	}
}
