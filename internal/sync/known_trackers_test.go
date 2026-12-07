package sync

import (
	"bytes"
	"context"
	"slices"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/proto"
)

const (
	limitedTrackers      = "1-5"
	fieldsWithTracking   = "manga=1-9,13,14,16-18,100,101,103-106,109,111,112"
	fieldsWithNoTracking = "manga=1-9,13,14,16,17,100,101,103-106,109,111,112"
)

func knownTrackers(t *testing.T, header string) *backup.TrackerSet {
	t.Helper()
	known, err := backup.ParseKnownTrackers(header)
	if err != nil {
		t.Fatalf("ParseKnownTrackers(%q): %v", header, err)
	}
	return known
}

func trackOf(id int32, title string) *pb.BackupTracking {
	return &pb.BackupTracking{SyncId: id, Title: title, MediaId: int64(id) * 100, Score: 7, Private: true}
}

func trackedManga(version int64, tracking ...*pb.BackupTracking) *pb.BackupManga {
	manga := mangaOf(1, "/m", version, true)
	manga.LastModifiedAt = 1000 * version
	manga.Notes = "phone notes"
	manga.Tracking = tracking
	return manga
}

type trackerClient struct {
	fields   string
	trackers string
}

func (c trackerClient) request(t *testing.T, req MergeRequest) MergeRequest {
	t.Helper()
	if c.fields != "" {
		req.KnownFields = knownFields(t, c.fields)
	}
	if c.trackers != "" {
		req.KnownTrackers = knownTrackers(t, c.trackers)
	}
	return req
}

func (c trackerClient) delta(t *testing.T, svc *service, cursor int64, manga *pb.BackupManga) *MergeResponse {
	t.Helper()
	return mergeAs(t, svc, c.request(t, MergeRequest{Device: device(limitedDevice), Cursor: cursor, Backup: library(nil, manga)}))
}

func storedTracking(t *testing.T, svc *service) []*pb.BackupTracking {
	t.Helper()
	manga := &pb.BackupManga{}
	if err := proto.Unmarshal(storedPayload(t, svc, merge.KindManga, fullMangaKey), manga); err != nil {
		t.Fatal(err)
	}
	return manga.Tracking
}

func trackingTitles(tracking []*pb.BackupTracking) map[int32]string {
	titles := map[int32]string{}
	for _, entry := range tracking {
		titles[entry.SyncId] += entry.Title
	}
	return titles
}

func assertTracking(t *testing.T, what string, tracking []*pb.BackupTracking, want map[int32]string) {
	t.Helper()
	got := trackingTitles(tracking)
	if len(tracking) != len(want) || len(got) != len(want) {
		t.Errorf("%s tracking = %v, want exactly %v", what, tracking, want)
		return
	}
	for id, title := range want {
		if got[id] != title {
			t.Errorf("%s tracker %d = %q, want %q", what, id, got[id], title)
		}
	}
}

func rawTracker(t *testing.T, payload []byte, id int32) []byte {
	t.Helper()
	manga := &pb.BackupManga{}
	if err := proto.Unmarshal(payload, manga); err != nil {
		t.Fatal(err)
	}
	for _, entry := range manga.Tracking {
		if entry.SyncId == id {
			return mustMarshal(t, entry)
		}
	}
	return nil
}

func TestKnownTrackers_ALimitedClientAddsAndReplacesButNeverRemovesByLeavingOut(t *testing.T) {
	limited := trackerClient{trackers: limitedTrackers}
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, library(nil, trackedManga(1, trackOf(1, "mal by phone"), trackOf(9, "kavita by phone"))))
	phoneOnly := rawTracker(t, storedPayload(t, svc, merge.KindManga, fullMangaKey), 9)

	edited := limited.delta(t, svc, seed.Cursor, trackedManga(2, trackOf(1, "mal by limited"), trackOf(2, "anilist by limited")))

	assertTracking(t, "after the limited edit, stored", storedTracking(t, svc), map[int32]string{1: "mal by limited", 2: "anilist by limited", 9: "kavita by phone"})
	if now := rawTracker(t, storedPayload(t, svc, merge.KindManga, fullMangaKey), 9); !bytes.Equal(now, phoneOnly) || len(phoneOnly) == 0 {
		t.Errorf("tracker 9 = %x, want the stored bytes %x", now, phoneOnly)
	}
	tablet := sync2(t, svc, "tablet", 0, true, &pb.Backup{})
	assertTracking(t, "a new full client's", urls(tablet.Backup)["/m"].GetTracking(), map[int32]string{1: "mal by limited", 2: "anilist by limited", 9: "kavita by phone"})

	leftOut := limited.delta(t, svc, edited.Cursor, trackedManga(3, trackOf(2, "anilist by limited")))

	assertTracking(t, "after the limited client left tracker 1 out, stored", storedTracking(t, svc), map[int32]string{1: "mal by limited", 2: "anilist by limited", 9: "kavita by phone"})

	removed := sync2(t, svc, "phone", leftOut.Cursor, false, library(nil, trackedManga(4, trackOf(2, "anilist by limited"))))

	assertTracking(t, "after a client without the header replaced the list, stored", storedTracking(t, svc), map[int32]string{2: "anilist by limited"})

	limited.delta(t, svc, removed.Cursor, trackedManga(5))

	assertTracking(t, "after the limited client sent no tracking, stored", storedTracking(t, svc), map[int32]string{2: "anilist by limited"})
}

func TestKnownTrackers_WithoutTheTrackersHeaderTrackingFollowsTheFieldsRule(t *testing.T) {
	tests := []struct {
		name   string
		client trackerClient
		upload []*pb.BackupTracking
		want   map[int32]string
	}{
		{name: "no header at all", upload: []*pb.BackupTracking{trackOf(1, "mal by limited")}, want: map[int32]string{1: "mal by limited"}},
		{name: "no header and no tracking keeps the stored list", want: map[int32]string{1: "mal by phone", 9: "kavita by phone"}},
		{name: "known fields listing tracking", client: trackerClient{fields: fieldsWithTracking}, want: map[int32]string{}},
		{name: "known fields leaving tracking out, nothing uploaded", client: trackerClient{fields: fieldsWithNoTracking}, want: map[int32]string{1: "mal by phone", 9: "kavita by phone"}},
		{name: "known fields leaving tracking out, a list uploaded", client: trackerClient{fields: fieldsWithNoTracking}, upload: []*pb.BackupTracking{trackOf(1, "mal by limited")}, want: map[int32]string{1: "mal by limited"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			seed := sync2(t, svc, "phone", 0, true, library(nil, trackedManga(1, trackOf(1, "mal by phone"), trackOf(9, "kavita by phone"))))

			tc.client.delta(t, svc, seed.Cursor, trackedManga(2, tc.upload...))

			assertTracking(t, "stored", storedTracking(t, svc), tc.want)
		})
	}
}

func TestKnownTrackers_CombineWithKnownFieldsInEverySyncMode(t *testing.T) {
	onePart := Part{Index: 0, Count: 1}
	modes := []struct {
		name   string
		upload func(cursor int64) MergeRequest
	}{
		{name: "delta", upload: func(cursor int64) MergeRequest { return MergeRequest{Cursor: cursor} }},
		{name: "full", upload: func(cursor int64) MergeRequest { return MergeRequest{Cursor: cursor, Full: true} }},
		{name: "parts", upload: func(cursor int64) MergeRequest {
			return MergeRequest{Cursor: cursor, Full: true, Part: &onePart}
		}},
	}
	clients := []struct {
		name      string
		client    trackerClient
		wantNotes string
	}{
		{name: "known fields absent", client: trackerClient{trackers: limitedTrackers}},
		{name: "known fields listing tracking", client: trackerClient{trackers: limitedTrackers, fields: fieldsWithTracking}, wantNotes: "phone notes"},
		{name: "known fields leaving tracking out", client: trackerClient{trackers: limitedTrackers, fields: fieldsWithNoTracking}, wantNotes: "phone notes"},
	}
	want := map[int32]string{1: "mal by phone", 2: "anilist by limited", 3: "kitsu by limited", 9: "kavita by phone"}
	for _, mode := range modes {
		for _, c := range clients {
			t.Run(mode.name+", "+c.name, func(t *testing.T) {
				svc, _ := newTestService(t)
				seed := sync2(t, svc, "phone", 0, true, library(nil,
					trackedManga(1, trackOf(1, "mal by phone"), trackOf(2, "anilist by phone"), trackOf(9, "kavita by phone"))))
				edit := trackedManga(2, trackOf(2, "anilist by limited"), trackOf(3, "kitsu by limited"))
				edit.Notes = ""

				req := mode.upload(seed.Cursor)
				req.Device, req.Backup = device(limitedDevice), library(nil, edit)
				mergeAs(t, svc, c.client.request(t, req))

				assertTracking(t, "stored", storedTracking(t, svc), want)
				tablet := urls(sync2(t, svc, "tablet", 0, true, &pb.Backup{}).Backup)["/m"]
				assertTracking(t, "a new full client's", tablet.GetTracking(), want)
				if tablet.GetNotes() != c.wantNotes {
					t.Errorf("notes = %q, want %q", tablet.GetNotes(), c.wantNotes)
				}
			})
		}
	}
}

func TestKnownTrackers_NothingIsKeptFromADeletedManga(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, library(nil, trackedManga(1, trackOf(9, "kavita by phone"))))
	if _, err := svc.DeleteItems(context.Background(), "key1", device("phone"), []merge.Tombstone{{Kind: merge.KindManga, Key: fullMangaKey}}); err != nil {
		t.Fatal(err)
	}

	trackerClient{trackers: limitedTrackers}.delta(t, svc, seed.Cursor, trackedManga(2, trackOf(1, "mal by limited")))

	if storedItem(t, svc, merge.KindManga, fullMangaKey).Deleted {
		t.Fatal("the newer upload did not replace the tombstone")
	}
	assertTracking(t, "stored", storedTracking(t, svc), map[int32]string{1: "mal by limited"})
}

func TestKnownTrackers_ATombstoneStillDeletesAMergedManga(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, library(nil, trackedManga(1, trackOf(9, "kavita by phone"))))
	trackerClient{trackers: limitedTrackers}.delta(t, svc, seed.Cursor, trackedManga(2, trackOf(1, "mal by limited")))

	applied, err := svc.DeleteItems(context.Background(), "key1", device(limitedDevice), []merge.Tombstone{{Kind: merge.KindManga, Key: fullMangaKey}})

	if err != nil || applied != 1 || !storedItem(t, svc, merge.KindManga, fullMangaKey).Deleted {
		t.Errorf("DeleteItems = %d, %v, want the manga deleted", applied, err)
	}
}

func TestKnownTrackers_AnUploadTheServerCopyBeatsChangesNothing(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, library(nil, trackedManga(5, trackOf(1, "mal by phone"), trackOf(9, "kavita by phone"))))
	before := storedPayload(t, svc, merge.KindManga, fullMangaKey)

	resp := trackerClient{trackers: limitedTrackers}.delta(t, svc, seed.Cursor, trackedManga(2))

	if after := storedPayload(t, svc, merge.KindManga, fullMangaKey); !bytes.Equal(after, before) || resp.Cursor != seed.Cursor {
		t.Errorf("stored payload changed or cursor moved (%d to %d) although the server copy won", seed.Cursor, resp.Cursor)
	}
	assertTracking(t, "the answer's", urls(resp.Backup)["/m"].GetTracking(), map[int32]string{1: "mal by phone", 9: "kavita by phone"})
}

func TestKnownTrackers_ANewMangaIsStoredAsUploaded(t *testing.T) {
	svc, _ := newTestService(t)

	trackerClient{trackers: limitedTrackers}.delta(t, svc, 0, trackedManga(1, trackOf(9, "an unknown tracker, uploaded anyway"), trackOf(1, "mal")))

	assertTracking(t, "stored", storedTracking(t, svc), map[int32]string{1: "mal", 9: "an unknown tracker, uploaded anyway"})
}

func TestKnownTrackers_AMergeRecomputedAfterAnotherWriteKeepsTheNewerStoredTrackers(t *testing.T) {
	svc, _ := newTestService(t)
	plain := svc.store
	seed := sync2(t, svc, "phone", 0, true, library(nil, trackedManga(1, trackOf(9, "kavita by phone"))))
	rec := recordStore(svc)
	fired := false
	rec.afterRead = func(calls []string) {
		if fired || !slices.Contains(calls, "Categories") {
			return
		}
		fired = true
		writeThroughPlainStore(t, svc, plain, "phone", library(nil, trackedManga(2, trackOf(9, "kavita relinked"), trackOf(8, "komga added in between"))))
	}

	trackerClient{trackers: limitedTrackers}.delta(t, svc, seed.Cursor, trackedManga(3, trackOf(1, "mal by limited")))

	if !fired {
		t.Fatal("the merge never prepared against a read transaction")
	}
	assertTracking(t, "stored", storedTracking(t, svc), map[int32]string{1: "mal by limited", 8: "komga added in between", 9: "kavita relinked"})
}

func TestKnownTrackers_AlternatingReuploadsSettleWithoutGrowingOrWriting(t *testing.T) {
	limited := trackerClient{trackers: limitedTrackers, fields: fieldsWithNoTracking}
	svc, _ := newTestService(t)
	seedLibrary := library(nil, trackedManga(1, trackOf(9, "kavita by phone"), trackOf(1, "mal by phone"), trackOf(8, "komga by phone")))
	seedLibrary.BackupSources = []*pb.BackupSource{{Name: "A named source", SourceId: 1}}
	seed := sync2(t, svc, "phone", 0, true, seedLibrary)
	edited := limited.delta(t, svc, seed.Cursor, trackedManga(2, trackOf(1, "mal by limited"), trackOf(2, "anilist by limited")))
	settled := storedPayload(t, svc, merge.KindManga, fullMangaKey)
	phoneCursor := seed.Cursor

	for round := range int64(4) {
		limitedEcho := trackedManga(2, trackOf(2, "anilist by limited"), trackOf(1, "mal by limited"))
		limitedEcho.LastModifiedAt = 3000 + round
		limitedEcho.Notes = ""
		limited.delta(t, svc, edited.Cursor, limitedEcho)

		received := sync2(t, svc, "phone", phoneCursor, true, &pb.Backup{})
		fullEcho := proto.Clone(received.Backup).(*pb.Backup)
		fullEcho.BackupManga[0].LastModifiedAt = 4000 + round
		phoneCursor = sync2(t, svc, "phone", received.Cursor, true, fullEcho).Cursor

		if now := storedPayload(t, svc, merge.KindManga, fullMangaKey); !bytes.Equal(now, settled) {
			t.Fatalf("round %d: the stored manga changed from %d to %d bytes", round, len(settled), len(now))
		}
		if seq := currentSeq(t, svc); seq != edited.Cursor {
			t.Fatalf("round %d: store moved from %d to %d, want no write once settled", round, edited.Cursor, seq)
		}
	}
	assertTracking(t, "stored", storedTracking(t, svc), map[int32]string{1: "mal by limited", 2: "anilist by limited", 8: "komga by phone", 9: "kavita by phone"})
}

func TestKnownTrackers_ReuploadingTheKnownTrackersAloneIsNotAChange(t *testing.T) {
	tests := []struct {
		name       string
		client     trackerClient
		wantWrites bool
	}{
		{name: "with the header nothing is written", client: trackerClient{trackers: limitedTrackers}},
		{name: "without it the shorter list is written", wantWrites: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			seed := sync2(t, svc, "phone", 0, true, library(nil, trackedManga(1, trackOf(9, "kavita by phone"), trackOf(1, "mal by phone"))))
			echo := trackedManga(1, trackOf(1, "mal by phone"))
			echo.LastModifiedAt = 3000

			resp := tc.client.delta(t, svc, seed.Cursor, echo)

			if wrote := resp.Cursor != seed.Cursor; wrote != tc.wantWrites {
				t.Errorf("store moved = %v (cursor %d to %d), want %v", wrote, seed.Cursor, resp.Cursor, tc.wantWrites)
			}
		})
	}
}

func TestKnownTrackers_TheSyncHistoryCountsTheSameChanges(t *testing.T) {
	want := domain.SyncChanges{MangaChanged: 1}
	for _, client := range []trackerClient{{}, {trackers: limitedTrackers}} {
		t.Run("trackers "+client.trackers, func(t *testing.T) {
			svc, _ := newTestService(t)
			seed := sync2(t, svc, "phone", 0, true, library(nil, trackedManga(1, trackOf(9, "kavita by phone"))))
			report(t, svc, "phone", "SYNC_SUCCESS", "")

			client.delta(t, svc, seed.Cursor, trackedManga(2, trackOf(1, "mal by limited")))

			if got := finishedSync(t, svc, limitedDevice).Changes; got != want {
				t.Errorf("changes = %+v, want %+v", got, want)
			}
		})
	}
}

func TestKnownTrackers_AnUploadWithoutTrackingKeepsTheStoredTrackingWhateverKnownFieldsSays(t *testing.T) {
	tests := []struct {
		name   string
		client trackerClient
		want   map[int32]string
	}{
		{
			name:   "known fields leave tracking out: the stored tracking is kept whole",
			client: trackerClient{trackers: limitedTrackers, fields: fieldsWithNoTracking},
			want:   map[int32]string{1: "mal by phone", 9: "kavita by phone"},
		},
		{
			name:   "known fields list tracking: the stored tracking is kept whole",
			client: trackerClient{trackers: limitedTrackers, fields: fieldsWithTracking},
			want:   map[int32]string{1: "mal by phone", 9: "kavita by phone"},
		},
		{
			name:   "no known fields: the stored tracking is kept whole",
			client: trackerClient{trackers: limitedTrackers},
			want:   map[int32]string{1: "mal by phone", 9: "kavita by phone"},
		},
		{
			name:   "known fields for another kind only: the stored tracking is kept whole",
			client: trackerClient{trackers: limitedTrackers, fields: "history=1,2"},
			want:   map[int32]string{1: "mal by phone", 9: "kavita by phone"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			seed := sync2(t, svc, "phone", 0, true, library(nil, trackedManga(1, trackOf(1, "mal by phone"), trackOf(9, "kavita by phone"))))

			tc.client.delta(t, svc, seed.Cursor, trackedManga(2))

			assertTracking(t, "stored", storedTracking(t, svc), tc.want)
		})
	}
}

func TestKnownTrackers_ResendingAnUploadThatRepeatsATrackerWritesNothing(t *testing.T) {
	limited := trackerClient{trackers: limitedTrackers}
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, library(nil, trackedManga(1, trackOf(9, "kavita by phone"))))
	upload := func(modified int64) *pb.BackupManga {
		manga := trackedManga(2, trackOf(1, "first"), trackOf(2, "anilist"), trackOf(1, "second"))
		manga.LastModifiedAt = modified
		return manga
	}
	first := limited.delta(t, svc, seed.Cursor, upload(2000))

	second := limited.delta(t, svc, first.Cursor, upload(3000))

	if second.Cursor != first.Cursor {
		t.Errorf("the same upload moved the store from %d to %d, want no write", first.Cursor, second.Cursor)
	}
}

func TestKnownTrackers_ReuploadingTheStoredTrackersInAnotherOrderWritesNothing(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, library(nil, trackedManga(1, trackOf(1, "mal"), trackOf(2, "anilist"))))
	reordered := trackedManga(1, trackOf(2, "anilist"), trackOf(1, "mal"))
	reordered.LastModifiedAt = 3000

	resp := trackerClient{trackers: limitedTrackers}.delta(t, svc, seed.Cursor, reordered)

	if resp.Cursor != seed.Cursor {
		t.Errorf("the reordered list moved the store from %d to %d, want no write", seed.Cursor, resp.Cursor)
	}
}
