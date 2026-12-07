package sync

import (
	"bytes"
	"context"
	"slices"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/proto"
)

const (
	mangaWithBothLists    = "manga=1-9,13,14,16-18,100,101,103-106,109-112"
	mangaWithoutEither    = "manga=1-9,13,14,16,100,101,103-106,109-112"
	mangaWithCategories   = "manga=1-9,13,14,16,17,100,101,103-106,109-112"
	mangaWithTrackingOnly = "manga=1-9,13,14,16,18,100,101,103-106,109-112"
)

var twoCategories = []*pb.BackupCategory{{Name: "Reading", Order: 0, Uid: 1, Version: 1}, {Name: "Done", Order: 1, Uid: 2, Version: 1}}

func listedManga(version int64, categories []int64, tracking ...*pb.BackupTracking) *pb.BackupManga {
	manga := trackedManga(version, tracking...)
	manga.Title = "title at version " + string(rune('0'+version))
	manga.Categories = categories
	return manga
}

func seedListedManga(t *testing.T, svc *service) *MergeResponse {
	t.Helper()
	return sync2(t, svc, "phone", 0, true, library(twoCategories, listedManga(1, []int64{0}, trackOf(1, "mal by phone"), trackOf(9, "kavita by phone"))))
}

type storedLists struct {
	title      string
	categories []string
	tracking   map[int32]string
}

func storedListsOf(t *testing.T, svc *service) storedLists {
	t.Helper()
	item := storedItem(t, svc, merge.KindManga, fullMangaKey)
	if item == nil {
		t.Fatal("no stored manga")
	}
	manga := &pb.BackupManga{}
	if err := proto.Unmarshal(item.Payload, manga); err != nil {
		t.Fatal(err)
	}
	categories := slices.Clone(item.Refs)
	slices.Sort(categories)
	return storedLists{title: manga.Title, categories: categories, tracking: trackingTitles(manga.Tracking)}
}

func assertLists(t *testing.T, got storedLists, wantCategories []string, wantTracking map[int32]string) {
	t.Helper()
	if !slices.Equal(got.categories, wantCategories) {
		t.Errorf("categories = %v, want %v", got.categories, wantCategories)
	}
	if len(got.tracking) != len(wantTracking) {
		t.Errorf("tracking = %v, want %v", got.tracking, wantTracking)
	}
	for id, title := range wantTracking {
		if got.tracking[id] != title {
			t.Errorf("tracker %d = %q, want %q", id, got.tracking[id], title)
		}
	}
}

var (
	seededCategories = []string{"uid:1"}
	seededTracking   = map[int32]string{1: "mal by phone", 9: "kavita by phone"}
)

func TestUnstatedLists_OnlyAClientThatClaimsAListCanEmptyIt(t *testing.T) {
	tests := []struct {
		name           string
		fields         string
		categories     []int64
		tracking       []*pb.BackupTracking
		wantCategories []string
		wantTracking   map[int32]string
	}{
		{name: "no header and neither list uploaded keeps both", wantCategories: seededCategories, wantTracking: seededTracking},
		{name: "a header for another kind only keeps both", fields: "history=1,2", wantCategories: seededCategories, wantTracking: seededTracking},
		{name: "a header naming manga without either list keeps both", fields: mangaWithoutEither, wantCategories: seededCategories, wantTracking: seededTracking},
		{name: "a header listing both and neither uploaded clears both", fields: mangaWithBothLists, wantCategories: nil, wantTracking: map[int32]string{}},
		{name: "a header listing categories only clears the categories", fields: mangaWithCategories, wantCategories: nil, wantTracking: seededTracking},
		{name: "a header listing tracking only clears the tracking", fields: mangaWithTrackingOnly, wantCategories: seededCategories, wantTracking: map[int32]string{}},
		{
			name:       "no header and other lists uploaded replaces both",
			categories: []int64{1}, tracking: []*pb.BackupTracking{trackOf(2, "anilist by tablet")},
			wantCategories: []string{"uid:2"}, wantTracking: map[int32]string{2: "anilist by tablet"},
		},
		{
			name:       "no header and only categories uploaded replaces them and keeps the tracking",
			categories: []int64{1}, wantCategories: []string{"uid:2"}, wantTracking: seededTracking,
		},
		{
			name:     "no header and only tracking uploaded replaces it and keeps the categories",
			tracking: []*pb.BackupTracking{trackOf(2, "anilist by tablet")}, wantCategories: seededCategories, wantTracking: map[int32]string{2: "anilist by tablet"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			seed := seedListedManga(t, svc)
			req := MergeRequest{Device: device("tablet"), Cursor: seed.Cursor, Backup: library(twoCategories, listedManga(2, tc.categories, tc.tracking...))}
			if tc.fields != "" {
				req.KnownFields = knownFields(t, tc.fields)
			}

			mergeAs(t, svc, req)

			got := storedListsOf(t, svc)
			if got.title != "title at version 2" {
				t.Errorf("title = %q, want the upload's", got.title)
			}
			assertLists(t, got, tc.wantCategories, tc.wantTracking)
		})
	}
}

func TestUnstatedLists_AreKeptInEverySyncMode(t *testing.T) {
	onePart := Part{Index: 0, Count: 1}
	tests := []struct {
		name   string
		upload func(cursor int64) MergeRequest
	}{
		{name: "delta", upload: func(cursor int64) MergeRequest { return MergeRequest{Cursor: cursor} }},
		{name: "full", upload: func(cursor int64) MergeRequest { return MergeRequest{Cursor: cursor, Full: true} }},
		{name: "parts", upload: func(cursor int64) MergeRequest {
			return MergeRequest{Cursor: cursor, Full: true, Part: &onePart}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			seed := seedListedManga(t, svc)

			req := tc.upload(seed.Cursor)
			req.Device, req.Backup = device("tablet"), library(twoCategories, listedManga(2, nil))
			mergeAs(t, svc, req)

			assertLists(t, storedListsOf(t, svc), seededCategories, seededTracking)
			received := urls(sync2(t, svc, "laptop", 0, true, &pb.Backup{}).Backup)["/m"]
			if received == nil || received.Title != "title at version 2" || !slices.Equal(received.Categories, []int64{0}) || len(received.Tracking) != 2 {
				t.Errorf("a new device received %v, want the new title with one category and two trackers", received)
			}
		})
	}
}

func TestUnstatedLists_AV1UploadWithoutThemKeepsTheStoredOnes(t *testing.T) {
	svc, _ := newTestService(t)
	seedListedManga(t, svc)
	v1 := mustEncode(t, library(twoCategories, listedManga(2, nil)))

	if _, err := svc.PutContent(context.Background(), "key1", domain.DeviceInfo{Name: "Old phone"}, "", v1); err != nil {
		t.Fatal(err)
	}

	got := storedListsOf(t, svc)
	if got.title != "title at version 2" {
		t.Fatalf("title = %q, want the v1 upload imported", got.title)
	}
	assertLists(t, got, seededCategories, seededTracking)
}

func TestUnstatedLists_AV1UploadWithOtherListsReplacesThem(t *testing.T) {
	svc, _ := newTestService(t)
	seedListedManga(t, svc)
	v1 := mustEncode(t, library(twoCategories, listedManga(2, []int64{1}, trackOf(2, "anilist by old phone"))))

	if _, err := svc.PutContent(context.Background(), "key1", domain.DeviceInfo{Name: "Old phone"}, "", v1); err != nil {
		t.Fatal(err)
	}

	assertLists(t, storedListsOf(t, svc), []string{"uid:2"}, map[int32]string{2: "anilist by old phone"})
}

func TestUnstatedLists_ARestoredBackupIsStoredAsItIs(t *testing.T) {
	svc, _ := newTestService(t)
	seedListedManga(t, svc)
	ctx := context.Background()
	err := svc.store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
		if err := tx.Clear(ctx); err != nil {
			return err
		}
		items, err := splitBackup(library(twoCategories, listedManga(2, nil)))
		if err != nil {
			return err
		}
		res, err := svc.mergeBackup(ctx, tx, items, deviceRestore, nil)
		if err != nil {
			return err
		}
		_, _, err = tx.Apply(ctx, res, deviceRestore)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	assertLists(t, storedListsOf(t, svc), nil, map[int32]string{})
}

func TestUnstatedLists_ANewMangaAndADeletedOneTakeTheUploadAsItIs(t *testing.T) {
	svc, _ := newTestService(t)
	seed := seedListedManga(t, svc)
	if _, err := svc.DeleteItems(context.Background(), "key1", device("phone"), []merge.Tombstone{{Kind: merge.KindManga, Key: fullMangaKey}}); err != nil {
		t.Fatal(err)
	}

	sync2(t, svc, "tablet", seed.Cursor, false, library(twoCategories, listedManga(2, nil)))

	if storedItem(t, svc, merge.KindManga, fullMangaKey).Deleted {
		t.Fatal("the newer upload did not replace the tombstone")
	}
	assertLists(t, storedListsOf(t, svc), nil, map[int32]string{})
}

func TestUnstatedLists_AMergeRecomputedAfterAnotherWriteKeepsTheNewerStoredLists(t *testing.T) {
	svc, _ := newTestService(t)
	plain := svc.store
	seed := seedListedManga(t, svc)
	rec := recordStore(svc)
	fired := false
	rec.afterRead = func(calls []string) {
		if fired || !slices.Contains(calls, "Categories") {
			return
		}
		fired = true
		writeThroughPlainStore(t, svc, plain, "phone", library(twoCategories, listedManga(2, []int64{1}, trackOf(8, "komga added in between"))))
	}

	sync2(t, svc, "tablet", seed.Cursor, false, library(twoCategories, listedManga(3, nil)))

	if !fired {
		t.Fatal("the merge never prepared against a read transaction")
	}
	got := storedListsOf(t, svc)
	if got.title != "title at version 3" {
		t.Errorf("title = %q, want the tablet's", got.title)
	}
	assertLists(t, got, []string{"uid:2"}, map[int32]string{8: "komga added in between"})
}

func TestUnstatedLists_HeaderlessClientsSettleWithoutFlipFlopping(t *testing.T) {
	svc, _ := newTestService(t)
	seedLibrary := library(twoCategories, listedManga(1, []int64{0}, trackOf(1, "mal by phone"), trackOf(9, "kavita by phone")))
	seedLibrary.BackupSources = []*pb.BackupSource{{Name: "A named source", SourceId: 1}}
	seed := sync2(t, svc, "phone", 0, true, seedLibrary)
	settled := storedItem(t, svc, merge.KindManga, fullMangaKey)

	for round := range int64(4) {
		listsOff := listedManga(1, nil)
		listsOff.LastModifiedAt = 3000 + round
		sync2(t, svc, "tablet", seed.Cursor, false, library(twoCategories, listsOff))

		received := sync2(t, svc, "phone", 0, true, &pb.Backup{})
		echo := proto.Clone(received.Backup).(*pb.Backup)
		echo.BackupManga[0].LastModifiedAt = 4000 + round
		sync2(t, svc, "phone", received.Cursor, true, echo)

		now := storedItem(t, svc, merge.KindManga, fullMangaKey)
		if !bytes.Equal(now.Payload, settled.Payload) || !slices.Equal(now.Refs, settled.Refs) {
			t.Fatalf("round %d: the stored manga changed", round)
		}
		if seq := currentSeq(t, svc); seq != seed.Cursor {
			t.Fatalf("round %d: store moved from %d to %d, want no write", round, seed.Cursor, seq)
		}
	}
	assertLists(t, storedListsOf(t, svc), seededCategories, seededTracking)
}

func TestUnstatedLists_AKeptListIsNotCountedAsACategoryChange(t *testing.T) {
	svc, _ := newTestService(t)
	seed := seedListedManga(t, svc)
	report(t, svc, "phone", "SYNC_SUCCESS", "")

	sync2(t, svc, "tablet", seed.Cursor, false, library(twoCategories, listedManga(2, nil)))

	if got, want := finishedSync(t, svc, "tablet").Changes, (domain.SyncChanges{MangaChanged: 1}); got != want {
		t.Errorf("changes = %+v, want %+v", got, want)
	}
}

func TestUnstatedLists_TheKnownTrackersHeaderStillUnlinksWithoutKnownFields(t *testing.T) {
	svc, _ := newTestService(t)
	seed := seedListedManga(t, svc)

	mergeAs(t, svc, MergeRequest{
		Device: device("tablet"), Cursor: seed.Cursor, KnownTrackers: knownTrackers(t, limitedTrackers),
		Backup: library(twoCategories, listedManga(2, nil)),
	})

	assertLists(t, storedListsOf(t, svc), seededCategories, map[int32]string{9: "kavita by phone"})
}
