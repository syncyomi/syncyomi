package sync

import (
	"cmp"
	"slices"
	"strings"
	gosync "sync"
	"time"
	"unicode/utf8"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

const (
	idleLimitWithoutStart = 2 * time.Minute
	idleLimitAfterStart   = 30 * time.Minute
	maxOpenSessionsPerKey = 50

	maxSessionDeviceKeyBytes = 128
)

func sessionDeviceKey(dev domain.DeviceInfo) string {
	return strings.ToValidUTF8(dev.Key(), "")
}

func isTrackable(apiKey string, dev domain.DeviceInfo) bool {
	key := sessionDeviceKey(dev)
	return apiKey != "" && key != "" && len(key) <= maxSessionDeviceKeyBytes
}

type mergeObservation struct {
	full          bool
	uploadedItems int
	sentItems     int
	bytesReceived int64
	changes       domain.SyncChanges
}

type closedSync struct {
	apiKey     string
	entry      domain.SyncLogEntry
	sawRequest bool
	hasMerged  bool
}

type syncSession struct {
	deviceID      string
	deviceName    string
	startedAt     time.Time
	lastActiveAt  time.Time
	startReported bool
	sawRequest    bool
	hasMerged     bool
	inFlight      int
	full          bool
	uploadedItems int
	sentItems     int
	bytesReceived int64
	changes       domain.SyncChanges
	progress      sessionProgress
}

func (s *syncSession) kind() domain.SyncLogKind {
	if s.full {
		return domain.SyncLogKindFull
	}
	return domain.SyncLogKindDelta
}

func (s *syncSession) protocol() string {
	if s.sawRequest {
		return ProtocolV2
	}
	return ""
}

func (s *syncSession) idleLimit() time.Duration {
	if s.startReported {
		return idleLimitAfterStart
	}
	return idleLimitWithoutStart
}

func (s *syncSession) isIdle(now time.Time) bool {
	return s.inFlight == 0 && now.Sub(s.lastActiveAt) >= s.idleLimit()
}

func (s *syncSession) abandon(apiKey string) []closedSync {
	if !s.hasMerged && !s.startReported {
		return nil
	}
	return []closedSync{s.close(apiKey, domain.SyncLogStatusUnreported, "", s.lastActiveAt)}
}

func (s *syncSession) close(apiKey string, status domain.SyncLogStatus, message string, finishedAt time.Time) closedSync {
	return closedSync{
		apiKey:     apiKey,
		sawRequest: s.sawRequest,
		hasMerged:  s.hasMerged,
		entry: domain.SyncLogEntry{
			DeviceID:      s.deviceID,
			DeviceName:    s.deviceName,
			Protocol:      s.protocol(),
			Kind:          s.kind(),
			Status:        status,
			Message:       message,
			StartedAt:     s.startedAt,
			FinishedAt:    finishedAt,
			DurationMS:    finishedAt.Sub(s.startedAt).Milliseconds(),
			UploadedItems: s.uploadedItems,
			SentItems:     s.sentItems,
			BytesReceived: s.bytesReceived,
			Changes:       s.changes,
		},
	}
}

type sessionTracker struct {
	mu       gosync.Mutex
	now      func() time.Time
	onClosed func(closedSync)
	open     map[string]map[string]*syncSession
}

func newSessionTracker(now func() time.Time, onClosed func(closedSync)) *sessionTracker {
	return &sessionTracker{now: now, onClosed: onClosed, open: map[string]map[string]*syncSession{}}
}

func (t *sessionTracker) emit(closed []closedSync) {
	for _, c := range closed {
		t.onClosed(c)
	}
}

func (t *sessionTracker) touchLocked(apiKey string, dev domain.DeviceInfo, now time.Time) (*syncSession, []closedSync) {
	sessions := t.open[apiKey]
	if sessions == nil {
		sessions = map[string]*syncSession{}
		t.open[apiKey] = sessions
	}
	device := sessionDeviceKey(dev)
	session := sessions[device]
	var evicted []closedSync
	if session == nil {
		evicted = t.makeRoomLocked(apiKey)
		session = &syncSession{deviceID: device, startedAt: now}
		sessions[device] = session
	}
	session.lastActiveAt = now
	if name := domain.CleanDeviceLabel(dev.Name); name != "" {
		session.deviceName = name
	}
	return session, evicted
}

func (t *sessionTracker) makeRoomLocked(apiKey string) []closedSync {
	sessions := t.open[apiKey]
	var evicted []closedSync
	for len(sessions) >= maxOpenSessionsPerKey {
		victim := ""
		for key, s := range sessions {
			if victim == "" || s.evictsBefore(sessions[victim]) {
				victim = key
			}
		}
		evicted = append(evicted, sessions[victim].abandon(apiKey)...)
		delete(sessions, victim)
	}
	return evicted
}

func (s *syncSession) evictionRank() int {
	switch {
	case s.inFlight > 0:
		return 2
	case s.hasMerged || s.startReported:
		return 1
	}
	return 0
}

func (s *syncSession) evictsBefore(o *syncSession) bool {
	return cmp.Or(cmp.Compare(s.evictionRank(), o.evictionRank()), s.lastActiveAt.Compare(o.lastActiveAt)) < 0
}

func (t *sessionTracker) observe(apiKey string, dev domain.DeviceInfo, update func(*syncSession)) {
	if !isTrackable(apiKey, dev) {
		return
	}
	t.mu.Lock()
	session, evicted := t.touchLocked(apiKey, dev, t.now())
	update(session)
	t.mu.Unlock()
	t.emit(evicted)
}

func (t *sessionTracker) request(apiKey string, dev domain.DeviceInfo) (finished func()) {
	_, finished = t.openRequest(apiKey, dev)
	return finished
}

func (t *sessionTracker) openRequest(apiKey string, dev domain.DeviceInfo) (session *syncSession, finished func()) {
	t.observe(apiKey, dev, func(s *syncSession) {
		s.sawRequest = true
		s.inFlight++
		session = s
	})
	if session == nil {
		return nil, func() {}
	}
	var once gosync.Once
	return session, func() {
		once.Do(func() {
			t.mu.Lock()
			defer t.mu.Unlock()
			session.inFlight--
			session.lastActiveAt = t.now()
		})
	}
}

func (t *sessionTracker) merged(apiKey string, dev domain.DeviceInfo, o mergeObservation) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.open[apiKey][sessionDeviceKey(dev)]
	if s == nil {
		return
	}
	s.lastActiveAt = t.now()
	s.sawRequest = true
	s.hasMerged = true
	s.full = s.full || o.full
	s.uploadedItems += o.uploadedItems
	s.sentItems += o.sentItems
	s.bytesReceived += o.bytesReceived
	s.changes = s.changes.Plus(o.changes)
}

// started treats a second start report as a new sync, because a client that crashed never reports the end of the first.
func (t *sessionTracker) started(apiKey string, dev domain.DeviceInfo) {
	if !isTrackable(apiKey, dev) {
		return
	}
	t.mu.Lock()
	now := t.now()
	var closed []closedSync
	device := sessionDeviceKey(dev)
	if previous := t.open[apiKey][device]; previous != nil && previous.startReported && previous.sawRequest {
		closed = previous.abandon(apiKey)
		delete(t.open[apiKey], device)
	}
	session, evicted := t.touchLocked(apiKey, dev, now)
	session.startReported = true
	t.mu.Unlock()
	t.emit(append(closed, evicted...))
}

func (t *sessionTracker) finish(apiKey string, dev domain.DeviceInfo, status domain.SyncLogStatus, message string) (closed closedSync, wasOpen bool) {
	if !isTrackable(apiKey, dev) {
		return closedSync{}, false
	}
	t.mu.Lock()
	now := t.now()
	device := sessionDeviceKey(dev)
	session := t.open[apiKey][device]
	wasOpen = session != nil
	if !wasOpen {
		session = &syncSession{deviceID: device, startedAt: now}
	}
	if name := domain.CleanDeviceLabel(dev.Name); name != "" {
		session.deviceName = name
	}
	t.removeLocked(apiKey, device)
	closed = session.close(apiKey, status, failureMessage(status, message), now)
	t.mu.Unlock()
	t.onClosed(closed)
	return closed, wasOpen
}

func (t *sessionTracker) removeLocked(apiKey, device string) {
	delete(t.open[apiKey], device)
	if len(t.open[apiKey]) == 0 {
		delete(t.open, apiKey)
	}
}

func failureMessage(status domain.SyncLogStatus, message string) string {
	if status != domain.SyncLogStatusFailed && status != domain.SyncLogStatusError {
		return ""
	}
	message = strings.ToValidUTF8(message, "")
	if utf8.RuneCountInString(message) > domain.SyncLogMaxMessageRunes {
		message = string([]rune(message)[:domain.SyncLogMaxMessageRunes])
	}
	return message
}

func (t *sessionTracker) expireIdle() {
	t.closeWhere(func(s *syncSession, now time.Time) bool { return s.isIdle(now) })
}

func (t *sessionTracker) closeAll() {
	t.closeWhere(func(*syncSession, time.Time) bool { return true })
}

func (t *sessionTracker) closeWhere(due func(s *syncSession, now time.Time) bool) {
	t.mu.Lock()
	now := t.now()
	var closed []closedSync
	for apiKey, sessions := range t.open {
		for device, s := range sessions {
			if due(s, now) {
				closed = append(closed, s.abandon(apiKey)...)
				t.removeLocked(apiKey, device)
			}
		}
	}
	t.mu.Unlock()
	slices.SortFunc(closed, func(a, b closedSync) int { return a.entry.StartedAt.Compare(b.entry.StartedAt) })
	t.emit(closed)
}

func (t *sessionTracker) openSyncs(apiKey string) []domain.OpenSync {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]domain.OpenSync, 0, len(t.open[apiKey]))
	for _, s := range t.open[apiKey] {
		out = append(out, domain.OpenSync{
			DeviceID:      s.deviceID,
			DeviceName:    s.deviceName,
			Protocol:      s.protocol(),
			Kind:          s.kind(),
			StartedAt:     s.startedAt,
			LastActiveAt:  s.lastActiveAt,
			UploadedItems: s.uploadedItems,
			SentItems:     s.sentItems,
			BytesReceived: s.bytesReceived,
			Changes:       s.changes,
		})
	}
	slices.SortFunc(out, func(a, b domain.OpenSync) int {
		return cmp.Or(a.StartedAt.Compare(b.StartedAt), cmp.Compare(a.DeviceID, b.DeviceID))
	})
	return out
}
