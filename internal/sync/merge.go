package sync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	gosync "sync"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"github.com/google/uuid"
)

const (
	ProtocolV1 = "v1"
	ProtocolV2 = "v2"

	deviceLegacy  = "legacy"
	deviceRestore = "restore"
)

var (
	ErrPreconditionFailed = errors.New("etag mismatch")
	ErrBadPayload         = errors.New("payload is not a valid backup")
	ErrNoData             = errors.New("no sync data")
)

type MergeRequest struct {
	APIKey            string
	Device            domain.DeviceInfo
	Cursor            int64
	Full              bool
	Part              *Part
	Backup            *pb.Backup
	DeletedCategories []int64
	KnownFields       backup.KnownFields
	KnownTrackers     *backup.TrackerSet
	BodyBytes         int64
}

type uploader struct {
	device string
	cursor int64
	known  backup.Known
}

func (r MergeRequest) sender() uploader {
	return uploader{device: r.Device.Key(), cursor: r.Cursor, known: backup.Known{Fields: r.KnownFields, Trackers: r.KnownTrackers}}
}

type MergeResponse struct {
	Backup        *pb.Backup
	Cursor        int64
	Changed       bool
	FullRequested bool
	Part          *Part

	sentItems int
}

type Snapshot struct {
	Data   []byte
	ETag   string
	Cursor int64
}

func etagFor(seq int64) string { return "seq=" + strconv.FormatInt(seq, 10) }

func rawETag() string { return "uuid=" + uuid.NewString() }

type keyLocks struct {
	m gosync.Map
}

var legacyWarnings gosync.Map

func (s *service) warnLegacy(apiKey string, dev domain.DeviceInfo) {
	id := apiKey + "\x00" + dev.Key()
	now := time.Now()
	if last, ok := legacyWarnings.Load(id); ok && now.Sub(last.(time.Time)) < 24*time.Hour {
		return
	}
	legacyWarnings.Store(id, now)
	s.log.Warn().Str("device", dev.Name).Msg("device uses the deprecated v1 sync protocol; update the client to use v2")
}

func (k *keyLocks) lock(ctx context.Context, key string) (func(), error) {
	sem, _ := k.m.LoadOrStore(key, make(chan struct{}, 1))
	ch := sem.(chan struct{})
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, nil
	default:
	}
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (k *keyLocks) lockForWrite(ctx context.Context, key string) (context.Context, func(), error) {
	unlock, err := k.lock(ctx, key)
	if err != nil {
		return nil, nil, err
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), backgroundTimeout)
	return writeCtx, func() {
		cancel()
		unlock()
	}, nil
}

func (s *service) writeTx(ctx context.Context, apiKey string, fn func(ctx context.Context, tx domain.SyncStoreTx) error) error {
	ctx, unlock, err := s.locks.lockForWrite(ctx, apiKey)
	if err != nil {
		return err
	}
	defer unlock()

	importMoved, err := s.settleLegacy(ctx, apiKey)
	if importMoved {
		s.scheduleSnapshot(apiKey)
	}
	if err != nil {
		return err
	}

	var seqBefore, seqAfter int64
	err = s.store.Tx(ctx, apiKey, func(tx domain.SyncStoreTx) error {
		seqBefore = tx.Seq()
		if err := fn(ctx, tx); err != nil {
			return err
		}
		seqAfter = tx.Seq()
		return nil
	})
	if err == nil && seqAfter != seqBefore {
		s.scheduleSnapshot(apiKey)
	}
	return err
}

func (s *service) Merge(ctx context.Context, req MergeRequest) (resp *MergeResponse, err error) {
	trace := startMergeTrace(req)
	defer trace.finish(s.log, &resp, &err)

	items, err := splitBackup(req.Backup)
	if err != nil {
		return nil, err
	}
	if req.Part != nil {
		if err := checkMangaInPart(*req.Part, items); err != nil {
			return nil, err
		}
	}
	trace.uploadedItems = len(items)

	trace.restartLap()
	ctx, unlock, err := s.locks.lockForWrite(ctx, req.APIKey)
	trace.lap(&trace.lockWait)
	if err != nil {
		return nil, err
	}
	defer unlock()

	importMoved, err := s.settleLegacy(ctx, req.APIKey)
	trace.lap(&trace.settle)
	if importMoved {
		s.scheduleSnapshot(req.APIKey)
	}
	if err != nil {
		return nil, err
	}
	prepared, err := s.prepareMerge(ctx, req, items)
	trace.lap(&trace.prepare)
	if err != nil {
		return nil, err
	}
	applied, changes, storeMoved, err := s.writeMerge(ctx, req, prepared)
	trace.lap(&trace.write)
	if storeMoved {
		s.scheduleSnapshot(req.APIKey)
	}
	if err != nil {
		return nil, err
	}
	s.sessions.merged(req.APIKey, req.Device, mergeObservation{
		full: req.Full || req.Part != nil, uploadedItems: len(items), bytesReceived: req.BodyBytes, changes: changes,
	})
	trace.written, trace.tombstones = len(applied.Writes), len(applied.Tombstones)
	resp, err = s.respondMerge(ctx, req, prepared, applied)
	trace.lap(&trace.respond)
	if err == nil {
		s.sessions.merged(req.APIKey, req.Device, mergeObservation{sentItems: resp.sentItems})
	}
	return resp, err
}

type legacyState struct {
	promotable bool
	pending    bool
}

func (s *service) settleLegacy(ctx context.Context, apiKey string) (seqMoved bool, err error) {
	var state legacyState
	err = s.store.ReadTx(ctx, apiKey, func(tx domain.SyncStoreReader) error {
		var err error
		state, err = s.legacyStateOf(ctx, tx)
		return err
	})
	if err != nil || !state.promotable && !state.pending {
		return false, err
	}

	if state.promotable {
		err = s.store.Tx(ctx, apiKey, func(tx domain.SyncStoreTx) error {
			return s.promoteLegacy(ctx, tx)
		})
		if err != nil {
			return false, err
		}
	}
	_, seqMoved, err = s.importPendingLocked(ctx, apiKey)
	return seqMoved, err
}

func (s *service) legacyStateOf(ctx context.Context, tx domain.SyncStoreReader) (legacyState, error) {
	raw, err := tx.RawState(ctx)
	if err != nil {
		return legacyState{}, err
	}
	promotable, err := isPromotable(ctx, tx, raw)
	if err != nil {
		return legacyState{}, err
	}
	return legacyState{promotable: promotable, pending: raw != nil && raw.Pending}, nil
}

func isPromotable(ctx context.Context, tx domain.SyncStoreReader, raw *domain.RawState) (bool, error) {
	if tx.Exists() || raw != nil {
		return false, nil
	}
	render, err := tx.RenderState(ctx)
	if err != nil {
		return false, err
	}
	return render != nil && render.RenderedSeq == nil, nil
}

func isRenderCurrent(render *domain.RenderState, seq int64) bool {
	return render != nil && rendersSeq(render.RenderedSeq, seq)
}

func rendersSeq(renderedSeq *int64, seq int64) bool {
	return renderedSeq != nil && *renderedSeq == seq
}

type preparedMerge struct {
	seq   int64
	items []*merge.Item
	res   *merge.Result
	view  *storeView
}

func (s *service) prepareMerge(ctx context.Context, req MergeRequest, items []*merge.Item) (*preparedMerge, error) {
	var prepared *preparedMerge
	err := s.store.ReadTx(ctx, req.APIKey, func(tx domain.SyncStoreReader) error {
		res, view, err := s.mergeWithView(ctx, tx, items, req.DeletedCategories, req.sender())
		if err != nil {
			return err
		}
		prepared = &preparedMerge{seq: tx.Seq(), items: items, res: res, view: view}
		return nil
	})
	return prepared, err
}

func (s *service) writeMerge(ctx context.Context, req MergeRequest, prepared *preparedMerge) (applied *merge.Result, changes domain.SyncChanges, storeMoved bool, err error) {
	defer func() { prepared.view = nil }()
	err = s.store.Tx(ctx, req.APIKey, func(tx domain.SyncStoreTx) error {
		seqBefore := tx.Seq()
		view := prepared.view
		applied = prepared.res
		if seqBefore != prepared.seq {
			fresh, err := splitBackup(req.Backup)
			if err != nil {
				return err
			}
			if applied, view, err = s.mergeWithView(ctx, tx, fresh, req.DeletedCategories, req.sender()); err != nil {
				return err
			}
		}
		newSeq, appliedTombstones, err := tx.Apply(ctx, applied, req.Device.Key())
		if err != nil {
			return err
		}
		changes = s.countApplied(ctx, tx, view, applied, appliedTombstones)
		storeMoved = newSeq != seqBefore
		return tx.SetDeviceCursor(ctx, domain.DeviceCursor{Device: req.Device, Cursor: newSeq, Protocol: ProtocolV2})
	})
	if err != nil {
		return applied, domain.SyncChanges{}, false, err
	}
	return applied, changes, storeMoved, nil
}

func (s *service) respondMerge(ctx context.Context, req MergeRequest, prepared *preparedMerge, applied *merge.Result) (*MergeResponse, error) {
	preparedSeq := prepared.seq
	full := req.Full || req.Part != nil
	var resp *MergeResponse
	err := s.store.ReadTx(ctx, req.APIKey, func(tx domain.SyncStoreReader) error {
		cursor := req.Cursor
		fullRequested := false
		if !full && cursor == 0 {
			var err error
			if fullRequested, err = holdsImportedV1Upload(ctx, tx); err != nil {
				return err
			}
		}
		if cursor > preparedSeq {
			s.log.Warn().Int64("cursor", cursor).Int64("seq", preparedSeq).Msg("client cursor ahead of server, asking for a full sync")
			cursor, fullRequested = 0, true
		}

		var (
			out     *pb.Backup
			changed bool
			sent    int
			err     error
		)
		switch {
		case req.Part != nil:
			out, changed, err = partAnswer(ctx, tx, partQuery{part: *req.Part, cursor: cursor, device: req.Device.Key(), body: newItemSet(prepared.items), applied: applied})
		case full || cursor == 0:
			out, err = s.renderAll(ctx, tx)
			if err == nil {
				out.Deletions, err = returnedTombstones(ctx, tx, applied)
			}
			changed = true
		default:
			out, sent, changed, err = s.delta(ctx, tx, cursor, req.Device.Key(), applied)
		}
		if err != nil {
			return err
		}
		if full || cursor == 0 {
			sent = renderedItemCount(out)
		}
		resp = &MergeResponse{Backup: out, Cursor: tx.Seq(), Changed: changed, FullRequested: fullRequested, Part: req.Part, sentItems: sent}
		return nil
	})
	return resp, err
}

func holdsImportedV1Upload(ctx context.Context, tx domain.SyncStoreReader) (bool, error) {
	raw, err := tx.RawState(ctx)
	return raw != nil && !raw.Pending, err
}

func (s *service) renderAll(ctx context.Context, tx domain.SyncStoreReader) (*pb.Backup, error) {
	all, err := tx.AllItems(ctx)
	if err != nil {
		return nil, err
	}
	return backup.Render(all)
}

func (s *service) Snapshot(ctx context.Context, apiKey string, cursor int64) (*Snapshot, error) {
	if snap, err := s.cachedRender(ctx, apiKey); err != nil || snap != nil {
		return snap, err
	}

	unlock, err := s.locks.lock(ctx, apiKey)
	if err != nil {
		return nil, err
	}
	defer unlock()

	var snap *Snapshot
	err = s.store.Tx(ctx, apiKey, func(tx domain.SyncStoreTx) error {
		if err := s.promoteLegacy(ctx, tx); err != nil {
			return err
		}
		if _, err := s.importPending(ctx, tx); err != nil {
			return err
		}
		if !tx.Exists() {
			return ErrNoData
		}
		rc, err := s.currentRender(ctx, tx)
		if err != nil {
			return err
		}
		snap = &Snapshot{Data: rc.Data, ETag: rc.ETag, Cursor: tx.Seq()}
		return nil
	})
	return snap, err
}

func (s *service) GetContent(ctx context.Context, apiKey string) (*Snapshot, error) {
	if snap, err := s.currentRaw(ctx, apiKey); err != nil || snap != nil {
		return snap, err
	}

	unlock, err := s.locks.lock(ctx, apiKey)
	if err != nil {
		return nil, err
	}
	defer unlock()

	var snap *Snapshot
	err = s.store.Tx(ctx, apiKey, func(tx domain.SyncStoreTx) error {
		if err := s.promoteLegacy(ctx, tx); err != nil {
			return err
		}
		var err error
		if snap, err = currentRawSnapshot(ctx, tx); err != nil || snap != nil {
			return err
		}
		if !tx.Exists() {
			return ErrNoData
		}
		if _, err := s.importPending(ctx, tx); err != nil {
			return err
		}
		rc, err := s.currentRender(ctx, tx)
		if err != nil {
			return err
		}
		snap = &Snapshot{Data: rc.Data, ETag: rc.ETag, Cursor: tx.Seq()}
		return nil
	})
	return snap, err
}

func (s *service) currentRaw(ctx context.Context, apiKey string) (*Snapshot, error) {
	var snap *Snapshot
	err := s.store.ReadTx(ctx, apiKey, func(tx domain.SyncStoreReader) error {
		var err error
		snap, err = currentRawSnapshot(ctx, tx)
		return err
	})
	return snap, err
}

func currentRawSnapshot(ctx context.Context, tx domain.SyncStoreReader) (*Snapshot, error) {
	state, err := tx.RawState(ctx)
	if err != nil || state == nil || state.Seq != tx.Seq() {
		return nil, err
	}
	raw, err := tx.RawBlob(ctx)
	if err != nil || raw == nil || raw.Seq != tx.Seq() {
		return nil, err
	}
	return &Snapshot{Data: raw.Data, ETag: raw.ETag, Cursor: tx.Seq()}, nil
}

func (s *service) cachedRender(ctx context.Context, apiKey string) (*Snapshot, error) {
	var snap *Snapshot
	err := s.store.ReadTx(ctx, apiKey, func(tx domain.SyncStoreReader) error {
		if !tx.Exists() {
			return nil
		}
		raw, err := tx.RawState(ctx)
		if err != nil {
			return err
		}
		if raw != nil && raw.Pending {
			return nil
		}
		render, err := tx.RenderState(ctx)
		if err != nil || !isRenderCurrent(render, tx.Seq()) {
			return err
		}
		rc, err := tx.RenderCache(ctx)
		if err != nil || rc == nil || !rendersSeq(rc.RenderedSeq, tx.Seq()) {
			return err
		}
		snap = &Snapshot{Data: rc.Data, ETag: rc.ETag, Cursor: tx.Seq()}
		return nil
	})
	return snap, err
}

func (s *service) v1ETag(ctx context.Context, tx domain.SyncStoreTx) (string, error) {
	raw, err := tx.RawState(ctx)
	if err != nil {
		return "", err
	}
	if raw != nil && raw.Seq == tx.Seq() {
		return raw.ETag, nil
	}
	if !tx.Exists() {
		return "", nil
	}
	if _, err := s.importPending(ctx, tx); err != nil {
		return "", err
	}
	return s.renderETag(ctx, tx)
}

func (s *service) renderETag(ctx context.Context, tx domain.SyncStoreTx) (string, error) {
	render, err := tx.RenderState(ctx)
	if err != nil {
		return "", err
	}
	if isRenderCurrent(render, tx.Seq()) {
		return render.ETag, nil
	}
	return etagFor(tx.Seq()), nil
}

func (s *service) PutContent(ctx context.Context, apiKey string, dev domain.DeviceInfo, ifMatch string, data []byte) (string, error) {
	s.warnLegacy(apiKey, dev)
	etag, err := s.storeRaw(ctx, apiKey, dev, ifMatch, data)
	if err != nil {
		return "", err
	}
	s.scheduleImport(apiKey)
	return etag, nil
}

func (s *service) storeRaw(ctx context.Context, apiKey string, dev domain.DeviceInfo, ifMatch string, data []byte) (string, error) {
	ctx, unlock, err := s.locks.lockForWrite(ctx, apiKey)
	if err != nil {
		return "", err
	}
	defer unlock()

	var etag string
	err = s.store.Tx(ctx, apiKey, func(tx domain.SyncStoreTx) error {
		if err := s.promoteLegacy(ctx, tx); err != nil {
			return err
		}
		if ifMatch != "" {
			cur, err := s.v1ETag(ctx, tx)
			if err != nil {
				return err
			}
			if cur == "" || cur != ifMatch {
				return ErrPreconditionFailed
			}
		}

		etag = rawETag()
		if err := tx.SetRawBlob(ctx, data, etag, tx.Seq(), true); err != nil {
			return err
		}
		device := dev
		device.ID = dev.Key()
		if device.ID == "" {
			device.ID = deviceLegacy
		}
		return tx.SetDeviceCursor(ctx, domain.DeviceCursor{Device: device, Cursor: tx.Seq(), Protocol: ProtocolV1})
	})
	return etag, err
}

func (s *service) RestoreHistory(ctx context.Context, apiKey string, id int) (*string, error) {
	data, err := s.repo.GetHistoryData(ctx, apiKey, id)
	if err != nil {
		return nil, err
	}
	b, err := backup.Decode(data, s.maxInflatedBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadPayload, err)
	}
	items, err := s.splitLenient(b)
	if err != nil {
		return nil, err
	}

	unlock, err := s.locks.lock(ctx, apiKey)
	if err != nil {
		return nil, err
	}
	defer unlock()

	var etag string
	err = s.store.Tx(ctx, apiKey, func(tx domain.SyncStoreTx) error {
		startSeq := tx.Seq()
		if err := tx.Clear(ctx); err != nil {
			return err
		}
		res, err := s.mergeBackup(ctx, tx, items, deviceRestore, nil)
		if err != nil {
			return err
		}
		newSeq, _, err := tx.Apply(ctx, res, deviceRestore)
		if err != nil {
			return err
		}
		if newSeq == startSeq {
			if err := s.refreshRenderCache(ctx, tx); err != nil {
				return err
			}
		}
		etag = rawETag()
		return tx.SetRawBlob(ctx, data, etag, tx.Seq(), false)
	})
	if err != nil {
		return nil, err
	}
	return &etag, nil
}

func (s *service) promoteLegacy(ctx context.Context, tx domain.SyncStoreTx) error {
	if tx.Exists() {
		return nil
	}
	raw, err := tx.RawState(ctx)
	if err != nil {
		return err
	}
	promotable, err := isPromotable(ctx, tx, raw)
	if err != nil || !promotable {
		return err
	}
	rc, err := tx.RenderCache(ctx)
	if err != nil || rc == nil || rc.RenderedSeq != nil {
		return err
	}
	return tx.SetRawBlob(ctx, rc.Data, rc.ETag, tx.Seq(), true)
}

func (s *service) importPending(ctx context.Context, tx domain.SyncStoreTx) (bool, error) {
	p, err := s.prepareImport(ctx, tx)
	if err != nil || p == nil {
		return false, err
	}
	return s.applyImport(ctx, tx, p)
}

type preparedImport struct {
	seq         int64
	rawETag     string
	start       time.Time
	backup      *pb.Backup
	items       []*merge.Item
	res         *merge.Result
	undecodable bool
}

func (s *service) prepareImport(ctx context.Context, tx domain.SyncStoreReader) (*preparedImport, error) {
	state, err := tx.RawState(ctx)
	if err != nil || state == nil || !state.Pending {
		return nil, err
	}
	raw, err := tx.RawBlob(ctx)
	if err != nil || raw == nil || !raw.Pending {
		return nil, err
	}

	p := &preparedImport{seq: tx.Seq(), rawETag: raw.ETag, start: time.Now()}
	p.backup, err = backup.Decode(raw.Data, s.maxInflatedBytes)
	if err == nil {
		p.items, err = s.splitLenient(p.backup)
	}
	if err != nil {
		s.logUnimportable(err)
		p.undecodable = true
		return p, nil
	}
	p.res, err = s.mergeBackup(ctx, tx, p.items, deviceLegacy, nil)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (s *service) logUnimportable(err error) {
	if errors.Is(err, backup.ErrTooLarge) {
		s.log.Error().Err(err).Msg("v1 payload exceeds the size limits derived from syncMaxBodySizeMB, serving it verbatim without importing")
		return
	}
	s.log.Error().Err(err).Msg("v1 payload cannot be decoded, serving it verbatim without importing")
}

func (s *service) applyImport(ctx context.Context, tx domain.SyncStoreTx, p *preparedImport) (bool, error) {
	if p.undecodable {
		return false, tx.MarkRawCurrent(ctx, tx.Seq())
	}
	writeStart := time.Now()
	seq, _, err := tx.Apply(ctx, p.res, deviceLegacy)
	if err != nil {
		return false, err
	}
	if err := tx.MarkRawCurrent(ctx, seq); err != nil {
		return false, err
	}
	s.log.Info().
		Int("manga", len(p.backup.BackupManga)).Int("categories", len(p.backup.BackupCategories)).
		Int("items", len(p.items)).Int("written", len(p.res.Writes)).
		Dur("took", time.Since(p.start)).Dur("locked", time.Since(writeStart)).
		Msg("imported v1 upload into the item store")
	return true, nil
}

func (s *service) splitLenient(b *pb.Backup) ([]*merge.Item, error) {
	items, dropped, err := backup.SplitDroppingInvalid(b)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadPayload, err)
	}
	if dropped > 0 {
		s.log.Warn().Int("dropped_items", dropped).Msg("dropped client-defined items with an invalid kind or key")
	}
	return items, nil
}

func splitBackup(b *pb.Backup) ([]*merge.Item, error) {
	items, err := backup.Split(b)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadPayload, err)
	}
	return items, nil
}

func (s *service) mergeBackup(ctx context.Context, tx domain.SyncStoreReader, items []*merge.Item, device string, deletedCategories []int64) (*merge.Result, error) {
	res, _, err := s.mergeWithView(ctx, tx, items, deletedCategories, uploader{device: device})
	return res, err
}

func (s *service) mergeWithView(ctx context.Context, tx domain.SyncStoreReader, items []*merge.Item, deletedCategories []int64, up uploader) (*merge.Result, *storeView, error) {
	tombstones := make([]merge.Tombstone, 0, len(deletedCategories))
	for _, uid := range deletedCategories {
		tombstones = append(tombstones, merge.Tombstone{Kind: merge.KindCategory, Key: "uid:" + strconv.FormatInt(uid, 10)})
	}

	view, err := loadStoreView(ctx, tx, items, tombstones)
	if err != nil {
		return nil, nil, err
	}
	// The two steps below rewrite items in place: safe because a recomputed merge splits the backup afresh and ReadTx never runs its callback twice.
	unlinked, err := dropStaleTrackers(ctx, tx, view, items, up)
	if err != nil {
		return nil, nil, err
	}
	var lackingTrackers []string
	for _, it := range items {
		if up.known.Preserve(it, view.Get(it.Kind, it.Key)) {
			lackingTrackers = append(lackingTrackers, it.Key)
		}
	}

	res := merge.Merge(view, merge.Request{DeviceID: up.device, Items: withoutUnnamedSources(items), Tombstones: tombstones})
	alsoReturn(res, merge.KindTracking, unlinked)
	alsoReturn(res, merge.KindManga, lackingTrackers)
	return res, view, nil
}

func alsoReturn(res *merge.Result, kind merge.Kind, keys []string) {
	if len(keys) == 0 {
		return
	}
	res.ReturnKeys[kind] = append(res.ReturnKeys[kind], keys...)
	res.ChangedForClient = true
}

func withoutUnnamedSources(items []*merge.Item) []*merge.Item {
	if !slices.ContainsFunc(items, backup.IsUnnamedSource) {
		return items
	}
	named := make([]*merge.Item, 0, len(items))
	for _, it := range items {
		if !backup.IsUnnamedSource(it) {
			named = append(named, it)
		}
	}
	return named
}

func (s *service) DeleteItems(ctx context.Context, apiKey string, dev domain.DeviceInfo, tombstones []merge.Tombstone) (int, error) {
	var (
		applied int
		changes domain.SyncChanges
	)
	err := s.writeTx(ctx, apiKey, func(ctx context.Context, tx domain.SyncStoreTx) error {
		res, view, err := s.deletionResult(ctx, tx, tombstones, dev.Key())
		if err != nil {
			return err
		}
		_, appliedTombstones, err := tx.Apply(ctx, res, dev.Key())
		if err != nil {
			return err
		}
		applied = appliedTombstones
		changes = s.countApplied(ctx, tx, view, res, appliedTombstones)
		return nil
	})
	if err != nil {
		return 0, err
	}
	s.sessions.merged(apiKey, dev, mergeObservation{changes: changes})
	return applied, nil
}

func (s *service) deletionResult(ctx context.Context, tx domain.SyncStoreReader, tombstones []merge.Tombstone, device string) (*merge.Result, *storeView, error) {
	unlinks, others := splitUnlinks(tombstones)
	view, err := loadStoreView(ctx, tx, nil, others)
	if err != nil {
		return nil, nil, err
	}
	res := merge.Merge(view, merge.Request{DeviceID: device, Tombstones: others})
	if err := applyUnlinks(ctx, tx, view, res, unlinks); err != nil {
		return nil, nil, err
	}
	return res, view, nil
}

type storeView struct {
	items      map[merge.Kind]map[string]*merge.Item
	categories []*merge.Item
}

func loadStoreView(ctx context.Context, tx domain.SyncStoreReader, items []*merge.Item, tombstones []merge.Tombstone) (*storeView, error) {
	keys := map[merge.Kind][]string{}
	for _, it := range items {
		if it.Kind != merge.KindCategory {
			keys[it.Kind] = append(keys[it.Kind], it.Key)
		}
	}
	for _, tb := range tombstones {
		if tb.Kind != merge.KindCategory {
			keys[tb.Kind] = append(keys[tb.Kind], tb.Key)
		}
	}
	view := &storeView{items: map[merge.Kind]map[string]*merge.Item{}}
	clientKeys := map[merge.Kind][]string{}
	for kind, ks := range keys {
		if merge.IsCustomKind(kind) {
			clientKeys[kind] = ks
			view.items[kind] = make(map[string]*merge.Item, len(ks))
			continue
		}
		found, err := lookupItems(ctx, tx, kind, ks)
		if err != nil {
			return nil, err
		}
		view.items[kind] = found
	}
	if len(clientKeys) > 0 {
		found, err := tx.ItemsByKeys(ctx, clientKeys)
		if err != nil {
			return nil, err
		}
		for _, it := range found {
			view.items[it.Kind][it.Key] = it
		}
	}
	cats, err := tx.Categories(ctx)
	if err != nil {
		return nil, err
	}
	view.categories = cats
	view.items[merge.KindCategory] = make(map[string]*merge.Item, len(cats))
	for _, c := range cats {
		view.items[merge.KindCategory][c.Key] = c
	}
	return view, nil
}

const fullScanMinKeys = 500

func lookupItems(ctx context.Context, tx domain.SyncStoreReader, kind merge.Kind, keys []string) (map[string]*merge.Item, error) {
	if len(keys) > fullScanMinKeys {
		n, err := tx.CountOfKind(ctx, kind)
		if err != nil {
			return nil, err
		}
		if n <= 2*len(keys) {
			all, err := tx.ItemsOfKind(ctx, kind)
			if err != nil {
				return nil, err
			}
			out := make(map[string]*merge.Item, len(all))
			for _, it := range all {
				out[it.Key] = it
			}
			return out, nil
		}
	}
	return tx.GetItems(ctx, kind, keys)
}

func (v *storeView) Get(kind merge.Kind, key string) *merge.Item {
	return v.items[kind][key]
}

func (v *storeView) SameContent(a, b *merge.Item) bool {
	return sameRefs(a.Refs, b.Refs) && backup.SameContent(a.Kind, a.Payload, b.Payload)
}

func sameRefs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	as, bs := slices.Clone(a), slices.Clone(b)
	slices.Sort(as)
	slices.Sort(bs)
	return slices.Equal(as, bs)
}

func (v *storeView) CategoryByName(name string) *merge.Item {
	for _, c := range v.categories {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func (s *service) delta(ctx context.Context, tx domain.SyncStoreReader, cursor int64, device string, res *merge.Result) (out *pb.Backup, sent int, changed bool, err error) {
	since, err := tx.ItemsSince(ctx, cursor)
	if err != nil {
		return nil, 0, false, err
	}
	if since, err = withoutSupersededUnlinks(ctx, tx, since); err != nil {
		return nil, 0, false, err
	}
	sent = newsForDevice(since, cursor, device, res)

	want := itemSet{}

	changed = res.ChangedForClient
	for _, it := range since {
		switch {
		case it.Kind == merge.KindCategory:
			want.add(it)
			if changedByAnotherDevice(it, cursor, device) {
				changed = true
			}
		case it.OriginDevice == device:
		default:
			want.add(it)
			changed = true
		}
	}

	if err := want.addReturned(ctx, tx, res); err != nil {
		return nil, 0, false, err
	}

	out, err = want.render(ctx, tx)
	return out, sent, changed, err
}

func (s *service) refreshRenderCache(ctx context.Context, tx domain.SyncStoreTx) error {
	rendered, err := s.renderAll(ctx, tx)
	if err != nil {
		return err
	}
	data, err := backup.Encode(rendered)
	if err != nil {
		return err
	}
	return tx.SetRenderCache(ctx, data, etagFor(tx.Seq()), tx.Seq())
}

func (s *service) currentRender(ctx context.Context, tx domain.SyncStoreTx) (*domain.RenderCache, error) {
	render, err := tx.RenderState(ctx)
	if err != nil {
		return nil, err
	}
	if !isRenderCurrent(render, tx.Seq()) {
		if err := s.refreshRenderCache(ctx, tx); err != nil {
			return nil, err
		}
	}
	return tx.RenderCache(ctx)
}
