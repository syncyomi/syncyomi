package sync

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
)

func capDevice(i int) domain.DeviceInfo {
	return domain.DeviceInfo{ID: fmt.Sprintf("device-%02d", i)}
}

func openDeviceIDs(tracker *sessionTracker) []string {
	var ids []string
	for _, open := range tracker.openSyncs("key1") {
		ids = append(ids, open.DeviceID)
	}
	return ids
}

func TestSessionTracker_AtTheCapDropsTheSessionLeastWorthKeeping(t *testing.T) {
	merge := func(tracker *sessionTracker, i int) {
		mergedRequest(tracker, "key1", capDevice(i), mergeObservation{uploadedItems: 1})
	}
	tests := []struct {
		name     string
		first    func(tracker *sessionTracker, clock *fakeClock)
		dropped  string
		because  string
		restFrom int
	}{
		{
			name: "one that never merged or reported a start, before an older merged one",
			first: func(tracker *sessionTracker, clock *fakeClock) {
				merge(tracker, 0)
				clock.Advance(time.Second)
				tracker.request("key1", capDevice(1))()
			},
			dropped:  "device-01",
			because:  "it holds nothing worth recording",
			restFrom: 2,
		},
		{
			name: "a long idle merged one, before one that reported a start and has not merged yet",
			first: func(tracker *sessionTracker, clock *fakeClock) {
				merge(tracker, 0)
				clock.Advance(time.Second)
				tracker.started("key1", capDevice(1))
			},
			dropped:  "device-00",
			because:  "its activity is the oldest and the started sync is still expected",
			restFrom: 2,
		},
		{
			name: "the one idle longest, not the one that began first",
			first: func(tracker *sessionTracker, clock *fakeClock) {
				merge(tracker, 0)
				clock.Advance(time.Second)
				merge(tracker, 1)
				clock.Advance(time.Second)
				merge(tracker, 0)
			},
			dropped:  "device-01",
			because:  "device-00 was active after it",
			restFrom: 2,
		},
		{
			name: "an idle one, before an older one with a request in flight",
			first: func(tracker *sessionTracker, clock *fakeClock) {
				tracker.request("key1", capDevice(0))
				clock.Advance(time.Second)
				merge(tracker, 1)
			},
			dropped:  "device-01",
			because:  "device-00 still has a request in flight",
			restFrom: 2,
		},
		{
			name: "the oldest with a request in flight when every session has one",
			first: func(tracker *sessionTracker, clock *fakeClock) {
				for i := range maxOpenSessionsPerKey {
					tracker.request("key1", capDevice(i))
					clock.Advance(time.Second)
				}
			},
			dropped:  "device-00",
			because:  "nothing else is left",
			restFrom: maxOpenSessionsPerKey,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tracker, clock, _ := newTestTracker()
			tc.first(tracker, clock)
			for i := tc.restFrom; i < maxOpenSessionsPerKey; i++ {
				clock.Advance(time.Second)
				merge(tracker, i)
			}
			before := openDeviceIDs(tracker)

			tracker.request("key1", domain.DeviceInfo{ID: "one-more"})()

			open := openDeviceIDs(tracker)
			var dropped []string
			for _, id := range before {
				if !slices.Contains(open, id) {
					dropped = append(dropped, id)
				}
			}
			if len(open) != maxOpenSessionsPerKey || len(dropped) != 1 || dropped[0] != tc.dropped {
				t.Errorf("dropped %v leaving %d open, want only %s dropped: %s", dropped, len(open), tc.dropped, tc.because)
			}
		})
	}
}
