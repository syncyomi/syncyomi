package sync

import (
	"fmt"
	"strings"
	gosync "sync"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

type fakeClock struct {
	mu  gosync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 12, 7, 14, 25, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type closedLog struct {
	mu     gosync.Mutex
	closed []closedSync
}

func (l *closedLog) add(c closedSync) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = append(l.closed, c)
}

func (l *closedLog) all() []closedSync {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]closedSync(nil), l.closed...)
}

func (l *closedLog) only(t *testing.T) closedSync {
	t.Helper()
	closed := l.all()
	if len(closed) != 1 {
		t.Fatalf("closed sessions = %+v, want exactly one", closed)
	}
	return closed[0]
}

func newTestTracker() (*sessionTracker, *fakeClock, *closedLog) {
	clock, log := newFakeClock(), &closedLog{}
	return newSessionTracker(clock.Now, log.add), clock, log
}

var phone = domain.DeviceInfo{ID: "phone-1", Name: "Pixel"}

func mergedRequest(tracker *sessionTracker, apiKey string, dev domain.DeviceInfo, o mergeObservation) {
	finished := tracker.request(apiKey, dev)
	defer finished()
	tracker.merged(apiKey, dev, o)
}

func TestSessionTracker_OpensOnTheFirstRequest(t *testing.T) {
	tracker, clock, _ := newTestTracker()

	tracker.request("key1", phone)()

	open := tracker.openSyncs("key1")
	if len(open) != 1 {
		t.Fatalf("open sessions = %+v, want one", open)
	}
	want := domain.OpenSync{DeviceID: "phone-1", DeviceName: "Pixel", Protocol: ProtocolV2, Kind: domain.SyncLogKindDelta, StartedAt: clock.Now(), LastActiveAt: clock.Now()}
	if open[0] != want {
		t.Errorf("open session = %+v, want %+v", open[0], want)
	}
}

func TestSessionTracker_OpensOnTheStartEventAndRequestsJoinIt(t *testing.T) {
	tracker, clock, log := newTestTracker()
	startedAt := clock.Now()

	tracker.started("key1", phone)
	clock.Advance(3 * time.Second)
	tracker.request("key1", phone)()
	clock.Advance(2 * time.Second)
	tracker.finish("key1", phone, domain.SyncLogStatusSuccess, "")

	got := log.only(t)
	if !got.entry.StartedAt.Equal(startedAt) || got.entry.DurationMS != 5000 {
		t.Errorf("started %v for %d ms, want %v for 5000 ms", got.entry.StartedAt, got.entry.DurationMS, startedAt)
	}
	if len(tracker.openSyncs("key1")) != 0 {
		t.Errorf("session still open after the terminal event")
	}
}

func TestSessionTracker_AccumulatesAcrossMergeCalls(t *testing.T) {
	tracker, _, log := newTestTracker()

	mergedRequest(tracker, "key1", phone, mergeObservation{uploadedItems: 3, sentItems: 1, bytesReceived: 100, changes: domain.SyncChanges{MangaAdded: 1, ChaptersRead: 2}})
	mergedRequest(tracker, "key1", phone, mergeObservation{uploadedItems: 2, sentItems: 4, bytesReceived: 50, changes: domain.SyncChanges{MangaAdded: 2, CategoriesRenamed: 1}})
	tracker.finish("key1", phone, domain.SyncLogStatusSuccess, "")

	got := log.only(t).entry
	wantChanges := domain.SyncChanges{MangaAdded: 3, ChaptersRead: 2, CategoriesRenamed: 1}
	if got.UploadedItems != 5 || got.SentItems != 5 || got.BytesReceived != 150 || got.Changes != wantChanges {
		t.Errorf("entry = %+v, want 5 uploaded, 5 sent, 150 bytes, changes %+v", got, wantChanges)
	}
	if got.Kind != domain.SyncLogKindDelta || got.Protocol != ProtocolV2 || got.Status != domain.SyncLogStatusSuccess {
		t.Errorf("entry = %s %s %s, want a successful v2 delta", got.Protocol, got.Kind, got.Status)
	}
}

func TestSessionTracker_AccumulatesPartsArrivingConcurrently(t *testing.T) {
	tracker, _, log := newTestTracker()
	const parts = 64

	var wg gosync.WaitGroup
	for range parts {
		wg.Go(func() {
			tracker.request("key1", phone)()
			mergedRequest(tracker, "key1", phone, mergeObservation{full: true, uploadedItems: 10, sentItems: 1, bytesReceived: 7, changes: domain.SyncChanges{ChaptersAdded: 9, MangaAdded: 1}})
			_ = tracker.openSyncs("key1")
		})
	}
	wg.Wait()
	tracker.finish("key1", phone, domain.SyncLogStatusSuccess, "")

	got := log.only(t).entry
	wantChanges := domain.SyncChanges{ChaptersAdded: 9 * parts, MangaAdded: parts}
	if got.Kind != domain.SyncLogKindFull || got.UploadedItems != 10*parts || got.SentItems != parts || got.BytesReceived != 7*parts || got.Changes != wantChanges {
		t.Errorf("entry = %+v, want one full sync summing %d parts", got, parts)
	}
}

func TestSessionTracker_ClosesOnEachTerminalEvent(t *testing.T) {
	long := strings.Repeat("é", domain.SyncLogMaxMessageRunes+20)
	tests := []struct {
		status      domain.SyncLogStatus
		message     string
		wantMessage string
	}{
		{domain.SyncLogStatusSuccess, "ignored", ""},
		{domain.SyncLogStatusFailed, "HTTP 413", "HTTP 413"},
		{domain.SyncLogStatusError, long, strings.Repeat("é", domain.SyncLogMaxMessageRunes)},
		{domain.SyncLogStatusCancelled, "ignored", ""},
	}
	for _, tc := range tests {
		t.Run(string(tc.status), func(t *testing.T) {
			tracker, _, log := newTestTracker()
			tracker.request("key1", phone)()

			tracker.finish("key1", phone, tc.status, tc.message)

			got := log.only(t).entry
			if got.Status != tc.status || got.Message != tc.wantMessage {
				t.Errorf("entry = %q %q, want %q %q", got.Status, got.Message, tc.status, tc.wantMessage)
			}
			if len(tracker.openSyncs("key1")) != 0 {
				t.Error("session still open after the terminal event")
			}
		})
	}
}

func TestSessionTracker_TerminalEventWithoutASessionStillCloses(t *testing.T) {
	tracker, clock, log := newTestTracker()

	tracker.finish("key1", phone, domain.SyncLogStatusFailed, "no network")

	got := log.only(t)
	want := domain.SyncLogEntry{DeviceID: "phone-1", DeviceName: "Pixel", Kind: domain.SyncLogKindDelta, Status: domain.SyncLogStatusFailed, Message: "no network", StartedAt: clock.Now(), FinishedAt: clock.Now()}
	if got.entry != want || got.sawRequest {
		t.Errorf("closed = %+v, want %+v without a request", got, want)
	}
}

func TestSessionTracker_IdleSessionsCloseAsUnreported(t *testing.T) {
	tracker, clock, log := newTestTracker()
	tracker.request("key1", phone)()
	clock.Advance(30 * time.Second)
	mergedRequest(tracker, "key1", phone, mergeObservation{uploadedItems: 1})
	lastActive := clock.Now()

	clock.Advance(idleLimitWithoutStart - time.Second)
	tracker.expireIdle()
	if closed := log.all(); len(closed) != 0 {
		t.Fatalf("closed before the timeout: %+v", closed)
	}

	clock.Advance(time.Second)
	tracker.expireIdle()

	got := log.only(t).entry
	if got.Status != domain.SyncLogStatusUnreported || !got.FinishedAt.Equal(lastActive) || got.DurationMS != 30000 || got.UploadedItems != 1 {
		t.Errorf("entry = %+v, want unreported, finished at the last activity after 30 s", got)
	}
	if len(tracker.openSyncs("key1")) != 0 {
		t.Error("session still open after the timeout")
	}
}

func TestSessionTracker_ActivityPostponesTheTimeout(t *testing.T) {
	tracker, clock, log := newTestTracker()
	tracker.request("key1", phone)()

	clock.Advance(idleLimitWithoutStart - time.Second)
	tracker.request("key1", phone)()
	clock.Advance(idleLimitWithoutStart - time.Second)
	tracker.expireIdle()

	if closed := log.all(); len(closed) != 0 {
		t.Errorf("closed although it was active within the timeout: %+v", closed)
	}
}

func TestSessionTracker_SecondStartEventClosesTheUnfinishedSync(t *testing.T) {
	tracker, clock, log := newTestTracker()
	tracker.started("key1", phone)
	mergedRequest(tracker, "key1", phone, mergeObservation{uploadedItems: 4})
	clock.Advance(10 * time.Second)

	tracker.started("key1", phone)

	got := log.only(t).entry
	if got.Status != domain.SyncLogStatusUnreported || got.UploadedItems != 4 {
		t.Errorf("entry = %+v, want the first sync closed as unreported with its counts", got)
	}
	open := tracker.openSyncs("key1")
	if len(open) != 1 || open[0].UploadedItems != 0 || !open[0].StartedAt.Equal(clock.Now()) {
		t.Errorf("open = %+v, want a fresh session for the second sync", open)
	}
}

func TestSessionTracker_StartEventAfterTheFirstRequestJoinsTheSession(t *testing.T) {
	tracker, _, log := newTestTracker()
	mergedRequest(tracker, "key1", phone, mergeObservation{uploadedItems: 4})

	tracker.started("key1", phone)

	if closed := log.all(); len(closed) != 0 {
		t.Errorf("closed = %+v, want the session kept", closed)
	}
	if open := tracker.openSyncs("key1"); len(open) != 1 || open[0].UploadedItems != 4 {
		t.Errorf("open = %+v, want the one session with its counts", open)
	}
}

func TestSessionTracker_CloseAllFlushesEveryKeyAsUnreported(t *testing.T) {
	tracker, clock, log := newTestTracker()
	mergedRequest(tracker, "key1", phone, mergeObservation{uploadedItems: 1})
	clock.Advance(time.Second)
	mergedRequest(tracker, "key1", domain.DeviceInfo{ID: "tablet"}, mergeObservation{uploadedItems: 1})
	clock.Advance(time.Second)
	tracker.started("key2", phone)

	tracker.closeAll()

	closed := log.all()
	if len(closed) != 3 {
		t.Fatalf("closed = %+v, want three", closed)
	}
	got := fmt.Sprint(closed[0].apiKey, closed[0].entry.DeviceID, closed[1].entry.DeviceID, closed[2].apiKey, closed[2].sawRequest)
	if got != fmt.Sprint("key1", "phone-1", "tablet", "key2", false) {
		t.Errorf("closed order and keys = %s", got)
	}
	for _, c := range closed {
		if c.entry.Status != domain.SyncLogStatusUnreported {
			t.Errorf("status = %q, want unreported", c.entry.Status)
		}
	}
	if len(tracker.openSyncs("key1"))+len(tracker.openSyncs("key2")) != 0 {
		t.Error("sessions still open after closeAll")
	}
}

func TestSessionTracker_CapsOpenSessionsPerKeyDroppingTheOldest(t *testing.T) {
	tracker, clock, log := newTestTracker()
	for i := range maxOpenSessionsPerKey {
		mergedRequest(tracker, "key1", domain.DeviceInfo{ID: fmt.Sprintf("device-%02d", i)}, mergeObservation{uploadedItems: 1})
		clock.Advance(time.Second)
	}
	tracker.request("key2", phone)()

	tracker.request("key1", domain.DeviceInfo{ID: "one-more"})()

	got := log.only(t)
	if got.entry.DeviceID != "device-00" || got.entry.Status != domain.SyncLogStatusUnreported {
		t.Errorf("dropped = %+v, want the oldest session closed as unreported", got.entry)
	}
	open := tracker.openSyncs("key1")
	if len(open) != maxOpenSessionsPerKey || open[len(open)-1].DeviceID != "one-more" {
		t.Errorf("open = %d sessions ending in %q, want %d ending in the new one", len(open), open[len(open)-1].DeviceID, maxOpenSessionsPerKey)
	}
	if len(tracker.openSyncs("key2")) != 1 {
		t.Error("another key lost its session to the cap")
	}
}

func TestSessionTracker_IgnoresADeviceWithoutAnIdentity(t *testing.T) {
	tracker, _, log := newTestTracker()

	tracker.request("key1", domain.DeviceInfo{})()
	tracker.started("key1", domain.DeviceInfo{})
	tracker.finish("key1", domain.DeviceInfo{}, domain.SyncLogStatusSuccess, "")

	if len(tracker.openSyncs("key1")) != 0 || len(log.all()) != 0 {
		t.Errorf("an unnamed device opened or closed a session")
	}
}

func TestSessionTracker_SnapshotIsACopy(t *testing.T) {
	tracker, _, _ := newTestTracker()
	mergedRequest(tracker, "key1", phone, mergeObservation{uploadedItems: 1})

	snapshot := tracker.openSyncs("key1")
	mergedRequest(tracker, "key1", phone, mergeObservation{uploadedItems: 1})

	if snapshot[0].UploadedItems != 1 {
		t.Errorf("snapshot changed after it was taken: %+v", snapshot[0])
	}
}

func TestSessionTracker_ConcurrentUseIsConsistent(t *testing.T) {
	tracker, clock, log := newTestTracker()
	const devices, merges = 8, 50

	var wg gosync.WaitGroup
	for d := range devices {
		dev := domain.DeviceInfo{ID: fmt.Sprintf("device-%d", d)}
		wg.Go(func() {
			tracker.started("key1", dev)
			for range merges {
				mergedRequest(tracker, "key1", dev, mergeObservation{uploadedItems: 1})
				for _, s := range tracker.openSyncs("key1") {
					if s.UploadedItems > merges {
						t.Errorf("snapshot shows %d uploads for %s, more than were made", s.UploadedItems, s.DeviceID)
					}
				}
				clock.Advance(time.Millisecond)
				tracker.expireIdle()
			}
			tracker.finish("key1", dev, domain.SyncLogStatusSuccess, "")
		})
	}
	wg.Wait()

	closed := log.all()
	if len(closed) != devices {
		t.Fatalf("closed = %d sessions, want %d", len(closed), devices)
	}
	for _, c := range closed {
		if c.entry.UploadedItems != merges {
			t.Errorf("%s uploaded %d, want %d", c.entry.DeviceID, c.entry.UploadedItems, merges)
		}
	}
}

func TestSessionTracker_IgnoresAnOverlongDeviceIdentity(t *testing.T) {
	tracker, _, log := newTestTracker()
	huge := domain.DeviceInfo{ID: strings.Repeat("x", maxSessionDeviceKeyBytes+1)}

	tracker.request("key1", huge)()
	tracker.started("key1", huge)
	mergedRequest(tracker, "key1", huge, mergeObservation{uploadedItems: 1})
	tracker.finish("key1", huge, domain.SyncLogStatusSuccess, "")

	if len(tracker.openSyncs("key1")) != 0 || len(log.all()) != 0 {
		t.Errorf("a device with an overlong id opened or closed a session")
	}
}

func TestSessionTracker_CleansTheReportedDeviceName(t *testing.T) {
	tracker, _, log := newTestTracker()
	named := domain.DeviceInfo{ID: "phone-1", Name: "Pix\x00el‮ " + strings.Repeat("n", 200)}

	tracker.request("key1", named)()
	open := tracker.openSyncs("key1")
	tracker.finish("key1", named, domain.SyncLogStatusSuccess, "")

	want := "Pixel " + strings.Repeat("n", domain.MaxDeviceLabelRunes-len("Pixel "))
	if open[0].DeviceName != want || log.only(t).entry.DeviceName != want {
		t.Errorf("device name = %q open, %q closed, want %q", open[0].DeviceName, log.only(t).entry.DeviceName, want)
	}
}

func TestSessionTracker_RepeatedStartEventBeforeAnyRequestIsOneSync(t *testing.T) {
	tracker, clock, log := newTestTracker()
	startedAt := clock.Now()
	tracker.started("key1", phone)
	clock.Advance(time.Second)

	tracker.started("key1", phone)

	if closed := log.all(); len(closed) != 0 {
		t.Errorf("closed = %+v, want the repeated start to join the open sync", closed)
	}
	if open := tracker.openSyncs("key1"); len(open) != 1 || !open[0].StartedAt.Equal(startedAt) {
		t.Errorf("open = %+v, want the one sync from the first start", open)
	}
}

func TestSessionTracker_IgnoresRequestsWithoutAnAPIKey(t *testing.T) {
	tracker, _, log := newTestTracker()

	tracker.request("", phone)()
	tracker.started("", phone)
	tracker.finish("", phone, domain.SyncLogStatusSuccess, "")

	if len(tracker.openSyncs("")) != 0 || len(log.all()) != 0 {
		t.Errorf("a request without an api key opened or closed a session")
	}
}

func TestSessionTracker_ARequestInFlightNeverExpires(t *testing.T) {
	tracker, clock, log := newTestTracker()
	startedAt := clock.Now()

	uploaded := tracker.request("key1", phone)
	for range 5 {
		clock.Advance(time.Minute)
		tracker.expireIdle()
	}
	mergedRequest(tracker, "key1", phone, mergeObservation{uploadedItems: 9})
	uploaded()
	tracker.finish("key1", phone, domain.SyncLogStatusSuccess, "")

	got := log.only(t).entry
	if got.Status != domain.SyncLogStatusSuccess || got.UploadedItems != 9 || !got.StartedAt.Equal(startedAt) || got.DurationMS != (5*time.Minute).Milliseconds() {
		t.Errorf("entry = %+v, want one successful row for the whole 5 minute upload", got)
	}
}

func TestSessionTracker_IdleTimeRunsFromTheEndOfTheLastRequest(t *testing.T) {
	tracker, clock, log := newTestTracker()
	merging := tracker.request("key1", phone)
	mergedRequest(tracker, "key1", phone, mergeObservation{uploadedItems: 1})
	clock.Advance(10 * time.Minute)
	merging()
	endedAt := clock.Now()

	clock.Advance(idleLimitWithoutStart - time.Second)
	tracker.expireIdle()
	if closed := log.all(); len(closed) != 0 {
		t.Fatalf("closed %v after the request ended, before the limit: %+v", idleLimitWithoutStart-time.Second, closed)
	}

	clock.Advance(time.Second)
	tracker.expireIdle()

	got := log.only(t).entry
	if got.Status != domain.SyncLogStatusUnreported || !got.FinishedAt.Equal(endedAt) {
		t.Errorf("entry = %+v, want unreported and finished when the last request ended", got)
	}
}

func TestSessionTracker_AReportedStartWaitsThirtyMinutes(t *testing.T) {
	tracker, clock, log := newTestTracker()
	tracker.started("key1", phone)

	clock.Advance(idleLimitAfterStart - time.Second)
	tracker.expireIdle()
	if closed := log.all(); len(closed) != 0 {
		t.Fatalf("closed before 30 minutes of silence: %+v", closed)
	}

	clock.Advance(time.Second)
	tracker.expireIdle()

	if got := log.only(t).entry; got.Status != domain.SyncLogStatusUnreported {
		t.Errorf("entry = %+v, want unreported after 30 minutes", got)
	}
}

func TestSessionTracker_AFinishedRequestOfAClosedSyncChangesNothing(t *testing.T) {
	tracker, clock, log := newTestTracker()
	late := tracker.request("key1", phone)
	tracker.finish("key1", phone, domain.SyncLogStatusCancelled, "")
	mergedRequest(tracker, "key1", phone, mergeObservation{uploadedItems: 1})
	clock.Advance(time.Minute)

	late()
	late()
	clock.Advance(idleLimitWithoutStart)
	tracker.expireIdle()

	closed := log.all()
	if len(closed) != 2 || closed[1].entry.UploadedItems != 1 || closed[1].entry.Status != domain.SyncLogStatusUnreported {
		t.Errorf("closed = %+v, want the cancelled sync and then the next one expiring on its own clock", closed)
	}
}

func TestSessionTracker_ASyncThatNeverMergedOrStartedLeavesNoRow(t *testing.T) {
	closes := map[string]func(*sessionTracker, *fakeClock){
		"idle":     func(tr *sessionTracker, clock *fakeClock) { clock.Advance(idleLimitWithoutStart); tr.expireIdle() },
		"shutdown": func(tr *sessionTracker, _ *fakeClock) { tr.closeAll() },
	}
	for name, closeIt := range closes {
		t.Run(name, func(t *testing.T) {
			tracker, clock, log := newTestTracker()
			tracker.request("key1", phone)()

			closeIt(tracker, clock)

			if len(log.all()) != 0 || len(tracker.openSyncs("key1")) != 0 {
				t.Errorf("closed = %+v, open = %+v, want the probe forgotten without a row", log.all(), tracker.openSyncs("key1"))
			}
		})
	}
}

func TestSessionTracker_AFreshDeviceIDPerRequestWritesNothing(t *testing.T) {
	tracker, clock, log := newTestTracker()
	mergedRequest(tracker, "key1", phone, mergeObservation{uploadedItems: 3})

	for i := range 10 * maxOpenSessionsPerKey {
		tracker.request("key1", domain.DeviceInfo{ID: fmt.Sprintf("random-%d", i)})()
		clock.Advance(time.Millisecond)
	}
	clock.Advance(idleLimitWithoutStart)
	tracker.expireIdle()

	got := log.only(t).entry
	if got.DeviceID != "phone-1" || got.UploadedItems != 3 {
		t.Errorf("closed = %+v, want only the real sync", got)
	}
}

func TestSessionTracker_StoresADeviceIDAsValidText(t *testing.T) {
	tracker, _, log := newTestTracker()
	broken := domain.DeviceInfo{ID: "pix\xffel-\xc3"}

	mergedRequest(tracker, "key1", broken, mergeObservation{uploadedItems: 1})
	open := tracker.openSyncs("key1")
	tracker.finish("key1", broken, domain.SyncLogStatusSuccess, "")

	if got := log.only(t).entry; got.DeviceID != "pixel-" || open[0].DeviceID != "pixel-" || got.UploadedItems != 1 {
		t.Errorf("device id = %q closed, %q open, want the invalid bytes removed from one sync", got.DeviceID, open[0].DeviceID)
	}
}
