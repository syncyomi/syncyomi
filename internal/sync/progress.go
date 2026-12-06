package sync

import (
	"cmp"
	"context"
	"slices"
	"sync/atomic"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

const progressQuietLimit = idleLimitWithoutStart

type UploadInfo struct {
	Full          bool
	Part          *Part
	ExpectedBytes int64
}

type sessionProgress struct {
	active        map[*RequestProgress]struct{}
	full          bool
	partsTotal    int
	partsDone     map[int]struct{}
	finishedBytes int64
	activeAt      time.Time
	displayName   string
	nameResolved  bool
}

type sessionSnapshot struct {
	domain.SyncProgress
	nameResolved bool
}

type RequestProgress struct {
	tracker  *sessionTracker
	log      zerolog.Logger
	apiKey   string
	device   string
	upload   UploadInfo
	received atomic.Int64
	readAt   atomic.Int64
	stage    domain.SyncStage
	ended    bool
}

func stageRank(stage domain.SyncStage) int {
	switch stage {
	case domain.SyncStageReceiving:
		return 1
	case domain.SyncStageMerging:
		return 2
	case domain.SyncStageSending:
		return 3
	default:
		return 0
	}
}

func (sp *sessionProgress) attach(p *RequestProgress) {
	if sp.active == nil {
		sp.active = map[*RequestProgress]struct{}{}
	}
	sp.active[p] = struct{}{}
	sp.full = sp.full || p.upload.Full || p.upload.Part != nil
	if part := p.upload.Part; part != nil && part.Count != sp.partsTotal {
		sp.partsTotal, sp.partsDone = part.Count, map[int]struct{}{}
	}
}

func (sp *sessionProgress) detach(p *RequestProgress, completed bool) {
	if _, attached := sp.active[p]; !attached {
		return
	}
	delete(sp.active, p)
	sp.finishedBytes += p.received.Load()
	if part := p.upload.Part; completed && part != nil && part.Count == sp.partsTotal {
		sp.partsDone[part.Index] = struct{}{}
	}
}

func (s *syncSession) snapshot() sessionSnapshot {
	sp := &s.progress
	out := domain.SyncProgress{
		DeviceID:       s.deviceID,
		DeviceName:     cmp.Or(sp.displayName, s.deviceName),
		Kind:           domain.SyncLogKindDelta,
		Stage:          domain.SyncStageWaiting,
		BytesReceived:  sp.finishedBytes,
		UploadedItems:  s.uploadedItems,
		SentItems:      s.sentItems,
		StartedAt:      s.startedAt,
		LastActivityAt: s.lastActiveAt,
	}
	if sp.activeAt.After(out.LastActivityAt) {
		out.LastActivityAt = sp.activeAt
	}
	if s.full || sp.full {
		out.Kind = domain.SyncLogKindFull
	}
	if sp.partsTotal > 0 {
		out.Parts = &domain.SyncProgressParts{Done: len(sp.partsDone), Total: sp.partsTotal}
	}
	lengthUnknown := false
	for p := range sp.active {
		if stageRank(p.stage) > stageRank(out.Stage) {
			out.Stage = p.stage
		}
		out.Bytes.Received += p.received.Load()
		out.Bytes.Expected += max(p.upload.ExpectedBytes, 0)
		lengthUnknown = lengthUnknown || p.upload.ExpectedBytes < 0
		if readAt := p.readAt.Load(); readAt != 0 {
			if at := time.Unix(0, readAt).UTC(); at.After(out.LastActivityAt) {
				out.LastActivityAt = at
			}
		}
	}
	if lengthUnknown {
		out.Bytes.Expected = 0
	}
	out.BytesReceived += out.Bytes.Received
	return sessionSnapshot{SyncProgress: out, nameResolved: sp.nameResolved}
}

func (s *syncSession) isSyncing(now time.Time) bool {
	return s.sawRequest && (s.inFlight > 0 || now.Sub(s.lastActiveAt) < progressQuietLimit)
}

func (t *sessionTracker) beginRequest(log zerolog.Logger, apiKey string, dev domain.DeviceInfo, upload UploadInfo) *RequestProgress {
	if t == nil || !isTrackable(apiKey, dev) {
		return nil
	}
	p := &RequestProgress{
		tracker: t, log: log, apiKey: apiKey, device: sessionDeviceKey(dev), upload: upload, stage: domain.SyncStageReceiving,
	}
	p.update("begin", func(sp *sessionProgress) { sp.attach(p) })
	return p
}

func (p *RequestProgress) guard(hook string) {
	if recovered := recover(); recovered != nil {
		p.log.Debug().Str("hook", hook).Interface("panic", recovered).Msg("sync progress reporting failed; the sync carries on")
	}
}

func (p *RequestProgress) update(hook string, change func(*sessionProgress)) {
	if p == nil {
		return
	}
	defer p.guard(hook)
	t := p.tracker
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	session := t.open[p.apiKey][p.device]
	if session == nil || p.ended {
		return
	}
	session.progress.activeAt = now
	change(&session.progress)
}

func (p *RequestProgress) advance(stage domain.SyncStage) {
	p.update(string(stage), func(sp *sessionProgress) {
		p.stage = stage
		sp.attach(p)
	})
}

func (p *RequestProgress) Received(total int64) {
	if p == nil {
		return
	}
	defer p.guard("received")
	p.received.Store(total)
	p.readAt.Store(p.tracker.now().UnixNano())
}

func (p *RequestProgress) Merging() { p.advance(domain.SyncStageMerging) }

func (p *RequestProgress) Sending() { p.advance(domain.SyncStageSending) }

func (p *RequestProgress) End(completed bool) {
	p.update("end", func(sp *sessionProgress) {
		sp.detach(p, completed)
		p.ended = true
	})
}

func (t *sessionTracker) hasOpenSync(apiKey string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.open[apiKey]) > 0
}

func (t *sessionTracker) progress(apiKey string) []sessionSnapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	out := make([]sessionSnapshot, 0, len(t.open[apiKey]))
	for _, s := range t.open[apiKey] {
		if s.isSyncing(now) {
			out = append(out, s.snapshot())
		}
	}
	slices.SortFunc(out, func(a, b sessionSnapshot) int {
		return cmp.Or(a.StartedAt.Compare(b.StartedAt), cmp.Compare(a.DeviceID, b.DeviceID))
	})
	return out
}

func (t *sessionTracker) syncing(apiKey string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	count := 0
	for _, s := range t.open[apiKey] {
		if s.isSyncing(now) {
			count++
		}
	}
	return count
}

func (t *sessionTracker) rememberDisplayNames(apiKey string, names map[string]string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for device, s := range t.open[apiKey] {
		if !s.progress.nameResolved {
			s.progress.displayName, s.progress.nameResolved = names[device], true
		}
	}
}

func (s *service) TrackSyncRequest(apiKey string, dev domain.DeviceInfo, upload UploadInfo) *RequestProgress {
	return s.sessions.beginRequest(s.log, apiKey, dev, upload)
}

func (s *service) SyncProgress(ctx context.Context, apiKey string) ([]domain.SyncProgress, error) {
	open := s.sessions.progress(apiKey)
	if len(open) == 0 {
		if s.sessions.hasOpenSync(apiKey) {
			return []domain.SyncProgress{}, nil
		}
		keys, err := s.apiRepo.GetKeys(ctx)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(keys, func(k domain.APIKey) bool { return k.Key == apiKey }) {
			return nil, domain.ErrNotFound
		}
		return []domain.SyncProgress{}, nil
	}

	if slices.ContainsFunc(open, func(o sessionSnapshot) bool { return !o.nameResolved }) {
		s.resolveDisplayNames(ctx, apiKey, open)
	}
	out := make([]domain.SyncProgress, len(open))
	for i, o := range open {
		out[i] = o.SyncProgress
	}
	return out, nil
}

func (s *service) resolveDisplayNames(ctx context.Context, apiKey string, open []sessionSnapshot) {
	devices, err := s.repo.ListDevices(ctx, apiKey)
	if err != nil {
		s.log.Debug().Err(err).Msg("could not look up device names for the sync progress")
		return
	}
	names := make(map[string]string, len(devices))
	for _, d := range devices {
		names[d.DeviceID] = d.DisplayName
	}
	s.sessions.rememberDisplayNames(apiKey, names)
	for i := range open {
		if name := names[open[i].DeviceID]; name != "" && !open[i].nameResolved {
			open[i].DeviceName = name
		}
	}
}
