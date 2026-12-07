package sync

import (
	"context"
	"slices"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
)

const sessionSweepInterval = 15 * time.Second

type syncLogWriter interface {
	InsertSyncLog(ctx context.Context, apiKey string, entry domain.SyncLogEntry) error
}

func (s *service) sweepSessions() {
	defer close(s.sweepDone)
	ticker := time.NewTicker(sessionSweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.sessions.expireIdle()
		case <-s.stopSweep:
			return
		}
	}
}

func (s *service) Close() {
	s.closeOnce.Do(func() { close(s.stopSweep) })
	<-s.sweepDone
	s.sessions.closeAll()
	s.bg.Wait()
}

func (s *service) ObserveSyncRequest(apiKey string, dev domain.DeviceInfo) (finished func()) {
	return s.sessions.request(apiKey, dev)
}

func (s *service) ListSyncLog(ctx context.Context, apiKey string, query domain.SyncLogQuery) (*domain.SyncLogPage, error) {
	return s.repo.ListSyncLog(ctx, apiKey, query)
}

func (s *service) observeSyncEvent(apiKey string, ev domain.NotificationEvent, dev domain.DeviceInfo, message string) *domain.NotificationSync {
	var status domain.SyncLogStatus
	switch ev {
	case domain.NotificationEventSyncStarted:
		s.sessions.started(apiKey, dev)
		return nil
	case domain.NotificationEventSyncSuccess:
		status = domain.SyncLogStatusSuccess
	case domain.NotificationEventSyncFailed:
		status = domain.SyncLogStatusFailed
	case domain.NotificationEventSyncError:
		status = domain.SyncLogStatusError
	case domain.NotificationEventSyncCancelled:
		status = domain.SyncLogStatusCancelled
	default:
		return nil
	}

	closed, wasOpen := s.sessions.finish(apiKey, dev, status, message)
	if !wasOpen {
		return nil
	}
	return notifiedSync(closed)
}

func (s *service) recordClosedSync(closed closedSync) {
	s.bg.Add(1)
	task := func() {
		defer s.bg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), bookkeepingTimeout)
		defer cancel()
		s.writeSyncLog(ctx, closed)
	}
	select {
	case s.bookkeeping <- task:
	default:
		go task()
	}
}

func (s *service) writeSyncLog(ctx context.Context, closed closedSync) {
	entry := closed.entry
	if !closed.sawRequest {
		stored := s.storedDevice(ctx, closed.apiKey, entry.DeviceID)
		if stored == nil || stored.Protocol != ProtocolV2 {
			return
		}
		entry.Protocol = ProtocolV2
	}
	if err := s.syncLog.InsertSyncLog(ctx, closed.apiKey, entry); err != nil {
		s.log.Debug().Err(err).Str("device", entry.DeviceID).Msg("could not record the sync in the history")
	}
}

func (s *service) appliedTombstones(ctx context.Context, tx domain.SyncStoreReader, res *merge.Result, applied int) ([]merge.Tombstone, error) {
	if applied == len(res.Tombstones) {
		return res.Tombstones, nil
	}
	if applied == 0 {
		return nil, nil
	}
	keys := map[merge.Kind][]string{}
	for _, tb := range res.Tombstones {
		keys[tb.Kind] = append(keys[tb.Kind], tb.Key)
	}
	stored, err := tx.ItemsByKeys(ctx, keys)
	if err != nil {
		return nil, err
	}
	deletedNow := make(map[itemID]bool, len(stored))
	for _, it := range stored {
		deletedNow[itemID{it.Kind, it.Key}] = it.Deleted && it.Seq == tx.Seq()
	}
	return slices.DeleteFunc(slices.Clone(res.Tombstones), func(tb merge.Tombstone) bool {
		return !deletedNow[itemID{tb.Kind, tb.Key}]
	}), nil
}

func (s *service) countApplied(ctx context.Context, tx domain.SyncStoreReader, view *storeView, res *merge.Result, appliedTombstones int) domain.SyncChanges {
	tombstones, err := s.appliedTombstones(ctx, tx, res, appliedTombstones)
	if err != nil {
		s.log.Debug().Err(err).Msg("could not tell which deletions were applied; the sync history leaves them out")
	}
	return countChanges(view, res.Writes, tombstones)
}

// isCountedWithItsManga is true for a tracker unlink, which the history shows as its one changed manga and not as a second change.
func isCountedWithItsManga(kind merge.Kind) bool {
	return kind == merge.KindTracking
}

func countChanges(view *storeView, writes []*merge.Item, tombstones []merge.Tombstone) domain.SyncChanges {
	var changes domain.SyncChanges
	for _, it := range writes {
		if isCountedWithItsManga(it.Kind) {
			continue
		}
		stored := view.Get(it.Kind, it.Key)
		isNew := stored == nil || stored.Deleted
		switch it.Kind {
		case merge.KindManga:
			countWrite(isNew, &changes.MangaAdded, &changes.MangaChanged)
		case merge.KindChapter:
			countWrite(isNew, &changes.ChaptersAdded, &changes.ChaptersChanged)
			if !isNew && becameRead(stored, it) {
				changes.ChaptersRead++
			}
		case merge.KindCategory:
			countWrite(isNew, &changes.CategoriesAdded, &changes.CategoriesChanged)
			if !isNew && stored.Name != it.Name {
				changes.CategoriesRenamed++
			}
		case merge.KindHistory:
			changes.HistoryChanged++
		default:
			changes.OtherChanged++
		}
	}

	for _, tb := range tombstones {
		if isCountedWithItsManga(tb.Kind) {
			continue
		}
		switch tb.Kind {
		case merge.KindManga:
			changes.MangaRemoved++
		case merge.KindChapter:
			changes.ChaptersRemoved++
		case merge.KindCategory:
			changes.CategoriesRemoved++
		case merge.KindHistory:
			changes.HistoryChanged++
		default:
			changes.OtherChanged++
		}
	}
	return changes
}

func countWrite(isNew bool, added, changed *int) {
	if isNew {
		*added++
		return
	}
	*changed++
}

func becameRead(stored, applied *merge.Item) bool {
	isRead, err := backup.IsReadChapterPayload(applied.Payload)
	if err != nil || !isRead {
		return false
	}
	wasRead, err := backup.IsReadChapterPayload(stored.Payload)
	return err == nil && !wasRead
}

type itemID struct {
	kind merge.Kind
	key  string
}

func newsForDevice(since []*merge.Item, cursor int64, device string, res *merge.Result) int {
	news := map[itemID]struct{}{}
	for _, it := range since {
		if it.Kind == merge.KindCategory && !changedByAnotherDevice(it, cursor, device) {
			continue
		}
		if it.OriginDevice != device {
			news[itemID{it.Kind, it.Key}] = struct{}{}
		}
	}
	for kind, keys := range res.ReturnKeys {
		for _, key := range keys {
			news[itemID{kind, key}] = struct{}{}
		}
	}
	return len(news)
}

func renderedItemCount(b *pb.Backup) int {
	if b == nil {
		return 0
	}
	n := len(b.BackupCategories) + len(b.BackupManga) + len(b.Items) + len(b.Deletions)
	for _, m := range b.BackupManga {
		n += len(m.Chapters) + len(m.History)
	}
	return n
}
