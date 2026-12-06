package sync

import (
	"context"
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
	s.sessions.closeAll()
	s.bg.Wait()
}

func (s *service) ObserveSyncRequest(apiKey string, dev domain.DeviceInfo) {
	s.sessions.request(apiKey, dev)
}

func (s *service) ListSyncLog(ctx context.Context, apiKey string, query domain.SyncLogQuery) (*domain.SyncLogPage, error) {
	return s.repo.ListSyncLog(ctx, apiKey, query)
}

func (s *service) observeSyncEvent(apiKey string, ev domain.NotificationEvent, dev domain.DeviceInfo, message string) {
	switch ev {
	case domain.NotificationEventSyncStarted:
		s.sessions.started(apiKey, dev)
	case domain.NotificationEventSyncSuccess:
		s.sessions.finish(apiKey, dev, domain.SyncLogStatusSuccess, message)
	case domain.NotificationEventSyncFailed:
		s.sessions.finish(apiKey, dev, domain.SyncLogStatusFailed, message)
	case domain.NotificationEventSyncError:
		s.sessions.finish(apiKey, dev, domain.SyncLogStatusError, message)
	case domain.NotificationEventSyncCancelled:
		s.sessions.finish(apiKey, dev, domain.SyncLogStatusCancelled, message)
	}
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
		if stored := s.storedDevice(ctx, closed.apiKey, entry.DeviceID); stored != nil {
			if stored.Protocol == ProtocolV1 {
				return
			}
			entry.Protocol = stored.Protocol
		}
	}
	if err := s.syncLog.InsertSyncLog(ctx, closed.apiKey, entry); err != nil {
		s.log.Debug().Err(err).Str("device", entry.DeviceID).Msg("could not record the sync in the history")
	}
}

func countChanges(view *storeView, applied *merge.Result, appliedTombstones int) domain.SyncChanges {
	var changes domain.SyncChanges
	for _, it := range applied.Writes {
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

	everyTombstoneApplied := appliedTombstones == len(applied.Tombstones)
	for _, tb := range applied.Tombstones {
		if !everyTombstoneApplied && !isNewerThanStored(view, tb) {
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

func isNewerThanStored(view *storeView, tb merge.Tombstone) bool {
	stored := view.Get(tb.Kind, tb.Key)
	return tb.At == 0 || stored == nil || stored.ModifiedAt <= tb.At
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
