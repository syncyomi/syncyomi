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
	sessionIdleTimeout    = 2 * time.Minute
	maxOpenSessionsPerKey = 50

	maxSessionDeviceKeyBytes = 128
)

func isTrackable(dev domain.DeviceInfo) bool {
	key := dev.Key()
	return key != "" && len(key) <= maxSessionDeviceKeyBytes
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
}

type syncSession struct {
	deviceID      string
	deviceName    string
	startedAt     time.Time
	lastActiveAt  time.Time
	startReported bool
	sawRequest    bool
	full          bool
	uploadedItems int
	sentItems     int
	bytesReceived int64
	changes       domain.SyncChanges
}

func (s *syncSession) kind() string {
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

func (s *syncSession) close(apiKey, status, message string, finishedAt time.Time) closedSync {
	return closedSync{
		apiKey:     apiKey,
		sawRequest: s.sawRequest,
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

// sessionTracker only observes: the protocol itself keeps no state between requests.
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
	session := sessions[dev.Key()]
	var evicted []closedSync
	if session == nil {
		evicted = t.makeRoomLocked(apiKey, now)
		session = &syncSession{deviceID: dev.Key(), startedAt: now}
		sessions[dev.Key()] = session
	}
	session.lastActiveAt = now
	if name := domain.CleanDeviceLabel(dev.Name); name != "" {
		session.deviceName = name
	}
	return session, evicted
}

func (t *sessionTracker) makeRoomLocked(apiKey string, now time.Time) []closedSync {
	sessions := t.open[apiKey]
	var evicted []closedSync
	for len(sessions) >= maxOpenSessionsPerKey {
		oldest := ""
		for key, s := range sessions {
			if oldest == "" || s.startedAt.Before(sessions[oldest].startedAt) {
				oldest = key
			}
		}
		evicted = append(evicted, sessions[oldest].close(apiKey, domain.SyncLogStatusUnreported, "", sessions[oldest].lastActiveAt))
		delete(sessions, oldest)
	}
	return evicted
}

func (t *sessionTracker) observe(apiKey string, dev domain.DeviceInfo, update func(*syncSession)) {
	if !isTrackable(dev) {
		return
	}
	t.mu.Lock()
	session, evicted := t.touchLocked(apiKey, dev, t.now())
	update(session)
	t.mu.Unlock()
	t.emit(evicted)
}

func (t *sessionTracker) request(apiKey string, dev domain.DeviceInfo) {
	t.observe(apiKey, dev, func(s *syncSession) { s.sawRequest = true })
}

func (t *sessionTracker) merged(apiKey string, dev domain.DeviceInfo, o mergeObservation) {
	t.observe(apiKey, dev, func(s *syncSession) {
		s.sawRequest = true
		s.full = s.full || o.full
		s.uploadedItems += o.uploadedItems
		s.sentItems += o.sentItems
		s.bytesReceived += o.bytesReceived
		s.changes = s.changes.Plus(o.changes)
	})
}

// started treats a second start report as a new sync, because a client that crashed never reports the end of the first.
func (t *sessionTracker) started(apiKey string, dev domain.DeviceInfo) {
	if !isTrackable(dev) {
		return
	}
	t.mu.Lock()
	now := t.now()
	var closed []closedSync
	if previous := t.open[apiKey][dev.Key()]; previous != nil && previous.startReported {
		closed = append(closed, previous.close(apiKey, domain.SyncLogStatusUnreported, "", previous.lastActiveAt))
		delete(t.open[apiKey], dev.Key())
	}
	session, evicted := t.touchLocked(apiKey, dev, now)
	session.startReported = true
	t.mu.Unlock()
	t.emit(append(closed, evicted...))
}

func (t *sessionTracker) finish(apiKey string, dev domain.DeviceInfo, status, message string) {
	if !isTrackable(dev) {
		return
	}
	t.mu.Lock()
	now := t.now()
	session := t.open[apiKey][dev.Key()]
	if session == nil {
		session = &syncSession{deviceID: dev.Key(), startedAt: now}
	}
	if name := domain.CleanDeviceLabel(dev.Name); name != "" {
		session.deviceName = name
	}
	t.removeLocked(apiKey, dev.Key())
	closed := session.close(apiKey, status, failureMessage(status, message), now)
	t.mu.Unlock()
	t.onClosed(closed)
}

func (t *sessionTracker) removeLocked(apiKey, device string) {
	delete(t.open[apiKey], device)
	if len(t.open[apiKey]) == 0 {
		delete(t.open, apiKey)
	}
}

func failureMessage(status, message string) string {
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
	t.closeWhere(func(s *syncSession, now time.Time) bool { return now.Sub(s.lastActiveAt) >= sessionIdleTimeout })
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
				closed = append(closed, s.close(apiKey, domain.SyncLogStatusUnreported, "", s.lastActiveAt))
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
