package sync

import (
	"context"
	"errors"
	gosync "sync"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

func begin(t *sessionTracker, dev domain.DeviceInfo, upload UploadInfo) *RequestProgress {
	t.request("key1", dev)
	return t.beginRequest(zerolog.Nop(), "key1", dev, upload)
}

func track(svc *service, deviceID string, upload UploadInfo) *RequestProgress {
	svc.ObserveSyncRequest("key1", device(deviceID))
	return svc.TrackSyncRequest("key1", device(deviceID), upload)
}

const uploadStep = 64 << 10

func onlyProgress(t *testing.T, tracker *sessionTracker) domain.SyncProgress {
	t.Helper()
	open := tracker.progress("key1")
	if len(open) != 1 {
		t.Fatalf("syncs in progress = %+v, want exactly one", open)
	}
	return open[0].SyncProgress
}

func upload(p *RequestProgress, size int64) {
	for sent := int64(0); sent < size; {
		sent = min(sent+uploadStep, size)
		p.Received(sent)
	}
}

func TestProgress_OneRequestMovesThroughEveryStage(t *testing.T) {
	tracker, clock, _ := newTestTracker()
	started := clock.Now()

	request := begin(tracker, phone, UploadInfo{ExpectedBytes: 1000})
	if got := onlyProgress(t, tracker); got.Stage != domain.SyncStageReceiving || got.Bytes != (domain.SyncProgressBytes{Expected: 1000}) {
		t.Fatalf("after the request began: %+v, want receiving 0 of 1000", got)
	}

	clock.Advance(time.Second)
	upload(request, 1000)
	if got := onlyProgress(t, tracker); got.Stage != domain.SyncStageReceiving || got.Bytes != (domain.SyncProgressBytes{Received: 1000, Expected: 1000}) {
		t.Fatalf("after the body: %+v, want receiving 1000 of 1000", got)
	}

	request.Merging()
	if got := onlyProgress(t, tracker).Stage; got != domain.SyncStageMerging {
		t.Fatalf("stage = %q, want merging", got)
	}

	clock.Advance(time.Second)
	request.Sending()
	if got := onlyProgress(t, tracker).Stage; got != domain.SyncStageSending {
		t.Fatalf("stage = %q, want sending", got)
	}

	clock.Advance(time.Second)
	request.End(true)
	want := domain.SyncProgress{
		DeviceID: "phone-1", DeviceName: "Pixel", Kind: domain.SyncLogKindDelta, Stage: domain.SyncStageWaiting,
		BytesReceived: 1000, StartedAt: started, LastActivityAt: started.Add(3 * time.Second),
	}
	if got := onlyProgress(t, tracker); got != want {
		t.Errorf("after the request ended: %+v\nwant %+v", got, want)
	}
}

func TestProgress_OverlappingPartsShowTheMostAdvancedStageAndSummedCounters(t *testing.T) {
	tracker, _, _ := newTestTracker()
	first := begin(tracker, phone, UploadInfo{Full: true, Part: &Part{Index: 0, Count: 4}, ExpectedBytes: 300})
	second := begin(tracker, phone, UploadInfo{Full: true, Part: &Part{Index: 1, Count: 4}, ExpectedBytes: 500})
	upload(second, 500)
	second.Merging()

	got := onlyProgress(t, tracker)
	if got.Stage != domain.SyncStageMerging || got.Kind != domain.SyncLogKindFull {
		t.Errorf("stage %q kind %q, want a full sync that is merging while another part still uploads", got.Stage, got.Kind)
	}
	if got.Parts == nil || *got.Parts != (domain.SyncProgressParts{Done: 0, Total: 4}) {
		t.Errorf("parts = %+v, want 0 of 4", got.Parts)
	}
	if got.Bytes != (domain.SyncProgressBytes{Received: 500, Expected: 800}) || got.BytesReceived != 500 {
		t.Errorf("bytes = %+v total %d, want 500 of 800 and 500 in total", got.Bytes, got.BytesReceived)
	}

	second.Sending()
	if stage := onlyProgress(t, tracker).Stage; stage != domain.SyncStageSending {
		t.Errorf("stage = %q, want sending", stage)
	}

	second.End(true)
	got = onlyProgress(t, tracker)
	if got.Stage != domain.SyncStageReceiving || *got.Parts != (domain.SyncProgressParts{Done: 1, Total: 4}) {
		t.Errorf("after one part ended: stage %q parts %+v, want receiving with 1 of 4", got.Stage, got.Parts)
	}
	if got.Bytes != (domain.SyncProgressBytes{Received: 0, Expected: 300}) || got.BytesReceived != 500 {
		t.Errorf("bytes = %+v total %d, want 0 of 300 in flight and 500 in total", got.Bytes, got.BytesReceived)
	}

	upload(first, 300)
	first.End(true)
	got = onlyProgress(t, tracker)
	if got.Stage != domain.SyncStageWaiting || *got.Parts != (domain.SyncProgressParts{Done: 2, Total: 4}) || got.BytesReceived != 800 {
		t.Errorf("between requests: %+v parts %+v, want waiting with 2 of 4 and 800 bytes", got, got.Parts)
	}
}

func TestProgress_PartsCountDistinctCompletedIndexes(t *testing.T) {
	tracker, _, _ := newTestTracker()
	part := func(index int) UploadInfo { return UploadInfo{Full: true, Part: &Part{Index: index, Count: 3}} }

	begin(tracker, phone, part(0)).End(true)
	begin(tracker, phone, part(0)).End(true)
	begin(tracker, phone, part(1)).End(false)
	begin(tracker, phone, part(2)).End(true)

	if got := onlyProgress(t, tracker).Parts; got == nil || *got != (domain.SyncProgressParts{Done: 2, Total: 3}) {
		t.Errorf("parts = %+v, want 2 of 3: a repeat counts once and a failed part not at all", got)
	}
}

func TestProgress_ANewPartCountStartsTheCountAgain(t *testing.T) {
	tracker, _, _ := newTestTracker()
	begin(tracker, phone, UploadInfo{Full: true, Part: &Part{Index: 0, Count: 3}}).End(true)

	begin(tracker, phone, UploadInfo{Full: true, Part: &Part{Index: 0, Count: 5}})

	if got := onlyProgress(t, tracker).Parts; got == nil || *got != (domain.SyncProgressParts{Done: 0, Total: 5}) {
		t.Errorf("parts = %+v, want 0 of 5", got)
	}
}

func TestProgress_ASyncWithoutPartsHasNoPartCount(t *testing.T) {
	tracker, _, _ := newTestTracker()

	begin(tracker, phone, UploadInfo{ExpectedBytes: 10})

	if got := onlyProgress(t, tracker).Parts; got != nil {
		t.Errorf("parts = %+v, want none", got)
	}
}

func TestProgress_ExpectedBytesAreUnknownWhenAnyUploadInFlightHasNoLength(t *testing.T) {
	tracker, _, _ := newTestTracker()
	known := begin(tracker, phone, UploadInfo{ExpectedBytes: 100})
	unknown := begin(tracker, phone, UploadInfo{ExpectedBytes: -1})
	upload(known, 100)
	upload(unknown, 40)

	if got := onlyProgress(t, tracker).Bytes; got != (domain.SyncProgressBytes{Received: 140}) {
		t.Errorf("bytes = %+v, want 140 received of an unknown total", got)
	}
}

func TestProgress_LastActivityFollowsTheUpload(t *testing.T) {
	tracker, clock, _ := newTestTracker()
	request := begin(tracker, phone, UploadInfo{})

	clock.Advance(40 * time.Second)
	request.Received(uploadStep)

	if got := onlyProgress(t, tracker); !got.LastActivityAt.Equal(clock.Now()) || got.Bytes.Received != uploadStep {
		t.Errorf("progress = %+v, want activity now (%s) with the bytes counted", got, clock.Now())
	}
}

func TestProgress_ListsOneEntryPerDeviceOldestFirst(t *testing.T) {
	tracker, clock, _ := newTestTracker()
	begin(tracker, phone, UploadInfo{})
	clock.Advance(time.Second)
	begin(tracker, domain.DeviceInfo{ID: "tablet-1", Name: "Tab"}, UploadInfo{})

	open := tracker.progress("key1")

	if len(open) != 2 || open[0].DeviceID != "phone-1" || open[1].DeviceID != "tablet-1" {
		t.Errorf("syncs in progress = %+v, want the phone then the tablet", open)
	}
	if tracker.syncing("key1") != 2 || tracker.syncing("other") != 0 || len(tracker.progress("other")) != 0 {
		t.Errorf("syncing = %d and %d, want 2 for the key and none for another", tracker.syncing("key1"), tracker.syncing("other"))
	}
}

func TestProgress_ADeviceOnTheOldMethodIsNotListed(t *testing.T) {
	tracker, _, _ := newTestTracker()

	tracker.started("key1", phone)

	if open := tracker.progress("key1"); len(open) != 0 || tracker.syncing("key1") != 0 {
		t.Errorf("syncs in progress = %+v (%d), want none before a v2 request", open, tracker.syncing("key1"))
	}
}

func TestProgress_UntrackableRequestsAreNoOps(t *testing.T) {
	tracker, _, _ := newTestTracker()

	for _, request := range []*RequestProgress{
		nil,
		tracker.beginRequest(zerolog.Nop(), "", phone, UploadInfo{}),
		tracker.beginRequest(zerolog.Nop(), "key1", domain.DeviceInfo{}, UploadInfo{}),
		tracker.beginRequest(zerolog.Nop(), "key1", phone, UploadInfo{}),
	} {
		request.Received(3)
		request.Merging()
		request.Sending()
		request.End(true)
	}

	if open := tracker.progress("key1"); len(open) != 0 {
		t.Errorf("syncs in progress = %+v, want none", open)
	}
}

func TestProgress_HooksAfterTheSyncClosedDoNotReopenIt(t *testing.T) {
	tracker, _, _ := newTestTracker()
	request := begin(tracker, phone, UploadInfo{})
	tracker.finish("key1", phone, domain.SyncLogStatusSuccess, "")

	request.Merging()
	request.Sending()
	request.End(true)

	if open := tracker.progress("key1"); len(open) != 0 {
		t.Errorf("syncs in progress = %+v, want none after the sync finished", open)
	}
}

func TestProgress_ASessionWithProgressClosesWithTheSameHistoryEntry(t *testing.T) {
	observation := mergeObservation{full: true, uploadedItems: 7, sentItems: 2, bytesReceived: 900, changes: domain.SyncChanges{MangaAdded: 3}}
	run := func(withProgress bool) closedSync {
		tracker, clock, log := newTestTracker()
		tracker.started("key1", phone)
		clock.Advance(time.Second)
		finished := tracker.request("key1", phone)
		var request *RequestProgress
		if withProgress {
			request = tracker.beginRequest(zerolog.Nop(), "key1", phone, UploadInfo{Full: true, Part: &Part{Index: 0, Count: 2}, ExpectedBytes: 900})
			upload(request, 900)
			request.Merging()
		}
		clock.Advance(time.Second)
		tracker.merged("key1", phone, observation)
		request.Sending()
		clock.Advance(time.Second)
		request.End(true)
		finished()
		clock.Advance(time.Second)
		tracker.finish("key1", phone, domain.SyncLogStatusSuccess, "")
		return log.only(t)
	}

	plain, tracked := run(false), run(true)

	if plain != tracked {
		t.Errorf("history entry with progress = %+v\nwithout = %+v", tracked, plain)
	}
}

func TestProgress_ASyncThatWentQuietIsNotListedUntilItsNextRequest(t *testing.T) {
	tracker, clock, log := newTestTracker()
	tracker.started("key1", phone)
	finished := tracker.request("key1", phone)

	clock.Advance(progressQuietLimit + time.Minute)
	if tracker.syncing("key1") != 1 || len(tracker.progress("key1")) != 1 {
		t.Fatalf("syncing = %d, want the sync listed while its request is in flight", tracker.syncing("key1"))
	}

	finished()
	clock.Advance(progressQuietLimit)
	tracker.expireIdle()
	if tracker.syncing("key1") != 0 || len(tracker.progress("key1")) != 0 {
		t.Errorf("syncing = %d, want a sync that went quiet left out", tracker.syncing("key1"))
	}
	if len(log.all()) != 0 || len(tracker.openSyncs("key1")) != 1 {
		t.Errorf("closed %+v, want the session itself still open for the history", log.all())
	}

	tracker.request("key1", phone)
	if tracker.syncing("key1") != 1 {
		t.Errorf("syncing = %d, want the sync listed again on its next request", tracker.syncing("key1"))
	}
}

func TestProgress_SnapshotsWhileRequestsRun(t *testing.T) {
	tracker, _, _ := newTestTracker()
	const requests = 8
	var wg gosync.WaitGroup
	for index := range requests {
		wg.Go(func() {
			finished := tracker.request("key1", phone)
			request := tracker.beginRequest(zerolog.Nop(), "key1", phone, UploadInfo{Full: true, Part: &Part{Index: index, Count: requests}, ExpectedBytes: 4 * uploadStep})
			upload(request, 4*uploadStep)
			request.Merging()
			tracker.merged("key1", phone, mergeObservation{full: true, uploadedItems: 1})
			request.Sending()
			request.End(true)
			finished()
		})
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	for running := true; running; {
		select {
		case <-done:
			running = false
		default:
			tracker.progress("key1")
			tracker.syncing("key1")
			tracker.expireIdle()
		}
	}

	got := onlyProgress(t, tracker)
	if got.Stage != domain.SyncStageWaiting || *got.Parts != (domain.SyncProgressParts{Done: requests, Total: requests}) || got.BytesReceived != requests*4*uploadStep {
		t.Errorf("progress = %+v parts %+v, want waiting with every part done and every byte counted", got, got.Parts)
	}
}

func brokenTracker() *sessionTracker {
	return newSessionTracker(func() time.Time { panic("clock broke") }, func(closedSync) {})
}

func TestProgress_APanickingHookIsRecoveredAndLoggedAtDebug(t *testing.T) {
	logs := &logCapture{}
	tracker := brokenTracker()

	request := tracker.beginRequest(zerolog.New(logs), "key1", phone, UploadInfo{ExpectedBytes: 3})
	request.Received(3)
	request.Merging()
	request.Sending()
	request.End(true)

	entries := logs.entries(t)
	if len(entries) != 5 {
		t.Fatalf("log lines = %d, want one per recovered hook: %s", len(entries), logs.raw())
	}
	for _, entry := range entries {
		if entry["level"] != "debug" {
			t.Errorf("log line %v, want debug", entry)
		}
	}
}

func TestMerge_SucceedsWhenProgressReportingPanics(t *testing.T) {
	svc, _ := newTestService(t)
	broken := brokenTracker()
	request := &RequestProgress{tracker: broken, log: zerolog.Nop(), apiKey: "key1", device: "A"}

	resp, err := svc.Merge(context.Background(), MergeRequest{
		APIKey: "key1", Device: device("A"), Full: true, Progress: request,
		Backup: library(nil, mangaOf(1, "/m", 1, true, chapterOf("/c1", 1, false))),
	})

	if err != nil || resp == nil || !resp.Changed {
		t.Fatalf("Merge() = %+v, %v, want the merge applied", resp, err)
	}
	if entry := finishedSync(t, svc, "A"); entry.Changes.MangaAdded != 1 {
		t.Errorf("history entry = %+v, want the manga recorded", entry)
	}
}

func TestMerge_MovesTheRequestFromMergingToSending(t *testing.T) {
	svc, _ := newTestService(t)
	request := track(svc, "A", UploadInfo{Full: true})
	var during domain.SyncStage
	recordStore(svc).afterRead = func([]string) { during = svc.sessions.progress("key1")[0].Stage }

	_, err := svc.Merge(context.Background(), MergeRequest{APIKey: "key1", Device: device("A"), Full: true, Backup: &pb.Backup{}, Progress: request})

	if err != nil {
		t.Fatal(err)
	}
	if during != domain.SyncStageMerging {
		t.Errorf("stage during the merge = %q, want merging", during)
	}
	if after := svc.sessions.progress("key1")[0].Stage; after != domain.SyncStageSending {
		t.Errorf("stage after the merge = %q, want sending until the handler ends the request", after)
	}
}

func TestMerge_AFailedMergeDoesNotClaimToBeSending(t *testing.T) {
	svc, _ := newTestService(t)
	request := track(svc, "A", UploadInfo{Full: true})
	part := Part{Index: 0, Count: 2}
	url := "/a"
	for part.contains(backup.MangaKey(1, url)) {
		url += "a"
	}

	_, err := svc.Merge(context.Background(), MergeRequest{
		APIKey: "key1", Device: device("A"), Full: true, Part: &part, Backup: library(nil, mangaOf(1, url, 1, true)), Progress: request,
	})

	if !errors.Is(err, ErrMangaOutsidePart) {
		t.Fatalf("Merge() error = %v, want ErrMangaOutsidePart", err)
	}
	if stage := svc.sessions.progress("key1")[0].Stage; stage != domain.SyncStageMerging {
		t.Errorf("stage = %q after a failed merge, want merging until the handler ends the request", stage)
	}
}

func TestService_SyncProgressUsesTheDisplayNameAndCachesIt(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	sync2(t, svc, "A", 0, true, &pb.Backup{})
	svc.RecordContentAccess(ctx, "key1", device("A"), true, ProtocolV2)
	svc.Flush()
	devices, err := svc.ListDevices(ctx, "key1")
	if err != nil || len(devices) != 1 {
		t.Fatalf("devices = %+v, err %v", devices, err)
	}
	if _, err := svc.RenameDevice(ctx, "key1", devices[0].ID, "Kitchen tablet"); err != nil {
		t.Fatal(err)
	}

	first, err := svc.SyncProgress(ctx, "key1")
	if err != nil || len(first) != 1 || first[0].DeviceName != "Kitchen tablet" {
		t.Fatalf("SyncProgress() = %+v, %v, want the renamed device", first, err)
	}

	if _, err := svc.RenameDevice(ctx, "key1", devices[0].ID, "Renamed again"); err != nil {
		t.Fatal(err)
	}
	second, err := svc.SyncProgress(ctx, "key1")
	if err != nil || len(second) != 1 || second[0].DeviceName != "Kitchen tablet" {
		t.Errorf("SyncProgress() = %+v, %v, want the name resolved once per sync", second, err)
	}
}

func TestService_SyncProgressFallsBackToTheReportedName(t *testing.T) {
	svc, _ := newTestService(t)
	svc.ObserveSyncRequest("key1", domain.DeviceInfo{ID: "new-device", Name: "Galaxy Tab S9"})

	got, err := svc.SyncProgress(context.Background(), "key1")

	if err != nil || len(got) != 1 || got[0].DeviceName != "Galaxy Tab S9" {
		t.Errorf("SyncProgress() = %+v, %v, want the name the device reported", got, err)
	}
}

func TestService_SyncProgressIsEmptyWhenIdleAndUnknownForAMissingKey(t *testing.T) {
	svc, _ := newTestService(t)

	idle, err := svc.SyncProgress(context.Background(), "key1")
	if err != nil || idle == nil || len(idle) != 0 {
		t.Errorf("SyncProgress(key1) = %#v, %v, want an empty list", idle, err)
	}

	if _, err := svc.SyncProgress(context.Background(), "no-such-key"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("SyncProgress(no-such-key) error = %v, want ErrNotFound", err)
	}
}

func TestService_StatusCountsTheSyncsInProgress(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	report(t, svc, "A", "SYNC_STARTED", "")
	svc.Flush()

	before, err := svc.GetStatus(ctx, "key1")
	if err != nil || before == nil || before.Syncing != 0 {
		t.Fatalf("GetStatus() = %+v, %v, want no sync counted before a v2 request", before, err)
	}

	finished := svc.ObserveSyncRequest("key1", device("A"))
	during, err := svc.GetStatus(ctx, "key1")
	if err != nil || during.Syncing != 1 {
		t.Errorf("GetStatus() syncing = %+v, %v, want 1", during, err)
	}

	finished()
	report(t, svc, "A", "SYNC_SUCCESS", "")
	after, err := svc.GetStatus(ctx, "key1")
	if err != nil || after.Syncing != 0 {
		t.Errorf("GetStatus() syncing = %+v, %v, want 0 after the sync", after, err)
	}
}

type countingAPIRepo struct {
	domain.APIRepo
	listed int
}

func (r *countingAPIRepo) GetKeys(ctx context.Context) ([]domain.APIKey, error) {
	r.listed++
	return r.APIRepo.GetKeys(ctx)
}

func TestService_SyncProgressReadsNoKeysWhileTheKeyHasAnOpenSync(t *testing.T) {
	svc, _ := newTestService(t)
	keys := &countingAPIRepo{APIRepo: svc.apiRepo}
	svc.apiRepo = keys
	clock := newFakeClock()
	svc.sessions.now = clock.Now
	report(t, svc, "A", "SYNC_STARTED", "")
	svc.ObserveSyncRequest("key1", device("A"))()
	clock.Advance(progressQuietLimit)

	quiet, err := svc.SyncProgress(context.Background(), "key1")

	if err != nil || len(quiet) != 0 {
		t.Fatalf("SyncProgress() = %+v, %v, want an empty list for a sync that went quiet", quiet, err)
	}
	if keys.listed != 0 {
		t.Errorf("key lookups = %d, want none while the key has an open sync", keys.listed)
	}
}
