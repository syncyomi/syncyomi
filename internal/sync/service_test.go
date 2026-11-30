package sync

import (
	"errors"
	gosync "sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

func TestParseSyncEvent(t *testing.T) {
	tests := []struct {
		name    string
		event   string
		want    domain.NotificationEvent
		wantErr bool
	}{
		{name: "started", event: "SYNC_STARTED", want: domain.NotificationEventSyncStarted},
		{name: "success", event: "SYNC_SUCCESS", want: domain.NotificationEventSyncSuccess},
		{name: "failed", event: "SYNC_FAILED", want: domain.NotificationEventSyncFailed},
		{name: "error", event: "SYNC_ERROR", want: domain.NotificationEventSyncError},
		{name: "cancelled", event: "SYNC_CANCELLED", want: domain.NotificationEventSyncCancelled},
		{name: "unknown is rejected", event: "SYNC_WHATEVER", wantErr: true},
		{name: "empty is rejected", event: "", wantErr: true},
		{name: "non-sync event is rejected", event: "TEST", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSyncEvent(tt.event)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidSyncEvent) {
					t.Errorf("parseSyncEvent(%q) err = %v, want ErrInvalidSyncEvent", tt.event, err)
				}
				return
			}
			if err != nil {
				t.Errorf("parseSyncEvent(%q) unexpected error: %v", tt.event, err)
			}
			if got != tt.want {
				t.Errorf("parseSyncEvent(%q) = %v, want %v", tt.event, got, tt.want)
			}
		})
	}
}

type runRecorder struct {
	mu   gosync.Mutex
	keys []string
}

func (r *runRecorder) record(apiKey string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.keys = append(r.keys, apiKey)
}

func (r *runRecorder) count(apiKey string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, k := range r.keys {
		if k == apiKey {
			n++
		}
	}
	return n
}

func TestSnapshotThrottle_ArmsOncePerInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const interval = time.Minute
		var runs runRecorder
		throttle := newSnapshotThrottle(interval, runs.record)

		throttle.schedule("a")
		throttle.schedule("a")
		time.Sleep(interval / 2)
		throttle.schedule("a")
		time.Sleep(interval / 2)
		synctest.Wait()

		if got := runs.count("a"); got != 1 {
			t.Fatalf("runs after the first interval = %d, want 1 (calls while armed must not reset the timer)", got)
		}

		throttle.schedule("a")
		time.Sleep(interval)
		synctest.Wait()

		if got := runs.count("a"); got != 2 {
			t.Errorf("runs after re-arming = %d, want 2", got)
		}
	})
}

func TestSnapshotThrottle_ArmsEachKeySeparately(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const interval = time.Minute
		var runs runRecorder
		throttle := newSnapshotThrottle(interval, runs.record)

		throttle.schedule("a")
		throttle.schedule("b")
		time.Sleep(interval)
		synctest.Wait()

		if runs.count("a") != 1 || runs.count("b") != 1 {
			t.Errorf("runs = %v, want one per key", runs.keys)
		}
	})
}
