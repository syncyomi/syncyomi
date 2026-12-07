package sync

import (
	"context"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
)

type trackerUnlink struct {
	key      string
	mangaKey string
	tracker  int32
	at       int64
}

func splitUnlinks(tombstones []merge.Tombstone) (unlinks []trackerUnlink, others []merge.Tombstone) {
	for _, tb := range tombstones {
		if tb.Kind != merge.KindTracking {
			others = append(others, tb)
			continue
		}
		if mangaKey, tracker, ok := backup.ParseTrackingKey(tb.Key); ok {
			unlinks = append(unlinks, trackerUnlink{key: tb.Key, mangaKey: mangaKey, tracker: tracker, at: merge.NormalizeTimestamp(tb.At)})
		}
	}
	return unlinks, others
}

// applyUnlinks writes the tracking row live and tombstones it in the same result, because the store only tombstones rows that exist.
func applyUnlinks(ctx context.Context, tx domain.SyncStoreReader, view *storeView, res *merge.Result, unlinks []trackerUnlink) error {
	if len(unlinks) == 0 {
		return nil
	}
	keys := make([]string, 0, len(unlinks))
	for _, u := range unlinks {
		keys = append(keys, u.mangaKey)
	}
	stored, err := tx.GetItems(ctx, merge.KindManga, keys)
	if err != nil {
		return err
	}
	rewritten := map[string]*merge.Item{}
	for _, u := range unlinks {
		manga := rewritten[u.mangaKey]
		if manga == nil {
			manga = stored[u.mangaKey]
		}
		if manga == nil || manga.Deleted {
			continue
		}
		payload, dropped := backup.WithoutTrackers(manga.Payload, func(tracker int32) bool { return tracker == u.tracker })
		if !dropped {
			continue
		}
		if rewritten[u.mangaKey] == nil {
			view.remember(manga)
			copied := *manga
			manga = &copied
			rewritten[u.mangaKey] = manga
			res.Writes = append(res.Writes, manga)
		}
		manga.Payload = payload
		res.Writes = append(res.Writes, &merge.Item{Kind: merge.KindTracking, Key: u.key, ParentKey: u.mangaKey, Payload: []byte{}})
		res.Tombstones = append(res.Tombstones, merge.Tombstone{Kind: merge.KindTracking, Key: u.key, At: u.at})
	}
	return nil
}

func (v *storeView) remember(it *merge.Item) {
	if v.items[it.Kind] == nil {
		v.items[it.Kind] = map[string]*merge.Item{}
	}
	v.items[it.Kind][it.Key] = it
}

// dropUnlinkedTrackers reads the request cursor as what the device has seen: an entry for a tracker unlinked after it is a stale copy, one uploaded at or past it is a new link.
func dropUnlinkedTrackers(ctx context.Context, tx domain.SyncStoreReader, items []*merge.Item, up uploader) ([]string, error) {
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
	if err != nil {
		return nil, err
	}
	var won []string
	for _, it := range items {
		if it.Kind != merge.KindManga {
			continue
		}
		it.Payload, _ = backup.WithoutTrackers(it.Payload, func(tracker int32) bool {
			key := backup.TrackingKey(it.Key, tracker)
			unlink := unlinks[key]
			if tracker <= 0 || unlink == nil || !unlink.Deleted || unlink.Seq <= up.cursor || unlink.OriginDevice == up.device {
				return false
			}
			won = append(won, key)
			return true
		})
	}
	return won, nil
}
