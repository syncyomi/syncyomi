package sync

import (
	"context"
	"errors"
	"fmt"
	gosync "sync"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/logger"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"github.com/SyncYomi/SyncYomi/internal/notification"
	"github.com/rs/zerolog"
)

var ErrInvalidSyncEvent = errors.New("invalid sync event")

type Service interface {
	Merge(ctx context.Context, req MergeRequest) (*MergeResponse, error)
	Snapshot(ctx context.Context, apiKey string, cursor int64) (*Snapshot, error)
	GetContent(ctx context.Context, apiKey string) (*Snapshot, error)
	PutContent(ctx context.Context, apiKey string, dev domain.DeviceInfo, ifMatch string, data []byte) (string, error)

	ReportSyncEvent(ctx context.Context, apiKey string, event string, dev domain.DeviceInfo, detailMessage string) error
	RecordContentAccess(ctx context.Context, apiKey string, dev domain.DeviceInfo, write bool, protocol string)

	ListHistory(ctx context.Context, apiKey string) ([]domain.SyncHistoryEntry, error)
	RestoreHistory(ctx context.Context, apiKey string, id int) (*string, error)
	GetHistoryData(ctx context.Context, apiKey string, id int) ([]byte, error)
	ListDevices(ctx context.Context, apiKey string) ([]domain.SyncDevice, error)
	DeleteDevice(ctx context.Context, apiKey string, id int) error
	RenameDevice(ctx context.Context, apiKey string, id int, name string) (*domain.SyncDevice, error)
	GetStatus(ctx context.Context, apiKey string) (*domain.SyncStatus, error)
	DeleteItems(ctx context.Context, apiKey string, dev domain.DeviceInfo, tombstones []merge.Tombstone) (int, error)
	SuggestedParts(ctx context.Context, apiKey string) (int, error)
	Flush()
}

const (
	importDelay        = 20 * time.Second
	backgroundTimeout  = 10 * time.Minute
	snapshotInterval   = 15 * time.Minute
	bookkeepingTimeout = 5 * time.Second
	bookkeepingQueue   = 1024
)

func NewService(log logger.Logger, repo domain.SyncRepo, store domain.SyncStore, notificationSvc notification.Service, apiRepo domain.APIRepo, maxInflatedBytes int64) Service {
	s := &service{
		log:                 log.With().Str("module", "sync").Logger(),
		repo:                repo,
		store:               store,
		notificationService: notificationSvc,
		apiRepo:             apiRepo,
		maxInflatedBytes:    maxInflatedBytes,
		locks:               &keyLocks{},
		bookkeeping:         make(chan func(), bookkeepingQueue),
	}
	s.scheduleImport = newImporter(importDelay, s.runImport).schedule
	s.snapshots = newSnapshotThrottle(snapshotInterval, s.runSnapshot)
	s.scheduleSnapshot = s.snapshots.schedule
	go s.runBookkeeping()
	return s
}

type service struct {
	log                 zerolog.Logger
	repo                domain.SyncRepo
	store               domain.SyncStore
	notificationService notification.Service
	apiRepo             domain.APIRepo
	maxInflatedBytes    int64
	locks               *keyLocks
	scheduleImport      func(apiKey string)
	scheduleSnapshot    func(apiKey string)
	snapshots           *snapshotThrottle
	bookkeeping         chan func()
	bg                  gosync.WaitGroup
}

type importer struct {
	mu     gosync.Mutex
	timers map[string]*time.Timer
	delay  time.Duration
	run    func(apiKey string)
}

func newImporter(delay time.Duration, run func(apiKey string)) *importer {
	return &importer{timers: map[string]*time.Timer{}, delay: delay, run: run}
}

func (i *importer) schedule(apiKey string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if t, ok := i.timers[apiKey]; ok {
		t.Reset(i.delay)
		return
	}
	i.timers[apiKey] = time.AfterFunc(i.delay, func() {
		i.mu.Lock()
		delete(i.timers, apiKey)
		i.mu.Unlock()
		i.run(apiKey)
	})
}

type snapshotThrottle struct {
	mu       gosync.Mutex
	armed    map[string]time.Time
	running  map[string]time.Time
	interval time.Duration
	run      func(apiKey string)
}

func newSnapshotThrottle(interval time.Duration, run func(apiKey string)) *snapshotThrottle {
	return &snapshotThrottle{
		armed:    map[string]time.Time{},
		running:  map[string]time.Time{},
		interval: interval,
		run:      run,
	}
}

func (t *snapshotThrottle) schedule(apiKey string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.armed[apiKey]; ok {
		return
	}
	due := time.Now().Add(t.interval)
	t.armed[apiKey] = due
	time.AfterFunc(t.interval, func() {
		t.mu.Lock()
		delete(t.armed, apiKey)
		t.running[apiKey] = due
		t.mu.Unlock()

		t.run(apiKey)

		t.mu.Lock()
		if t.running[apiKey].Equal(due) {
			delete(t.running, apiKey)
		}
		t.mu.Unlock()
	})
}

func (t *snapshotThrottle) dueAt(apiKey string) (time.Time, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if due, ok := t.running[apiKey]; ok {
		return due, true
	}
	due, ok := t.armed[apiKey]
	return due, ok
}

func (s *service) runSnapshot(apiKey string) {
	ctx, cancel := context.WithTimeout(context.Background(), backgroundTimeout)
	defer cancel()
	if err := s.renderSnapshot(ctx, apiKey); err != nil {
		s.log.Error().Err(err).Msg("rendering the scheduled snapshot failed; the next change schedules another")
	}
}

func (s *service) renderSnapshot(ctx context.Context, apiKey string) error {
	if _, err := s.ImportPending(ctx, apiKey); err != nil {
		return err
	}
	if _, err := s.Snapshot(ctx, apiKey, 0); err != nil && !errors.Is(err, ErrNoData) {
		return err
	}
	return nil
}

func (s *service) runImport(apiKey string) {
	ctx, cancel := context.WithTimeout(context.Background(), backgroundTimeout)
	defer cancel()
	if _, err := s.ImportPending(ctx, apiKey); err != nil {
		s.log.Error().Err(err).Msg("importing the v1 upload into the item store failed; retrying on the next sync")
	}
}

func (s *service) ImportPending(ctx context.Context, apiKey string) (bool, error) {
	unlock, err := s.locks.lock(ctx, apiKey)
	if err != nil {
		return false, err
	}
	defer unlock()

	imported, _, err := s.importPendingLocked(ctx, apiKey)
	return imported, err
}

func rawETagOf(raw *domain.RawState) string {
	if raw == nil {
		return ""
	}
	return raw.ETag
}

func (s *service) importPendingLocked(ctx context.Context, apiKey string) (imported bool, seqMoved bool, err error) {
	var prepared *preparedImport
	err = s.store.ReadTx(ctx, apiKey, func(tx domain.SyncStoreReader) error {
		var err error
		prepared, err = s.prepareImport(ctx, tx)
		return err
	})
	if err != nil || prepared == nil {
		return false, false, err
	}

	err = s.store.Tx(ctx, apiKey, func(tx domain.SyncStoreTx) error {
		seqBefore := tx.Seq()
		raw, err := tx.RawState(ctx)
		if err != nil {
			return err
		}
		if seqBefore != prepared.seq || rawETagOf(raw) != prepared.rawETag {
			imported, err = s.importPending(ctx, tx)
		} else {
			imported, err = s.applyImport(ctx, tx, prepared)
		}
		seqMoved = tx.Seq() != seqBefore
		return err
	})
	return imported, seqMoved && err == nil, err
}

func (s *service) ListHistory(ctx context.Context, apiKey string) ([]domain.SyncHistoryEntry, error) {
	return s.repo.ListHistory(ctx, apiKey)
}

func (s *service) ListDevices(ctx context.Context, apiKey string) ([]domain.SyncDevice, error) {
	return s.repo.ListDevices(ctx, apiKey)
}

func (s *service) DeleteDevice(ctx context.Context, apiKey string, id int) error {
	return s.repo.DeleteDevice(ctx, apiKey, id)
}

func (s *service) RenameDevice(ctx context.Context, apiKey string, id int, name string) (*domain.SyncDevice, error) {
	return s.repo.RenameDevice(ctx, apiKey, id, name)
}

func (s *service) GetHistoryData(ctx context.Context, apiKey string, id int) ([]byte, error) {
	return s.repo.GetHistoryData(ctx, apiKey, id)
}

func (s *service) GetStatus(ctx context.Context, apiKey string) (*domain.SyncStatus, error) {
	st, err := s.repo.GetStatus(ctx, apiKey)
	if err != nil || st == nil {
		return st, err
	}
	st.PayloadIntervalSeconds = int64(snapshotInterval / time.Second)
	due, scheduled := s.snapshots.dueAt(apiKey)
	if !scheduled {
		return st, nil
	}
	current, err := s.payloadIsCurrent(ctx, apiKey)
	if err != nil {
		return nil, err
	}
	if !current {
		st.PayloadDueAt = &due
	}
	return st, nil
}

func (s *service) payloadIsCurrent(ctx context.Context, apiKey string) (bool, error) {
	current := false
	err := s.store.ReadTx(ctx, apiKey, func(tx domain.SyncStoreReader) error {
		raw, err := tx.RawState(ctx)
		if err != nil {
			return err
		}
		if raw != nil && raw.Pending {
			return nil
		}
		if raw != nil && raw.Seq == tx.Seq() {
			current = true
			return nil
		}
		render, err := tx.RenderState(ctx)
		if err != nil {
			return err
		}
		current = isRenderCurrent(render, tx.Seq())
		return nil
	})
	return current, err
}

// bookkeep exists because v1 clients hang up after 10 s, which a held SQLite write lock can exceed.
func (s *service) bookkeep(ctx context.Context, fn func(ctx context.Context)) {
	s.bg.Add(1)
	ctx = context.WithoutCancel(ctx)
	task := func() {
		defer s.bg.Done()
		ctx, cancel := context.WithTimeout(ctx, bookkeepingTimeout)
		defer cancel()
		fn(ctx)
	}
	select {
	case s.bookkeeping <- task:
	default:
		s.bg.Done()
		s.log.Warn().Msg("bookkeeping queue full, dropping device/status update")
	}
}

func (s *service) runBookkeeping() {
	for task := range s.bookkeeping {
		task()
	}
}

func (s *service) Flush() {
	s.bg.Wait()
}

func (s *service) RecordContentAccess(ctx context.Context, apiKey string, dev domain.DeviceInfo, write bool, protocol string) {
	now := time.Now().UTC()
	s.bookkeep(ctx, func(ctx context.Context) {
		if err := s.repo.TouchDevice(ctx, apiKey, dev, "", "", "", protocol); err != nil {
			s.log.Warn().Err(err).Msg("failed to record device")
		}

		st := domain.SyncStatus{LastProtocol: protocol}
		if write {
			st.LastSyncedAt = &now
			st.LastDevice = dev.Name
		}
		if err := s.repo.UpsertStatus(ctx, apiKey, st); err != nil {
			s.log.Warn().Err(err).Msg("failed to record sync status")
		}
	})
}

func (s *service) ReportSyncEvent(ctx context.Context, apiKey string, event string, dev domain.DeviceInfo, detailMessage string) error {
	ev, err := parseSyncEvent(event)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	status := statusFromEvent(ev)
	s.bookkeep(ctx, func(ctx context.Context) {
		protocolHint := ""
		if st, err := s.repo.GetStatus(ctx, apiKey); err == nil && st != nil && st.LastProtocol == ProtocolV1 {
			protocolHint = ProtocolV1
		}
		if err := s.repo.TouchDevice(ctx, apiKey, dev, event, status, detailMessage, protocolHint); err != nil {
			s.log.Warn().Err(err).Msg("failed to record device")
		}
		if err := s.repo.UpsertStatus(ctx, apiKey, domain.SyncStatus{
			LastEventAt: &now,
			LastEvent:   event,
			LastStatus:  status,
			LastDevice:  dev.Name,
			LastMessage: detailMessage,
		}); err != nil {
			s.log.Warn().Err(err).Msg("failed to record sync status")
		}
	})

	keyName := "Unknown"
	if key, err := s.apiRepo.Get(ctx, apiKey); err == nil && key != nil && key.Name != "" {
		keyName = key.Name
	}
	payload := s.buildSyncPayload(ev, keyName, dev.Name, detailMessage)
	s.notificationService.Send(ev, payload)
	return nil
}

func parseSyncEvent(event string) (domain.NotificationEvent, error) {
	switch event {
	case string(domain.NotificationEventSyncStarted):
		return domain.NotificationEventSyncStarted, nil
	case string(domain.NotificationEventSyncSuccess):
		return domain.NotificationEventSyncSuccess, nil
	case string(domain.NotificationEventSyncFailed):
		return domain.NotificationEventSyncFailed, nil
	case string(domain.NotificationEventSyncError):
		return domain.NotificationEventSyncError, nil
	case string(domain.NotificationEventSyncCancelled):
		return domain.NotificationEventSyncCancelled, nil
	default:
		return "", ErrInvalidSyncEvent
	}
}

func statusFromEvent(ev domain.NotificationEvent) string {
	switch ev {
	case domain.NotificationEventSyncStarted:
		return "running"
	case domain.NotificationEventSyncSuccess:
		return "success"
	case domain.NotificationEventSyncFailed, domain.NotificationEventSyncError:
		return "error"
	case domain.NotificationEventSyncCancelled:
		return "cancelled"
	default:
		return ""
	}
}

func (s *service) buildSyncPayload(event domain.NotificationEvent, keyName string, deviceName string, detailMessage string) domain.NotificationPayload {
	devicePart := ""
	if deviceName != "" {
		devicePart = fmt.Sprintf(" from device **%s**", deviceName)
	}
	userPart := fmt.Sprintf(" (user **%s**)", keyName)
	ts := time.Now()

	switch event {
	case domain.NotificationEventSyncStarted:
		return domain.NotificationPayload{
			Subject:   "Sync started",
			Message:   fmt.Sprintf("Your library is syncing%s with **%s**. Give it a moment to finish.", devicePart, keyName),
			Event:     event,
			Timestamp: ts,
		}
	case domain.NotificationEventSyncSuccess:
		return domain.NotificationPayload{
			Subject:   "Sync completed",
			Message:   fmt.Sprintf("Your library finished syncing%s. All set with **%s**.", devicePart, keyName),
			Event:     event,
			Timestamp: ts,
		}
	case domain.NotificationEventSyncFailed:
		msg := fmt.Sprintf("Sync didn’t complete for **%s**%s.", keyName, devicePart)
		if detailMessage != "" {
			msg += " " + detailMessage
		}
		return domain.NotificationPayload{
			Subject:   "Sync failed",
			Message:   msg,
			Event:     event,
			Timestamp: ts,
		}
	case domain.NotificationEventSyncError:
		msg := fmt.Sprintf("Something went wrong while syncing with **%s**%s.", keyName, devicePart)
		if detailMessage != "" {
			msg += " " + detailMessage
		}
		return domain.NotificationPayload{
			Subject:   "Sync error",
			Message:   msg,
			Event:     event,
			Timestamp: ts,
		}
	case domain.NotificationEventSyncCancelled:
		msg := fmt.Sprintf("Sync was cancelled for **%s**%s.", keyName, devicePart)
		if detailMessage != "" {
			msg += " " + detailMessage
		}
		return domain.NotificationPayload{
			Subject:   "Sync cancelled",
			Message:   msg,
			Event:     event,
			Timestamp: ts,
		}
	default:
		return domain.NotificationPayload{
			Subject:   "Sync Event",
			Message:   fmt.Sprintf("Sync event %s%s%s.", event, devicePart, userPart),
			Event:     event,
			Timestamp: ts,
		}
	}
}
