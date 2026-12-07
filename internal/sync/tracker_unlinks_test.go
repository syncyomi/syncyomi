package sync

import (
	"context"
	"slices"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/database"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/logger"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/encoding/protowire"
)

const allTrackers = "1-9"

func trackerSync(t *testing.T, svc *service, dev string, req MergeRequest, manga ...*pb.BackupManga) *MergeResponse {
	t.Helper()
	req.Device, req.Backup, req.KnownTrackers = device(dev), library(nil, manga...), knownTrackers(t, allTrackers)
	return mergeAs(t, svc, req)
}

func trackerDelta(t *testing.T, svc *service, dev string, cursor int64, manga ...*pb.BackupManga) *MergeResponse {
	t.Helper()
	return trackerSync(t, svc, dev, MergeRequest{Cursor: cursor}, manga...)
}

func unlink(t *testing.T, svc *service, dev string, tracker int32) int {
	t.Helper()
	return deleteClientItems(t, svc, dev, merge.Tombstone{Kind: merge.KindTracking, Key: backup.TrackingKey(fullMangaKey, tracker), At: 5000})
}

func trackingDeletion(tracker int32) string {
	return "tracking " + backup.TrackingKey(fullMangaKey, tracker)
}

func TestTrackerUnlinks_AnUploadThatNeverSawALinkKeepsItAndReceivesIt(t *testing.T) {
	svc, _ := newTestService(t)
	seed := trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal")))
	bSynced := trackerDelta(t, svc, "B", 0)
	trackerDelta(t, svc, "A", seed.Cursor, trackedManga(2, trackOf(1, "mal"), trackOf(3, "kitsu linked on A")))

	resp := trackerDelta(t, svc, "B", bSynced.Cursor, trackedManga(3, trackOf(1, "mal progress on B")))

	want := map[int32]string{1: "mal progress on B", 3: "kitsu linked on A"}
	assertTracking(t, "stored", storedTracking(t, svc), want)
	assertTracking(t, "B's answer", urls(resp.Backup)["/m"].GetTracking(), want)
	if !resp.Changed {
		t.Error("B's answer is marked unchanged, want it to carry the link B lacks")
	}
}

func TestTrackerUnlinks_AnUploadThatLacksOnlyATrackerItCannotStoreIsNotSentTheMangaBack(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, library(nil, trackedManga(1, trackOf(1, "mal"), trackOf(60, "a tracker B cannot store"))))
	bSynced := trackerDelta(t, svc, "B", seed.Cursor)

	resp := trackerDelta(t, svc, "B", bSynced.Cursor, trackedManga(2, trackOf(1, "mal progress on B")))

	assertTracking(t, "stored", storedTracking(t, svc), map[int32]string{1: "mal progress on B", 60: "a tracker B cannot store"})
	if resp.Changed || len(resp.Backup.BackupManga) != 0 {
		t.Errorf("changed = %v manga = %v, want an unchanged answer without the manga", resp.Changed, resp.Backup.BackupManga)
	}
}

func TestTrackerUnlinks_AnExplicitUnlinkReachesTheOtherDeviceAndItsOldCopyDoesNotUndoIt(t *testing.T) {
	onePart := Part{Index: 0, Count: 1}
	tests := []struct {
		name   string
		upload func(cursor int64) MergeRequest
	}{
		{name: "in a delta sync", upload: func(cursor int64) MergeRequest { return MergeRequest{Cursor: cursor} }},
		{name: "in a full sync", upload: func(cursor int64) MergeRequest { return MergeRequest{Cursor: cursor, Full: true} }},
		{name: "in a sync in parts", upload: func(cursor int64) MergeRequest {
			return MergeRequest{Cursor: cursor, Full: true, Part: &onePart}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			seed := trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal"), trackOf(2, "anilist")))
			trackerDelta(t, svc, "B", 0)

			if applied := unlink(t, svc, "B", 1); applied != 1 {
				t.Fatalf("applied = %d, want the unlink applied", applied)
			}
			assertTracking(t, "after the unlink, stored", storedTracking(t, svc), map[int32]string{2: "anilist"})

			stale := trackedManga(4, trackOf(1, "mal, edited on A before it synced"), trackOf(2, "anilist"))
			stale.LastModifiedAt = 9000
			resp := trackerSync(t, svc, "A", tc.upload(seed.Cursor), stale)

			assertTracking(t, "after A's old copy, stored", storedTracking(t, svc), map[int32]string{2: "anilist"})
			if !slices.Contains(deletionKeys(resp.Backup), trackingDeletion(1)) {
				t.Errorf("A's deletions = %v, want %q", deletionKeys(resp.Backup), trackingDeletion(1))
			}
			if !resp.Changed {
				t.Error("A's answer is marked unchanged although it carries an unlink")
			}
			for _, d := range resp.Backup.Deletions {
				if d.Kind == "tracking" && d.At != 5000 {
					t.Errorf("deletion at = %d, want the unlink's time 5000", d.At)
				}
			}
		})
	}
}

func TestTrackerUnlinks_ADeltaDeliversTheUnlinkToADeviceThatUploadsNothing(t *testing.T) {
	svc, _ := newTestService(t)
	seed := trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal"), trackOf(2, "anilist")))
	unlink(t, svc, "B", 1)

	resp := trackerDelta(t, svc, "A", seed.Cursor)

	if !slices.Contains(deletionKeys(resp.Backup), trackingDeletion(1)) || !resp.Changed {
		t.Errorf("deletions = %v changed = %v, want the unlink delivered", deletionKeys(resp.Backup), resp.Changed)
	}
	assertTracking(t, "the manga A receives", urls(resp.Backup)["/m"].GetTracking(), map[int32]string{2: "anilist"})
	again := trackerDelta(t, svc, "A", resp.Cursor)
	if again.Changed || len(again.Backup.Deletions) != 0 {
		t.Errorf("second delta changed = %v deletions = %v, want nothing more", again.Changed, deletionKeys(again.Backup))
	}
}

func TestTrackerUnlinks_ARelinkAfterTheUnlinkComesBackAndStays(t *testing.T) {
	tests := []struct {
		name      string
		relinker  string
		sawUnlink bool
	}{
		{name: "by a device that received the unlink", relinker: "A", sawUnlink: true},
		{name: "by the device that unlinked, before its next sync", relinker: "B"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			seed := trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal")))
			bSynced := trackerDelta(t, svc, "B", 0)
			unlink(t, svc, "B", 1)
			cursor := bSynced.Cursor
			if tc.sawUnlink {
				cursor = trackerDelta(t, svc, tc.relinker, seed.Cursor).Cursor
			}

			relinked := trackerDelta(t, svc, tc.relinker, cursor, trackedManga(2, trackOf(1, "mal linked again")))

			assertTracking(t, "after the re-link, stored", storedTracking(t, svc), map[int32]string{1: "mal linked again"})
			trackerDelta(t, svc, "C", relinked.Cursor, trackedManga(3))
			assertTracking(t, "after another device's upload, stored", storedTracking(t, svc), map[int32]string{1: "mal linked again"})
			if applied := unlink(t, svc, "C", 1); applied != 1 {
				t.Errorf("a second unlink applied = %d, want 1", applied)
			}
			assertTracking(t, "after the second unlink, stored", storedTracking(t, svc), map[int32]string{})
		})
	}
}

func TestTrackerUnlinks_AnUnlinkThatMatchesNothingChangesNothing(t *testing.T) {
	svc, db := newTestService(t)
	if err := database.NewAPIRepo(logger.Mock(), db).Store(context.Background(), &domain.APIKey{Name: "other", Key: "key2", Scopes: []string{}}); err != nil {
		t.Fatal(err)
	}
	otherManga := trackedManga(1, trackOf(7, "another key's tracker"))
	otherManga.Url = "/other-key"
	if _, err := svc.Merge(context.Background(), MergeRequest{APIKey: "key2", Device: device("X"), Full: true, Backup: library(nil, otherManga)}); err != nil {
		t.Fatal(err)
	}
	seed := trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal")))

	tests := []struct {
		name string
		key  string
	}{
		{name: "a tracker the manga does not have", key: backup.TrackingKey(fullMangaKey, 2)},
		{name: "a manga the server does not hold", key: backup.TrackingKey(backup.MangaKey(1, "/missing"), 1)},
		{name: "a manga of another key", key: backup.TrackingKey(backup.MangaKey(1, "/other-key"), 7)},
		{name: "a key without a tracker id", key: fullMangaKey},
		{name: "a tracker id that is not a number", key: fullMangaKey + "\x1fmal"},
		{name: "tracker id zero", key: fullMangaKey + "\x1f0"},
		{name: "a negative tracker id", key: fullMangaKey + "\x1f-1"},
		{name: "a tracker id with a leading zero", key: fullMangaKey + "\x1f01"},
		{name: "a tracker id past 32 bits", key: fullMangaKey + "\x1f99999999999"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			applied := deleteClientItems(t, svc, "B", merge.Tombstone{Kind: merge.KindTracking, Key: tc.key, At: 5000})

			if applied != 0 || currentSeq(t, svc) != seed.Cursor {
				t.Errorf("applied = %d, store moved from %d to %d, want no effect", applied, seed.Cursor, currentSeq(t, svc))
			}
			assertTracking(t, "stored", storedTracking(t, svc), map[int32]string{1: "mal"})
		})
	}

	var other *merge.Item
	err := svc.store.ReadTx(context.Background(), "key2", func(tx domain.SyncStoreReader) error {
		found, err := tx.GetItems(context.Background(), merge.KindManga, []string{backup.MangaKey(1, "/other-key")})
		other = found[backup.MangaKey(1, "/other-key")]
		return err
	})
	if err != nil || other == nil || len(backup.TrackerIDs(other.Payload)) != 1 {
		t.Errorf("the other key's manga = %v err = %v, want its tracker untouched", other, err)
	}
}

func TestTrackerUnlinks_SeveralUnlinksOfOneMangaInOneRequestAllApply(t *testing.T) {
	svc, _ := newTestService(t)
	trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal"), trackOf(2, "anilist"), trackOf(3, "kitsu")))

	applied := deleteClientItems(t, svc, "B",
		merge.Tombstone{Kind: merge.KindTracking, Key: backup.TrackingKey(fullMangaKey, 1), At: 5000},
		merge.Tombstone{Kind: merge.KindTracking, Key: backup.TrackingKey(fullMangaKey, 3), At: 5000},
		merge.Tombstone{Kind: merge.KindTracking, Key: backup.TrackingKey(fullMangaKey, 3), At: 6000},
	)

	if applied != 2 {
		t.Errorf("applied = %d, want 2", applied)
	}
	assertTracking(t, "stored", storedTracking(t, svc), map[int32]string{2: "anilist"})
}

func TestTrackerUnlinks_AlternatingClientsSettleWithoutGrowingOrWriting(t *testing.T) {
	svc, _ := newTestService(t)
	lib := library(nil, trackedManga(1, trackOf(9, "kavita"), trackOf(1, "mal"), trackOf(2, "anilist")))
	lib.BackupSources = []*pb.BackupSource{{Name: "A named source", SourceId: 1}}
	sync2(t, svc, "phone", 0, true, lib)
	unlink(t, svc, "phone", 2)
	settledSeq := currentSeq(t, svc)
	settled := storedPayload(t, svc, merge.KindManga, fullMangaKey)

	for round := range int64(4) {
		fromA := trackedManga(1, trackOf(1, "mal"))
		fromA.LastModifiedAt = 3000 + round
		trackerDelta(t, svc, "A", settledSeq, fromA)
		fromB := trackedManga(1, trackOf(1, "mal"), trackOf(9, "kavita"))
		fromB.LastModifiedAt = 4000 + round
		trackerSync(t, svc, "B", MergeRequest{Cursor: settledSeq, Full: true}, fromB)

		if seq := currentSeq(t, svc); seq != settledSeq {
			t.Fatalf("round %d: store moved from %d to %d, want no write once settled", round, settledSeq, seq)
		}
		if now := storedPayload(t, svc, merge.KindManga, fullMangaKey); string(now) != string(settled) {
			t.Fatalf("round %d: the stored manga changed from %d to %d bytes", round, len(settled), len(now))
		}
	}
}

func TestTrackerUnlinks_AClientWithoutTheHeaderIsNotFilteredByAnUnlink(t *testing.T) {
	svc, _ := newTestService(t)
	seed := trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal"), trackOf(2, "anilist")))
	unlink(t, svc, "B", 1)

	sync2(t, svc, "old phone", seed.Cursor, false, library(nil, trackedManga(2, trackOf(1, "mal from an old app"))))

	assertTracking(t, "stored", storedTracking(t, svc), map[int32]string{1: "mal from an old app"})
}

func TestTrackerUnlinks_AMergeRecomputedAfterAnUnlinkDropsTheStaleEntry(t *testing.T) {
	svc, _ := newTestService(t)
	seed := trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal"), trackOf(2, "anilist")))
	rec := recordStore(svc)
	fired := false
	rec.afterRead = func(calls []string) {
		if fired || !slices.Contains(calls, "Categories") {
			return
		}
		fired = true
		ctx := context.Background()
		err := rec.SyncStore.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
			res, _, err := svc.deletionResult(ctx, tx, []merge.Tombstone{{Kind: merge.KindTracking, Key: backup.TrackingKey(fullMangaKey, 1), At: 5000}}, "B")
			if err != nil {
				return err
			}
			_, _, err = tx.Apply(ctx, res, "B")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	resp := trackerDelta(t, svc, "A", seed.Cursor, trackedManga(2, trackOf(1, "mal, stale"), trackOf(2, "anilist")))

	if !fired {
		t.Fatal("the merge never prepared against a read transaction")
	}
	assertTracking(t, "stored", storedTracking(t, svc), map[int32]string{2: "anilist"})
	if !slices.Contains(deletionKeys(resp.Backup), trackingDeletion(1)) {
		t.Errorf("deletions = %v, want the unlink", deletionKeys(resp.Backup))
	}
}

func TestTrackerUnlinks_TheSyncHistoryCountsAnUnlinkAsOneChangedManga(t *testing.T) {
	svc, _ := newTestService(t)
	trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal")))
	report(t, svc, "A", "SYNC_SUCCESS", "")
	trackerDelta(t, svc, "B", 0)

	unlink(t, svc, "B", 1)

	if got, want := finishedSync(t, svc, "B").Changes, (domain.SyncChanges{MangaChanged: 1}); got != want {
		t.Errorf("changes = %+v, want %+v", got, want)
	}
}

func TestTrackerUnlinks_AnUnlinkWithoutAUsableTimeIsStampedByTheServer(t *testing.T) {
	for name, at := range map[string]int64{"a negative time": -1, "no time": 0, "the earliest time": 1} {
		t.Run(name, func(t *testing.T) {
			svc, _ := newTestService(t)
			seed := trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal"), trackOf(2, "anilist")))
			key := backup.TrackingKey(fullMangaKey, 1)

			applied := deleteClientItems(t, svc, "B", merge.Tombstone{Kind: merge.KindTracking, Key: key, At: at})

			unlinked := storedItem(t, svc, merge.KindTracking, key)
			if applied != 1 || unlinked == nil || !unlinked.Deleted || unlinked.ModifiedAt <= 0 {
				t.Fatalf("applied = %d, stored unlink = %+v, want it applied, deleted and stamped", applied, unlinked)
			}
			assertTracking(t, "stored", storedTracking(t, svc), map[int32]string{2: "anilist"})
			resp := trackerDelta(t, svc, "A", seed.Cursor, trackedManga(2, trackOf(1, "mal, stale"), trackOf(2, "anilist")))
			if !slices.Contains(deletionKeys(resp.Backup), trackingDeletion(1)) {
				t.Errorf("A's deletions = %v, want the unlink", deletionKeys(resp.Backup))
			}
			assertTracking(t, "after A's old copy, stored", storedTracking(t, svc), map[int32]string{2: "anilist"})
		})
	}
}

func TestTrackerUnlinks_TheCursorDecidesWhetherAnUploadedEntryIsStale(t *testing.T) {
	tests := []struct {
		name       string
		cursor     func(unlinkSeq int64) int64
		wantStored map[int32]string
		wantTold   bool
	}{
		{name: "a first sync with cursor 0", cursor: func(int64) int64 { return 0 }, wantStored: map[int32]string{2: "anilist"}, wantTold: true},
		{name: "a cursor just before the unlink", cursor: func(seq int64) int64 { return seq - 1 }, wantStored: map[int32]string{2: "anilist"}, wantTold: true},
		{name: "a cursor at the unlink", cursor: func(seq int64) int64 { return seq }, wantStored: map[int32]string{1: "mal from C", 2: "anilist"}},
		{name: "a cursor ahead of the server", cursor: func(int64) int64 { return 999999 }, wantStored: map[int32]string{2: "anilist"}, wantTold: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal"), trackOf(2, "anilist")))
			unlink(t, svc, "B", 1)
			unlinkSeq := currentSeq(t, svc)

			resp := trackerDelta(t, svc, "C", tc.cursor(unlinkSeq), trackedManga(2, trackOf(1, "mal from C"), trackOf(2, "anilist")))

			assertTracking(t, "stored", storedTracking(t, svc), tc.wantStored)
			if told := slices.Contains(deletionKeys(resp.Backup), trackingDeletion(1)); told != tc.wantTold {
				t.Errorf("deletion listed = %v (%v), want %v", told, deletionKeys(resp.Backup), tc.wantTold)
			}
		})
	}
}

func TestTrackerUnlinks_AStaleEntryForATrackerLinkedAgainIsReplacedNotDeleted(t *testing.T) {
	onePart := Part{Index: 0, Count: 1}
	tests := []struct {
		name   string
		upload func(cursor int64) MergeRequest
	}{
		{name: "in a delta sync", upload: func(cursor int64) MergeRequest { return MergeRequest{Cursor: cursor} }},
		{name: "in a full sync", upload: func(cursor int64) MergeRequest { return MergeRequest{Cursor: cursor, Full: true} }},
		{name: "in a sync in parts", upload: func(cursor int64) MergeRequest {
			return MergeRequest{Cursor: cursor, Full: true, Part: &onePart}
		}},
		{name: "in a first sync with cursor 0", upload: func(int64) MergeRequest { return MergeRequest{Full: true} }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			seed := trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal")))
			cSynced := trackerDelta(t, svc, "C", seed.Cursor)
			unlink(t, svc, "B", 1)
			aSynced := trackerDelta(t, svc, "A", seed.Cursor)
			trackerDelta(t, svc, "A", aSynced.Cursor, trackedManga(2, trackOf(1, "mal linked again on A")))

			resp := trackerSync(t, svc, "C", tc.upload(cSynced.Cursor), trackedManga(3, trackOf(1, "mal, C's old entry")))

			want := map[int32]string{1: "mal linked again on A"}
			assertTracking(t, "stored", storedTracking(t, svc), want)
			assertTracking(t, "C's answer", urls(resp.Backup)["/m"].GetTracking(), want)
			if slices.Contains(deletionKeys(resp.Backup), trackingDeletion(1)) {
				t.Errorf("C's deletions = %v, want no unlink for a tracker that is linked", deletionKeys(resp.Backup))
			}
		})
	}
}

func TestTrackerUnlinks_AnUnlinkDoesNotBringADeletedMangaBack(t *testing.T) {
	svc, _ := newTestService(t)
	trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal")))
	deleteClientItems(t, svc, "A", merge.Tombstone{Kind: merge.KindManga, Key: fullMangaKey})
	before := currentSeq(t, svc)

	applied := unlink(t, svc, "B", 1)

	if applied != 0 || currentSeq(t, svc) != before || !storedItem(t, svc, merge.KindManga, fullMangaKey).Deleted {
		t.Errorf("applied = %d, store moved from %d to %d, want the manga left deleted", applied, before, currentSeq(t, svc))
	}
}

func TestTrackerUnlinks_ATrackingRowThatIsNotADeletionFiltersNothing(t *testing.T) {
	svc, _ := newTestService(t)
	seed := trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal")))
	ctx := context.Background()
	err := svc.store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		_, _, err := tx.Apply(ctx, &merge.Result{Writes: []*merge.Item{{
			Kind: merge.KindTracking, Key: backup.TrackingKey(fullMangaKey, 1), Payload: []byte{},
		}}}, "B")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	resp := trackerDelta(t, svc, "A", seed.Cursor, trackedManga(2, trackOf(1, "mal edited")))

	assertTracking(t, "stored", storedTracking(t, svc), map[int32]string{1: "mal edited"})
	if len(resp.Backup.Deletions) != 0 {
		t.Errorf("deletions = %v, want none", deletionKeys(resp.Backup))
	}
}

func TestTrackerUnlinks_ARepeatedUnlinkInOneRequestKeepsItsLatestTime(t *testing.T) {
	svc, _ := newTestService(t)
	trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal")))
	key := backup.TrackingKey(fullMangaKey, 1)

	applied := deleteClientItems(t, svc, "B",
		merge.Tombstone{Kind: merge.KindTracking, Key: key, At: 5000},
		merge.Tombstone{Kind: merge.KindTracking, Key: key, At: 7000},
		merge.Tombstone{Kind: merge.KindTracking, Key: key, At: 6000},
	)

	if unlinked := storedItem(t, svc, merge.KindTracking, key); applied != 1 || unlinked == nil || unlinked.ModifiedAt != 7000 {
		t.Errorf("applied = %d, stored unlink = %+v, want one unlink at 7000", applied, unlinked)
	}
}

func TestTrackerUnlinks_AMangaWithATrackingEntryThatCannotBeReadIsLeftAlone(t *testing.T) {
	svc, _ := newTestService(t)
	manga := trackedManga(1, trackOf(1, "mal"), trackOf(2, "anilist"))
	manga.ProtoReflect().SetUnknown(protowire.AppendVarint(protowire.AppendTag(nil, 18, protowire.VarintType), 3))
	seed := sync2(t, svc, "phone", 0, true, library(nil, manga))
	before := storedPayload(t, svc, merge.KindManga, fullMangaKey)
	if len(backup.TrackerIDs(before)) != 0 {
		t.Fatalf("the fixture's tracking is readable: %v", backup.TrackerIDs(before))
	}

	applied := unlink(t, svc, "B", 1)

	if applied != 0 || currentSeq(t, svc) != seed.Cursor {
		t.Errorf("applied = %d, store moved from %d to %d, want no effect", applied, seed.Cursor, currentSeq(t, svc))
	}
	if after := storedPayload(t, svc, merge.KindManga, fullMangaKey); string(after) != string(before) {
		t.Error("the stored manga changed")
	}
	if unlinked := storedItem(t, svc, merge.KindTracking, backup.TrackingKey(fullMangaKey, 1)); unlinked != nil {
		t.Errorf("stored unlink = %+v, want none", unlinked)
	}
}

func TestTrackerUnlinks_OnlyADeletionOfALinkedTrackerIsLeftOutOfAnAnswer(t *testing.T) {
	svc, _ := newTestService(t)
	trackerDelta(t, svc, "A", 0, trackedManga(1, trackOf(1, "mal"), trackOf(2, "anilist")))
	key := func(tracker int32) string { return backup.TrackingKey(fullMangaKey, tracker) }
	items := []*merge.Item{
		{Kind: merge.KindTracking, Key: key(1), Deleted: true},
		{Kind: merge.KindTracking, Key: key(2)},
		{Kind: merge.KindTracking, Key: key(3), Deleted: true},
		{Kind: merge.KindTracking, Key: "not a tracking key", Deleted: true},
		{Kind: merge.KindChapter, Key: key(1), Deleted: true},
	}

	var kept []*merge.Item
	err := svc.store.ReadTx(context.Background(), "key1", func(tx domain.SyncStoreReader) error {
		var err error
		kept, err = withoutSupersededUnlinks(context.Background(), tx, items)
		return err
	})

	if err != nil || !slices.Equal(kept, items[1:]) {
		t.Errorf("kept %d of %d items (err %v), want every item but the unlink of the linked tracker 1", len(kept), len(items), err)
	}
}

func BenchmarkWithoutSupersededUnlinks_ManyUnlinksOfOneManga(b *testing.B) {
	const trackers = 4000
	svc, _ := newTestService(b)
	manga := trackedManga(1)
	items := make([]*merge.Item, 0, trackers)
	for tracker := int32(1); tracker <= trackers; tracker++ {
		manga.Tracking = append(manga.Tracking, trackOf(tracker, "t"))
		items = append(items, &merge.Item{Kind: merge.KindTracking, Key: backup.TrackingKey(fullMangaKey, tracker), Deleted: true})
	}
	if _, err := svc.Merge(context.Background(), MergeRequest{APIKey: "key1", Device: device("A"), Full: true, Backup: library(nil, manga)}); err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	for b.Loop() {
		err := svc.store.ReadTx(ctx, "key1", func(tx domain.SyncStoreReader) error {
			_, err := withoutSupersededUnlinks(ctx, tx, items)
			return err
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}
