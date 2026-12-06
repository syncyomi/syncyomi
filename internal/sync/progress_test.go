package sync

import (
	"context"
	gosync "sync"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

func begin(t *sessionTracker, dev domain.DeviceInfo, upload UploadInfo) *RequestProgress {
	request := t.beginRequest(zerolog.Nop(), "key1", dev)
	request.Receiving(upload)
	return request
}

func uploadPart(index, count int) UploadInfo {
	return UploadInfo{Full: true, Part: &Part{Index: index, Count: count}}
}

func answer(request *RequestProgress) {
	request.Merging()
	request.Sending()
	request.Answered()
	request.End()
}

func onlyProgress(t *testing.T, tracker *sessionTracker) domain.SyncProgress {
	t.Helper()
	open := tracker.progress("key1")
	if len(open) != 1 {
		t.Fatalf("syncs in progress = %+v, want exactly one", open)
	}
	return open[0].SyncProgress
}

func partsOf(t *testing.T, tracker *sessionTracker) domain.SyncProgressParts {
	t.Helper()
	parts := onlyProgress(t, tracker).Parts
	if parts == nil {
		t.Fatal("parts = nil, want a part count")
	}
	return *parts
}

func TestProgress_OneRequestMovesThroughEveryStage(t *testing.T) {
	tracker, clock, _ := newTestTracker()
	started := clock.Now()

	request := tracker.beginRequest(zerolog.Nop(), "key1", phone)
	if got := onlyProgress(t, tracker).Stage; got != domain.SyncStageWaiting {
		t.Fatalf("stage = %q before the upload is known, want waiting", got)
	}

	request.Receiving(UploadInfo{ExpectedBytes: 1000})
	request.Received(400)
	if got := onlyProgress(t, tracker); got.Stage != domain.SyncStageReceiving || got.Upload != (domain.SyncProgressUpload{Received: 400, Expected: 1000}) {
		t.Fatalf("during the upload: %+v, want receiving 400 of 1000", got)
	}

	request.Received(1000)
	request.Merging()
	if got := onlyProgress(t, tracker).Stage; got != domain.SyncStageMerging {
		t.Fatalf("stage = %q, want merging", got)
	}

	tracker.merged("key1", phone, mergeObservation{uploadedItems: 3, bytesReceived: 1000})
	request.Sending()
	if got := onlyProgress(t, tracker).Stage; got != domain.SyncStageSending {
		t.Fatalf("stage = %q, want sending", got)
	}

	request.Answered()
	request.End()
	want := domain.SyncProgress{
		DeviceID: "phone-1", DeviceName: "Pixel", Kind: domain.SyncLogKindDelta, Stage: domain.SyncStageWaiting,
		BytesReceived: 1000, UploadedItems: 3, StartedAt: started,
	}
	if got := onlyProgress(t, tracker); got != want {
		t.Errorf("after the request ended: %+v\nwant %+v", got, want)
	}
}

func TestProgress_BytesReceivedCountsOnlyAcceptedUploads(t *testing.T) {
	tracker, _, _ := newTestTracker()
	rejected := begin(tracker, phone, UploadInfo{ExpectedBytes: 500})
	rejected.Received(500)
	rejected.End()

	if got := onlyProgress(t, tracker).BytesReceived; got != 0 {
		t.Errorf("bytes received = %d after a rejected upload, want 0", got)
	}

	accepted := begin(tracker, phone, UploadInfo{ExpectedBytes: 700})
	accepted.Received(700)
	tracker.merged("key1", phone, mergeObservation{bytesReceived: 700})
	if got := onlyProgress(t, tracker); got.BytesReceived != 700 || got.Upload.Received != 700 {
		t.Errorf("progress = %+v, want the merged 700 bytes, the figure the history records", got)
	}
}

func TestProgress_OverlappingPartsShowTheMostAdvancedStageAndSummedUploads(t *testing.T) {
	tracker, _, _ := newTestTracker()
	first := begin(tracker, phone, UploadInfo{Full: true, Part: &Part{Index: 0, Count: 4}, ExpectedBytes: 300})
	second := begin(tracker, phone, UploadInfo{Full: true, Part: &Part{Index: 1, Count: 4}, ExpectedBytes: 500})
	second.Received(500)
	second.Merging()

	got := onlyProgress(t, tracker)
	if got.Stage != domain.SyncStageMerging || got.Kind != domain.SyncLogKindFull {
		t.Errorf("stage %q kind %q, want a full sync that is merging while another part still uploads", got.Stage, got.Kind)
	}
	if got.Upload != (domain.SyncProgressUpload{Received: 500, Expected: 800}) || partsOf(t, tracker) != (domain.SyncProgressParts{Total: 4}) {
		t.Errorf("upload = %+v parts %+v, want 500 of 800 and 0 of 4", got.Upload, got.Parts)
	}

	second.Sending()
	if stage := onlyProgress(t, tracker).Stage; stage != domain.SyncStageSending {
		t.Errorf("stage = %q, want sending", stage)
	}

	second.Answered()
	second.End()
	got = onlyProgress(t, tracker)
	if got.Stage != domain.SyncStageReceiving || partsOf(t, tracker) != (domain.SyncProgressParts{Done: 1, Total: 4}) {
		t.Errorf("after one part ended: stage %q parts %+v, want receiving with 1 of 4", got.Stage, got.Parts)
	}
	if got.Upload != (domain.SyncProgressUpload{Received: 0, Expected: 300}) {
		t.Errorf("upload = %+v, want 0 of 300 in flight", got.Upload)
	}

	first.Received(300)
	answer(first)
	if got := onlyProgress(t, tracker); got.Stage != domain.SyncStageWaiting || partsOf(t, tracker) != (domain.SyncProgressParts{Done: 2, Total: 4}) {
		t.Errorf("between requests: %+v parts %+v, want waiting with 2 of 4", got, got.Parts)
	}
}

func TestProgress_PartsCountDistinctAnsweredIndexes(t *testing.T) {
	tracker, _, _ := newTestTracker()

	answer(begin(tracker, phone, uploadPart(0, 3)))
	answer(begin(tracker, phone, uploadPart(0, 3)))
	begin(tracker, phone, uploadPart(1, 3)).End()
	answer(begin(tracker, phone, uploadPart(2, 3)))

	if got := partsOf(t, tracker); got != (domain.SyncProgressParts{Done: 2, Total: 3}) {
		t.Errorf("parts = %+v, want 2 of 3: a repeat counts once and an unanswered part not at all", got)
	}
}

func TestProgress_ANewPartCountStartsTheCountAgain(t *testing.T) {
	tracker, _, _ := newTestTracker()
	answer(begin(tracker, phone, uploadPart(0, 3)))

	begin(tracker, phone, uploadPart(0, 5))

	if got := partsOf(t, tracker); got != (domain.SyncProgressParts{Total: 5}) {
		t.Errorf("parts = %+v, want 0 of 5", got)
	}
}

func TestProgress_AnOldRequestCannotChangeTheCountOfARestartedSync(t *testing.T) {
	tracker, _, _ := newTestTracker()
	old := begin(tracker, phone, uploadPart(0, 4))
	for index := range 3 {
		answer(begin(tracker, phone, uploadPart(index, 8)))
	}

	old.Merging()
	old.Sending()
	if got := partsOf(t, tracker); got != (domain.SyncProgressParts{Done: 3, Total: 8}) {
		t.Fatalf("parts = %+v after the old request's late stages, want the restarted sync still at 3 of 8", got)
	}

	old.Answered()
	old.End()
	for index := 3; index < 8; index++ {
		answer(begin(tracker, phone, uploadPart(index, 8)))
	}
	if got := partsOf(t, tracker); got != (domain.SyncProgressParts{Done: 8, Total: 8}) {
		t.Errorf("parts = %+v, want the restarted sync to reach 8 of 8", got)
	}
}

func TestProgress_ALateHookOfAFinishedSyncChangesNothingInTheNextOne(t *testing.T) {
	tracker, _, _ := newTestTracker()
	stale := begin(tracker, phone, UploadInfo{Full: true, Part: &Part{Index: 0, Count: 4}, ExpectedBytes: 900})
	stale.Received(900)
	tracker.finish("key1", phone, domain.SyncLogStatusFailed, "gave up")
	fresh := begin(tracker, phone, UploadInfo{Full: true, Part: &Part{Index: 0, Count: 8}, ExpectedBytes: 100})
	answer(fresh)
	before := onlyProgress(t, tracker)
	beforeParts := partsOf(t, tracker)

	stale.Merging()
	stale.Sending()
	stale.Answered()
	stale.End()

	if got := onlyProgress(t, tracker); got.Stage != before.Stage || got.Upload != before.Upload || got.BytesReceived != before.BytesReceived || got.Kind != before.Kind {
		t.Errorf("new sync = %+v after the old request's hooks, want it unchanged from %+v", got, before)
	}
	if got := partsOf(t, tracker); got != beforeParts || got != (domain.SyncProgressParts{Done: 1, Total: 8}) {
		t.Errorf("parts = %+v, want the new sync still at 1 of 8", got)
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
	begin(tracker, phone, UploadInfo{ExpectedBytes: 100}).Received(100)
	begin(tracker, phone, UploadInfo{ExpectedBytes: -1}).Received(40)

	if got := onlyProgress(t, tracker).Upload; got != (domain.SyncProgressUpload{Received: 140}) {
		t.Errorf("upload = %+v, want 140 received of an unknown total", got)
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

func TestProgress_UntrackableRequestsStillEndOnce(t *testing.T) {
	tracker, _, _ := newTestTracker()
	ended := 0
	requests := []*RequestProgress{
		nil,
		tracker.beginRequest(zerolog.Nop(), "", phone),
		tracker.beginRequest(zerolog.Nop(), "key1", domain.DeviceInfo{}),
		UntrackedRequest(func() { ended++ }),
	}

	for _, request := range requests {
		request.Receiving(UploadInfo{ExpectedBytes: 3})
		request.Received(3)
		answer(request)
		request.End()
	}

	if open := tracker.progress("key1"); len(open) != 0 {
		t.Errorf("syncs in progress = %+v, want none", open)
	}
	if ended != 1 {
		t.Errorf("finished calls = %d, want exactly one", ended)
	}
}

func TestProgress_EndFinishesTheRequestSoTheSessionCanExpire(t *testing.T) {
	tracker, clock, _ := newTestTracker()
	request := begin(tracker, phone, UploadInfo{})

	clock.Advance(time.Hour)
	tracker.expireIdle()
	if len(tracker.openSyncs("key1")) != 1 {
		t.Fatal("the session expired while its request was in flight")
	}

	request.End()
	request.End()
	clock.Advance(idleLimitWithoutStart)
	tracker.expireIdle()
	if open := tracker.openSyncs("key1"); len(open) != 0 {
		t.Errorf("open sessions = %+v, want the session expired once its request ended", open)
	}
}

func TestProgress_ASessionWithProgressClosesWithTheSameHistoryEntry(t *testing.T) {
	observation := mergeObservation{full: true, uploadedItems: 7, sentItems: 2, bytesReceived: 900, changes: domain.SyncChanges{MangaAdded: 3}}
	run := func(withProgress bool) closedSync {
		tracker, clock, log := newTestTracker()
		tracker.started("key1", phone)
		clock.Advance(time.Second)
		finished := func() {}
		var request *RequestProgress
		if withProgress {
			request = begin(tracker, phone, UploadInfo{Full: true, Part: &Part{Index: 0, Count: 2}, ExpectedBytes: 900})
			request.Received(900)
			request.Merging()
		} else {
			finished = tracker.request("key1", phone)
		}
		clock.Advance(time.Second)
		tracker.merged("key1", phone, observation)
		request.Sending()
		request.Answered()
		clock.Advance(time.Second)
		request.End()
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
			request := begin(tracker, phone, UploadInfo{Full: true, Part: &Part{Index: index, Count: requests}, ExpectedBytes: 4096})
			for sent := int64(1024); sent <= 4096; sent += 1024 {
				request.Received(sent)
			}
			request.Merging()
			tracker.merged("key1", phone, mergeObservation{full: true, uploadedItems: 1, bytesReceived: 4096})
			answer(request)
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
	if got.Stage != domain.SyncStageWaiting || partsOf(t, tracker) != (domain.SyncProgressParts{Done: requests, Total: requests}) || got.BytesReceived != requests*4096 {
		t.Errorf("progress = %+v parts %+v, want waiting with every part done and every byte counted", got, got.Parts)
	}
}

func TestProgress_APanickingHookIsRecoveredLoggedWithItsStackAndStillEndsTheRequest(t *testing.T) {
	logs := &logCapture{}
	ended := 0
	broken := &RequestProgress{log: zerolog.New(logs), session: &syncSession{}, finished: func() { ended++ }}

	broken.Receiving(UploadInfo{ExpectedBytes: 3})
	broken.Received(3)
	broken.Merging()
	broken.Sending()
	broken.Answered()
	broken.End()

	if ended != 1 {
		t.Errorf("finished calls = %d, want the request ended despite the panics", ended)
	}
	entries := logs.entries(t)
	if len(entries) != 5 {
		t.Fatalf("log lines = %d, want one per panicking hook: %s", len(entries), logs.raw())
	}
	for _, entry := range entries {
		stack, _ := entry["stack"].(string)
		if entry["level"] != "error" || stack == "" || entry["panic"] == nil {
			t.Errorf("log line %v, want an error with the panic and its stack", entry)
		}
	}
}

func TestService_TrackSyncRequestOpensTheSyncLikeAnObservedRequest(t *testing.T) {
	svc, _ := newTestService(t)
	request := svc.TrackSyncRequest("key1", device("A"))
	request.Receiving(UploadInfo{Full: true})

	open, err := svc.SyncProgress(context.Background(), "key1")
	if err != nil || len(open) != 1 || open[0].Stage != domain.SyncStageReceiving || open[0].Kind != domain.SyncLogKindFull {
		t.Fatalf("SyncProgress() = %+v, %v, want the tracked request receiving a full sync", open, err)
	}

	request.End()
	if got := svc.sessions.openSyncs("key1"); len(got) != 1 || got[0].Protocol != ProtocolV2 {
		t.Errorf("open sessions = %+v, want the v2 session the request opened", got)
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
