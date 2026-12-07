package sync

import (
	"context"
	"slices"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
)

type mangaUnlinks struct {
	mangaKey string
	at       map[int32]int64
}

func splitUnlinks(tombstones []merge.Tombstone) (unlinks []*mangaUnlinks, others []merge.Tombstone) {
	byManga := map[string]*mangaUnlinks{}
	for _, tb := range tombstones {
		if tb.Kind != merge.KindTracking {
			others = append(others, tb)
			continue
		}
		mangaKey, tracker, ok := backup.ParseTrackingKey(tb.Key)
		if !ok {
			continue
		}
		group := byManga[mangaKey]
		if group == nil {
			group = &mangaUnlinks{mangaKey: mangaKey, at: map[int32]int64{}}
			byManga[mangaKey] = group
			unlinks = append(unlinks, group)
		}
		group.at[tracker] = max(group.at[tracker], unlinkTime(tb.At))
	}
	return unlinks, others
}

// unlinkTime turns a missing or negative time into 0, which the store stamps with its own clock.
func unlinkTime(at int64) int64 {
	return max(merge.NormalizeTimestamp(at), 0)
}

// applyUnlinks writes each tracking row live and tombstones it in the same result, because the store only tombstones rows that exist; the row's modified time of 0 is never later than the unlink's.
func applyUnlinks(ctx context.Context, tx domain.SyncStoreReader, view *storeView, res *merge.Result, unlinks []*mangaUnlinks) error {
	if len(unlinks) == 0 {
		return nil
	}
	keys := make([]string, 0, len(unlinks))
	for _, group := range unlinks {
		keys = append(keys, group.mangaKey)
	}
	stored, err := tx.GetItems(ctx, merge.KindManga, keys)
	if err != nil {
		return err
	}
	for _, group := range unlinks {
		manga := stored[group.mangaKey]
		if manga == nil || manga.Deleted {
			continue
		}
		var removed []int32
		payload, _ := backup.WithoutTrackers(manga.Payload, func(tracker int32) bool {
			if _, unlinked := group.at[tracker]; !unlinked {
				return false
			}
			if !slices.Contains(removed, tracker) {
				removed = append(removed, tracker)
			}
			return true
		})
		if len(removed) == 0 {
			continue
		}
		view.remember(manga)
		rewritten := *manga
		rewritten.Payload = payload
		res.Writes = append(res.Writes, &rewritten)
		for _, tracker := range removed {
			key := backup.TrackingKey(group.mangaKey, tracker)
			res.Writes = append(res.Writes, &merge.Item{Kind: merge.KindTracking, Key: key, Payload: []byte{}})
			res.Tombstones = append(res.Tombstones, merge.Tombstone{Kind: merge.KindTracking, Key: key, At: group.at[tracker]})
		}
	}
	return nil
}

func (v *storeView) remember(it *merge.Item) {
	if v.items[it.Kind] == nil {
		v.items[it.Kind] = map[string]*merge.Item{}
	}
	v.items[it.Kind][it.Key] = it
}

// dropStaleTrackers reads the request cursor as what the device has seen: an entry for a tracker unlinked after it is a stale copy, one uploaded at or past it is a new link.
func dropStaleTrackers(ctx context.Context, tx domain.SyncStoreReader, view *storeView, items []*merge.Item, up uploader) (unlinked []string, err error) {
	if up.known.Trackers == nil {
		return nil, nil
	}
	var keys []string
	for _, it := range items {
		if it.Kind != merge.KindManga {
			continue
		}
		for _, tracker := range backup.TrackerIDs(it.Payload) {
			if tracker > 0 {
				keys = append(keys, backup.TrackingKey(it.Key, tracker))
			}
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}
	unlinks, err := tx.GetItems(ctx, merge.KindTracking, keys)
	if err != nil || len(unlinks) == 0 {
		return nil, err
	}
	seen := up.cursor
	if seen > tx.Seq() {
		seen = 0
	}
	for _, it := range items {
		if it.Kind != merge.KindManga {
			continue
		}
		var stale []int32
		for _, tracker := range backup.TrackerIDs(it.Payload) {
			unlink := unlinks[backup.TrackingKey(it.Key, tracker)]
			if unlink != nil && unlink.Deleted && unlink.Seq > seen && unlink.OriginDevice != up.device {
				stale = append(stale, tracker)
			}
		}
		if len(stale) == 0 {
			continue
		}
		it.Payload, _ = backup.WithoutTrackers(it.Payload, func(tracker int32) bool { return slices.Contains(stale, tracker) })
		linked := linkedTrackers(view.Get(merge.KindManga, it.Key))
		for _, tracker := range stale {
			if !slices.Contains(linked, tracker) {
				unlinked = append(unlinked, backup.TrackingKey(it.Key, tracker))
			}
		}
	}
	return unlinked, nil
}

func linkedTrackers(manga *merge.Item) []int32 {
	if manga == nil || manga.Deleted {
		return nil
	}
	return backup.TrackerIDs(manga.Payload)
}

// withoutSupersededUnlinks leaves out the unlink of a tracker the manga holds again, so a device is not told to remove an entry the same answer gives it.
func withoutSupersededUnlinks(ctx context.Context, tx domain.SyncStoreReader, items []*merge.Item) ([]*merge.Item, error) {
	var mangaKeys []string
	for _, it := range items {
		if mangaKey, _, ok := unlinkOf(it); ok {
			mangaKeys = append(mangaKeys, mangaKey)
		}
	}
	if len(mangaKeys) == 0 {
		return items, nil
	}
	manga, err := tx.GetItems(ctx, merge.KindManga, mangaKeys)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(items), func(it *merge.Item) bool {
		mangaKey, tracker, ok := unlinkOf(it)
		return ok && slices.Contains(linkedTrackers(manga[mangaKey]), tracker)
	}), nil
}

func unlinkOf(it *merge.Item) (mangaKey string, tracker int32, ok bool) {
	if it.Kind != merge.KindTracking || !it.Deleted {
		return "", 0, false
	}
	return backup.ParseTrackingKey(it.Key)
}
