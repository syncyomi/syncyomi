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

func TestSessionTracker_AtTheCapDropsASessionThatNeverMergedBeforeAMergedOne(t *testing.T) {
	tracker, clock, _ := newTestTracker()
	tracker.merged("key1", capDevice(0), mergeObservation{uploadedItems: 1})
	clock.Advance(time.Second)
	tracker.request("key1", capDevice(1))
	clock.Advance(time.Second)
	tracker.started("key1", capDevice(2))
	for i := 3; i < maxOpenSessionsPerKey; i++ {
		clock.Advance(time.Second)
		tracker.merged("key1", capDevice(i), mergeObservation{uploadedItems: 1})
	}

	tracker.request("key1", domain.DeviceInfo{ID: "one-more"})()

	open := openDeviceIDs(tracker)
	if slices.Contains(open, "device-02") || !slices.Contains(open, "device-00") || !slices.Contains(open, "device-01") {
		t.Errorf("open = %v, want only device-02 dropped: it never merged and has no request in flight", open)
	}
}

func TestSessionTracker_AtTheCapDropsAnIdleMergedSessionBeforeOneWithARequestInFlight(t *testing.T) {
	tracker, clock, log := newTestTracker()
	tracker.request("key1", capDevice(0))
	for i := 1; i < maxOpenSessionsPerKey; i++ {
		clock.Advance(time.Second)
		tracker.merged("key1", capDevice(i), mergeObservation{uploadedItems: 1})
	}

	tracker.request("key1", domain.DeviceInfo{ID: "one-more"})()

	if got := log.only(t).entry.DeviceID; got != "device-01" {
		t.Errorf("dropped = %q, want device-01, the oldest session with no request in flight", got)
	}
	if open := openDeviceIDs(tracker); !slices.Contains(open, "device-00") {
		t.Errorf("open = %v, want device-00 kept while its request is in flight", open)
	}
}

func TestSessionTracker_AtTheCapDropsTheOldestRequestInFlightOnlyWhenNothingElseIsLeft(t *testing.T) {
	tracker, clock, _ := newTestTracker()
	for i := range maxOpenSessionsPerKey {
		tracker.request("key1", capDevice(i))
		clock.Advance(time.Second)
	}

	tracker.request("key1", domain.DeviceInfo{ID: "one-more"})()

	open := openDeviceIDs(tracker)
	if len(open) != maxOpenSessionsPerKey || slices.Contains(open, "device-00") || !slices.Contains(open, "one-more") {
		t.Errorf("open = %v, want the cap kept by dropping device-00, the oldest", open)
	}
}
