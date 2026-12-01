package sync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
)

const (
	partTestManga    = 24
	partTestChapters = 3
)

func libraryManga(i int, favorite bool) *pb.BackupManga {
	url := fmt.Sprintf("/m%02d", i)
	var chapters []*pb.BackupChapter
	for c := 0; c < partTestChapters; c++ {
		chapters = append(chapters, chapterOf(fmt.Sprintf("%s/c%d", url, c), 1, false))
	}
	m := mangaOf(1, url, 1, favorite, chapters...)
	m.History = []*pb.BackupHistory{{Url: url + "/c0", LastRead: 1000}}
	return m
}

func partLibrary() *pb.Backup {
	lib := &pb.Backup{
		BackupCategories: []*pb.BackupCategory{{Name: "Reading", Order: 0, Uid: 1, Version: 1}},
		BackupPreferences: []*pb.BackupPreference{
			{Key: "a", Value: &pb.PreferenceValue{Type: "string", Value: []byte("1")}},
			{Key: "b", Value: &pb.PreferenceValue{Type: "string", Value: []byte("2")}},
		},
	}
	for i := 0; i < partTestManga; i++ {
		lib.BackupManga = append(lib.BackupManga, libraryManga(i, true))
	}
	return lib
}

func mangaKeyOf(m *pb.BackupManga) string { return backup.MangaKey(m.Source, m.Url) }

func partOf(m *pb.BackupManga, count int) Part {
	for index := 0; index < count; index++ {
		if part := (Part{Index: index, Count: count}); part.contains(mangaKeyOf(m)) {
			return part
		}
	}
	panic("no part contains the manga")
}

func bodyForPart(lib *pb.Backup, part Part) *pb.Backup {
	body := &pb.Backup{BackupCategories: lib.BackupCategories}
	for _, m := range lib.BackupManga {
		if part.contains(mangaKeyOf(m)) {
			body.BackupManga = append(body.BackupManga, m)
		}
	}
	if part.Index == 0 {
		body.BackupPreferences = lib.BackupPreferences
		body.BackupSources = lib.BackupSources
	}
	return body
}

func withoutManga(lib *pb.Backup, drop ...*pb.BackupManga) *pb.Backup {
	out := &pb.Backup{BackupCategories: lib.BackupCategories, BackupPreferences: lib.BackupPreferences}
	for _, m := range lib.BackupManga {
		if !slices.Contains(drop, m) {
			out.BackupManga = append(out.BackupManga, m)
		}
	}
	return out
}

func syncPartErr(svc *service, device string, cursor int64, part Part, b *pb.Backup) (*MergeResponse, error) {
	return svc.Merge(context.Background(), MergeRequest{
		APIKey: "key1", Device: domain.DeviceInfo{ID: device, Name: device}, Cursor: cursor, Full: true, Part: &part, Backup: b,
	})
}

func syncPart(t *testing.T, svc *service, device string, cursor int64, part Part, b *pb.Backup) *MergeResponse {
	t.Helper()
	resp, err := syncPartErr(svc, device, cursor, part, b)
	if err != nil {
		t.Fatalf("%s merge of part %s: %v", device, part, err)
	}
	return resp
}

func syncParts(t *testing.T, svc *service, device string, cursor int64, count int, lib *pb.Backup) []*MergeResponse {
	t.Helper()
	var out []*MergeResponse
	for index := 0; index < count; index++ {
		part := Part{Index: index, Count: count}
		out = append(out, syncPart(t, svc, device, cursor, part, bodyForPart(lib, part)))
	}
	return out
}

func smallestCursor(runs []*MergeResponse) int64 {
	smallest := runs[0].Cursor
	for _, resp := range runs {
		smallest = min(smallest, resp.Cursor)
	}
	return smallest
}

func seededByParts(t *testing.T, lib *pb.Backup, count int) (*service, int64) {
	t.Helper()
	svc, _ := newTestService(t)
	return svc, smallestCursor(syncParts(t, svc, "A", 0, count, lib))
}

func returnedUrls(b *pb.Backup) []string {
	var out []string
	for _, m := range b.BackupManga {
		out = append(out, m.Url)
	}
	slices.Sort(out)
	return out
}

func deletionKeys(b *pb.Backup) []string {
	var out []string
	for _, d := range b.Deletions {
		out = append(out, d.Kind+" "+d.Key)
	}
	slices.Sort(out)
	return out
}

func TestPartMerge_AnInSyncClientReceivesNothingBeyondTheCategories(t *testing.T) {
	for _, count := range []int{1, 4} {
		t.Run(fmt.Sprintf("%d parts", count), func(t *testing.T) {
			lib := partLibrary()
			svc, cursor := seededByParts(t, lib, count)

			answers := syncParts(t, svc, "A", cursor, count, lib)

			for index, resp := range answers {
				if got := returnedUrls(resp.Backup); len(got) != 0 {
					t.Errorf("part %d returned manga %v, want none", index, got)
				}
				if got := deletionKeys(resp.Backup); len(got) != 0 {
					t.Errorf("part %d returned deletions %v, want none", index, got)
				}
				if resp.Changed {
					t.Errorf("part %d Changed = true, want false", index)
				}
				if len(resp.Backup.BackupCategories) != 1 {
					t.Errorf("part %d categories = %d, want the one live category", index, len(resp.Backup.BackupCategories))
				}
				if want := currentSeq(t, svc); resp.Cursor != want {
					t.Errorf("part %d cursor = %d, want %d", index, resp.Cursor, want)
				}
			}
		})
	}
}

func TestPartMerge_EchoesThePartOnlyWhenAnsweringInPartMode(t *testing.T) {
	svc, _ := newTestService(t)
	part := Part{Index: 1, Count: 3}

	inPart := syncPart(t, svc, "A", 0, part, bodyForPart(partLibrary(), part))
	plain := sync2(t, svc, "A", 0, true, &pb.Backup{})

	if inPart.Part == nil || *inPart.Part != part {
		t.Errorf("part answer echoes %v, want %v", inPart.Part, part)
	}
	if plain.Part != nil {
		t.Errorf("answer without a part echoes %v, want nil", plain.Part)
	}
}

func TestPartMerge_AFavouriteTheBodyLacksComesBackWithItsChaptersAndHistoryFromItsPartOnly(t *testing.T) {
	const count = 4
	lib := partLibrary()
	svc, cursor := seededByParts(t, lib, count)
	missing := lib.BackupManga[0]
	home := partOf(missing, count)

	answers := syncParts(t, svc, "B", cursor, count, withoutManga(lib, missing))

	for index, resp := range answers {
		if index != home.Index {
			if got := returnedUrls(resp.Backup); len(got) != 0 {
				t.Errorf("part %d returned %v, want nothing", index, got)
			}
			if resp.Changed {
				t.Errorf("part %d Changed = true, want false", index)
			}
			continue
		}
		got := urls(resp.Backup)[missing.Url]
		if len(resp.Backup.BackupManga) != 1 || got == nil || len(got.Chapters) != partTestChapters || len(got.History) != 1 {
			t.Fatalf("part %d returned %v, want only %s with %d chapters and 1 history entry", index, returnedUrls(resp.Backup), missing.Url, partTestChapters)
		}
		if !resp.Changed {
			t.Errorf("part %d Changed = false, want true", index)
		}
	}
}

func storedMangaSeq(t *testing.T, svc *service, m *pb.BackupManga) int64 {
	t.Helper()
	var seq int64
	err := svc.store.ReadTx(context.Background(), "key1", func(tx domain.SyncStoreReader) error {
		found, err := tx.GetItems(context.Background(), merge.KindManga, []string{mangaKeyOf(m)})
		if it := found[mangaKeyOf(m)]; it != nil {
			seq = it.Seq
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return seq
}

func TestPartMerge_ANonFavouriteTheBodyLacksComesBackOnlyWhenNewerThanTheCursor(t *testing.T) {
	const count = 2
	lib := partLibrary()
	quiet := libraryManga(partTestManga, false)
	lib.BackupManga = append(lib.BackupManga, quiet)
	home := partOf(quiet, count)
	body := withoutManga(lib, quiet)

	tests := []struct {
		name   string
		cursor func(seeded, mangaSeq int64) int64
		touch  bool
		want   bool
	}{
		{name: "cursor at the current seq", cursor: func(seeded, _ int64) int64 { return seeded }, want: false},
		{name: "cursor at the manga's seq", cursor: func(_, mangaSeq int64) int64 { return mangaSeq }, want: false},
		{name: "cursor zero", cursor: func(int64, int64) int64 { return 0 }, want: true},
		{name: "cursor one before the manga's seq", cursor: func(_, mangaSeq int64) int64 { return mangaSeq - 1 }, want: true},
		{name: "a chapter changed after the cursor", cursor: func(seeded, _ int64) int64 { return seeded }, touch: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := seededByParts(t, lib, count)
			seeded := currentSeq(t, svc)
			mangaSeq := storedMangaSeq(t, svc, quiet)
			if tt.touch {
				changed := libraryManga(partTestManga, false)
				changed.Chapters[1] = chapterOf(changed.Chapters[1].Url, 2, true)
				syncPart(t, svc, "C", seeded, home, &pb.Backup{BackupManga: []*pb.BackupManga{changed}})
			}

			resp := syncPart(t, svc, "B", tt.cursor(seeded, mangaSeq), home, bodyForPart(body, home))

			got := urls(resp.Backup)[quiet.Url]
			if returned := got != nil; returned != tt.want {
				t.Fatalf("returned %v, want returned = %v", returnedUrls(resp.Backup), tt.want)
			}
			if tt.want && len(got.Chapters) != partTestChapters {
				t.Errorf("returned %d chapters, want the complete %d", len(got.Chapters), partTestChapters)
			}
		})
	}
}

func TestPartMerge_ATombstonedMangaTheBodyLacksIsNotListed(t *testing.T) {
	const count = 2
	lib := partLibrary()
	gone := lib.BackupManga[0]
	svc, _ := seededByParts(t, lib, count)
	if _, err := svc.DeleteItems(context.Background(), "key1", domain.DeviceInfo{ID: "C"}, []merge.Tombstone{{Kind: merge.KindManga, Key: mangaKeyOf(gone)}}); err != nil {
		t.Fatal(err)
	}

	resp := syncPart(t, svc, "B", 0, partOf(gone, count), bodyForPart(withoutManga(lib, gone), partOf(gone, count)))

	if urls(resp.Backup)[gone.Url] != nil || len(resp.Backup.Deletions) != 0 {
		t.Errorf("answer = manga %v deletions %v, want the tombstoned manga unlisted", returnedUrls(resp.Backup), deletionKeys(resp.Backup))
	}
}

func TestPartMerge_ABodyMangaMissingAServerChapterComesBackComplete(t *testing.T) {
	const count = 4
	lib := partLibrary()
	svc, cursor := seededByParts(t, lib, count)
	short := libraryManga(0, true)
	short.Chapters = short.Chapters[:1]
	home := partOf(short, count)
	body := bodyForPart(lib, home)
	for i, m := range body.BackupManga {
		if m.Url == short.Url {
			body.BackupManga[i] = short
		}
	}

	resp := syncPart(t, svc, "B", cursor, home, body)

	got := urls(resp.Backup)[short.Url]
	if len(resp.Backup.BackupManga) != 1 || got == nil || len(got.Chapters) != partTestChapters {
		t.Fatalf("returned %v, want only %s with its %d chapters", returnedUrls(resp.Backup), short.Url, partTestChapters)
	}
	if !resp.Changed {
		t.Error("Changed = false, want true")
	}
}

func TestPartMerge_TheHigherVersionWins(t *testing.T) {
	const count = 2
	lib := partLibrary()
	server := libraryManga(0, true)
	server.Version, server.Title = 2, "server"
	lib.BackupManga[0] = server
	home := partOf(server, count)

	tests := []struct {
		name         string
		clientVer    int64
		wantReturned bool
	}{
		{name: "server version higher", clientVer: 1, wantReturned: true},
		{name: "client version higher", clientVer: 3, wantReturned: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, cursor := seededByParts(t, lib, count)
			seqBefore := readRenderedState(t, svc).seq
			client := libraryManga(0, true)
			client.Version, client.Title = tt.clientVer, "client"
			body := bodyForPart(lib, home)
			for i, m := range body.BackupManga {
				if m.Url == client.Url {
					body.BackupManga[i] = client
				}
			}

			resp := syncPart(t, svc, "B", cursor, home, body)

			got := urls(resp.Backup)[client.Url]
			if (got != nil) != tt.wantReturned {
				t.Fatalf("returned %v, want returned = %v", returnedUrls(resp.Backup), tt.wantReturned)
			}
			if tt.wantReturned && got.Title != "server" {
				t.Errorf("returned title = %q, want the server copy", got.Title)
			}
			if moved := readRenderedState(t, svc).seq != seqBefore; moved == tt.wantReturned {
				t.Errorf("seq moved = %v, want %v", moved, !tt.wantReturned)
			}
		})
	}
}

func TestPartMerge_ATombstoneBeatingUploadedItemsIsListedInDeletions(t *testing.T) {
	const count = 4
	lib := partLibrary()
	svc, cursor := seededByParts(t, lib, count)
	deadManga, deadChapterManga := lib.BackupManga[0], lib.BackupManga[1]
	deadChapterKey := backup.ChapterKey(mangaKeyOf(deadChapterManga), deadChapterManga.Chapters[0].Url)
	_, err := svc.DeleteItems(context.Background(), "key1", domain.DeviceInfo{ID: "C"}, []merge.Tombstone{
		{Kind: merge.KindManga, Key: mangaKeyOf(deadManga)},
		{Kind: merge.KindChapter, Key: deadChapterKey},
	})
	if err != nil {
		t.Fatal(err)
	}
	afterDelete := readRenderedState(t, svc).seq

	var deletions []string
	for _, resp := range syncParts(t, svc, "B", cursor, count, lib) {
		deletions = append(deletions, deletionKeys(resp.Backup)...)
	}

	slices.Sort(deletions)
	want := []string{"chapter " + deadChapterKey, "manga " + mangaKeyOf(deadManga)}
	if !slices.Equal(deletions, want) {
		t.Errorf("deletions = %q, want %q", deletions, want)
	}
	if got := readRenderedState(t, svc).seq; got != afterDelete {
		t.Errorf("seq = %d, want %d: a losing upload must not write", got, afterDelete)
	}
}

func TestPartMerge_SettingsTheBodyLacksComeBackInPartZeroOnly(t *testing.T) {
	const count = 2
	lib := partLibrary()
	svc, cursor := seededByParts(t, lib, count)

	var returnedPrefs [count][]string
	for index := 0; index < count; index++ {
		part := Part{Index: index, Count: count}
		body := bodyForPart(lib, part)
		body.BackupPreferences = nil
		if index == 0 {
			body.BackupPreferences = lib.BackupPreferences[:1]
		}
		resp := syncPart(t, svc, "B", cursor, part, body)
		for _, p := range resp.Backup.BackupPreferences {
			returnedPrefs[index] = append(returnedPrefs[index], p.Key)
		}
		if wantChanged := index == 0; resp.Changed != wantChanged {
			t.Errorf("part %d Changed = %v, want %v", index, resp.Changed, wantChanged)
		}
	}

	if !slices.Equal(returnedPrefs[0], []string{"b"}) {
		t.Errorf("part 0 returned preferences %v, want only the one the body lacked", returnedPrefs[0])
	}
	if len(returnedPrefs[1]) != 0 {
		t.Errorf("part 1 returned preferences %v, want none", returnedPrefs[1])
	}
}

func currentSeq(t *testing.T, svc *service) int64 {
	t.Helper()
	return readRenderedState(t, svc).seq
}

func TestPartMerge_AnotherDevicesSettingTombstoneNewerThanTheCursorIsListedInPartZero(t *testing.T) {
	const count = 2
	tests := []struct {
		name   string
		device string
		after  bool
		want   bool
	}{
		{name: "deleted by another device after the cursor", device: "B", want: true},
		{name: "deleted by the requesting device", device: "C", want: false},
		{name: "deleted before the cursor", device: "B", after: true, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lib := partLibrary()
			svc, _ := seededByParts(t, lib, count)
			cursor := currentSeq(t, svc)
			tombstone := []merge.Tombstone{{Kind: merge.KindAppPref, Key: "a"}}
			if _, err := svc.DeleteItems(context.Background(), "key1", domain.DeviceInfo{ID: "C"}, tombstone); err != nil {
				t.Fatal(err)
			}
			if tt.after {
				cursor = currentSeq(t, svc)
			}

			var deletions [count][]string
			for index := 0; index < count; index++ {
				part := Part{Index: index, Count: count}
				resp := syncPart(t, svc, tt.device, cursor, part, bodyForPart(lib, part))
				deletions[index] = deletionKeys(resp.Backup)
				if wantChanged := tt.want && index == 0; resp.Changed != wantChanged {
					t.Errorf("part %d Changed = %v, want %v", index, resp.Changed, wantChanged)
				}
			}

			var want []string
			if tt.want {
				want = []string{"app_pref a"}
			}
			if !slices.Equal(deletions[0], want) || len(deletions[1]) != 0 {
				t.Errorf("deletions = %q, want %q in part 0 and none in part 1", deletions, want)
			}
		})
	}
}

func TestPartMerge_AMangaOutsideTheDeclaredPartIsRejectedAndNothingIsWritten(t *testing.T) {
	const count = 4
	lib := partLibrary()
	svc, cursor := seededByParts(t, lib, count)
	stranger := libraryManga(partTestManga+1, true)
	declared := Part{Index: (partOf(stranger, count).Index + 1) % count, Count: count}
	body := bodyForPart(lib, declared)
	body.BackupManga = append(body.BackupManga, stranger)
	before := readRenderedState(t, svc).seq

	_, err := syncPartErr(svc, "B", cursor, declared, body)

	if !errors.Is(err, ErrBadPayload) || !errors.Is(err, ErrMangaOutsidePart) {
		t.Fatalf("error = %v, want ErrBadPayload and ErrMangaOutsidePart", err)
	}
	if got := readRenderedState(t, svc).seq; got != before {
		t.Errorf("seq = %d, want %d: nothing may be written", got, before)
	}
}

func TestPartMerge_ARunOfPartsMovesTheWholeLibraryBetweenDevicesExactlyOnce(t *testing.T) {
	const count = 4
	lib := partLibrary()
	svc, _ := seededByParts(t, lib, count)

	answers := syncParts(t, svc, "B", 0, count, &pb.Backup{})

	returned := map[string]int{}
	for index, resp := range answers {
		for _, m := range resp.Backup.BackupManga {
			returned[m.Url]++
			if !(Part{Index: index, Count: count}).contains(mangaKeyOf(m)) {
				t.Errorf("part %d returned %s from another part", index, m.Url)
			}
			if len(m.Chapters) != partTestChapters || len(m.History) != 1 {
				t.Errorf("%s came back with %d chapters and %d history entries", m.Url, len(m.Chapters), len(m.History))
			}
		}
		if got := len(resp.Backup.BackupPreferences); (index == 0) != (got == len(lib.BackupPreferences)) || (index != 0 && got != 0) {
			t.Errorf("part %d returned %d preferences", index, got)
		}
		if !resp.Changed {
			t.Errorf("part %d Changed = false, want true", index)
		}
	}
	if len(returned) != partTestManga {
		t.Errorf("returned %d distinct manga, want %d", len(returned), partTestManga)
	}
	for url, n := range returned {
		if n != 1 {
			t.Errorf("%s returned %d times, want once", url, n)
		}
	}
}

func TestPartMerge_AClientAheadOfTheServerIsAskedForAFullSync(t *testing.T) {
	const count = 2
	lib := partLibrary()
	quiet := libraryManga(partTestManga, false)
	lib.BackupManga = append(lib.BackupManga, quiet)
	svc, _ := seededByParts(t, lib, count)
	home := partOf(quiet, count)

	resp := syncPart(t, svc, "B", currentSeq(t, svc)+100, home, bodyForPart(withoutManga(lib, quiet), home))

	if !resp.FullRequested || urls(resp.Backup)[quiet.Url] == nil {
		t.Errorf("FullRequested = %v, returned %v, want a full request and the non-favourite listed as for cursor 0", resp.FullRequested, returnedUrls(resp.Backup))
	}
}

func TestPartMerge_ARequestWithoutAPartStillAnswersWithTheCompleteLibrary(t *testing.T) {
	const count = 4
	lib := partLibrary()
	svc, _ := seededByParts(t, lib, count)

	resp := sync2(t, svc, "B", 0, true, &pb.Backup{})

	if len(resp.Backup.BackupManga) != partTestManga || resp.Part != nil {
		t.Errorf("answer = %d manga, part %v, want the complete library of %d and no part", len(resp.Backup.BackupManga), resp.Part, partTestManga)
	}
}

func TestPartMerge_LogsThePartOnlyForAPartRequest(t *testing.T) {
	svc, _ := newTestService(t)
	logs := captureLogs(svc)
	part := Part{Index: 2, Count: 5}

	syncPart(t, svc, "A", 0, part, bodyForPart(partLibrary(), part))
	sync2(t, svc, "A", 0, true, &pb.Backup{})

	entries := logs.entries(t)
	if len(entries) != 2 {
		t.Fatalf("log entries = %d, want 2: %s", len(entries), logs.raw())
	}
	if entries[0]["part"] != float64(2) || entries[0]["parts"] != float64(5) {
		t.Errorf("part request entry part/parts = %v/%v, want 2/5", entries[0]["part"], entries[0]["parts"])
	}
	for _, field := range []string{"part", "parts"} {
		if _, present := entries[1][field]; present {
			t.Errorf("%s = %v on a request without a part", field, entries[1][field])
		}
	}
}

func TestPartMerge_LogsThePartOnARejectedPartRequest(t *testing.T) {
	svc, _ := newTestService(t)
	logs := captureLogs(svc)
	lib := partLibrary()
	declared := Part{Index: (partOf(lib.BackupManga[0], 4).Index + 1) % 4, Count: 4}

	_, err := syncPartErr(svc, "A", 0, declared, &pb.Backup{BackupManga: lib.BackupManga[:1]})

	if !errors.Is(err, ErrMangaOutsidePart) {
		t.Fatalf("merge err = %v, want ErrMangaOutsidePart", err)
	}
	if strings.Contains(logs.raw(), lib.BackupManga[0].Url) {
		t.Errorf("log line contains the manga url: %s", logs.raw())
	}
	entries := logs.entries(t)
	if len(entries) != 1 || entries[0]["message"] != "merge failed" || entries[0]["part"] != float64(declared.Index) || entries[0]["parts"] != float64(4) {
		t.Errorf("entries = %v, want one merge failed carrying part %d of 4", entries, declared.Index)
	}
}

func TestSuggestedParts(t *testing.T) {
	tests := []struct {
		name     string
		chapters int
		want     int
	}{
		{name: "a key without data", chapters: 0, want: 1},
		{name: "a small library", chapters: partTestChapters, want: 1},
		{name: "one chapter past a part", chapters: chaptersPerPart + 1, want: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			if tt.chapters > 0 {
				syncPart(t, svc, "A", 0, Part{Index: 0, Count: 1}, benchBackup(1, tt.chapters))
			}

			got, err := svc.SuggestedParts(context.Background(), "key1")

			if err != nil || got != tt.want {
				t.Errorf("SuggestedParts = %d, %v, want %d", got, err, tt.want)
			}
		})
	}
}

func TestPartMerge_TheSmallestCursorOfARunCatchesUpWithAnAnsweredPartChangedMidRun(t *testing.T) {
	const count = 4
	lib := partLibrary()
	svc, before := seededByParts(t, lib, count)
	firstPart := Part{Index: 0, Count: count}
	touched := -1
	for i, m := range lib.BackupManga {
		if firstPart.contains(mangaKeyOf(m)) {
			touched = i
			break
		}
	}

	var runs []*MergeResponse
	for index := 0; index < count; index++ {
		part := Part{Index: index, Count: count}
		runs = append(runs, syncPart(t, svc, "B", before, part, bodyForPart(lib, part)))
		if index == 0 {
			changed := libraryManga(touched, true)
			changed.Version, changed.Title = 2, "from C"
			syncPart(t, svc, "C", currentSeq(t, svc), firstPart, &pb.Backup{BackupManga: []*pb.BackupManga{changed}})
		}
	}

	fromSmallest := sync2(t, svc, "B", smallestCursor(runs), false, &pb.Backup{})
	fromLast := sync2(t, svc, "B", runs[len(runs)-1].Cursor, false, &pb.Backup{})
	if got := urls(fromSmallest.Backup)[lib.BackupManga[touched].Url]; got == nil || got.Title != "from C" {
		t.Errorf("delta from the smallest cursor returned %v, want the manga device C changed mid-run", returnedUrls(fromSmallest.Backup))
	}
	if got := urls(fromLast.Backup)[lib.BackupManga[touched].Url]; got != nil {
		t.Errorf("delta from the last part's cursor returned the manga too, the test no longer shows why the smallest cursor is kept")
	}
}

func storedCategory(t *testing.T, svc *service, key string) *merge.Item {
	t.Helper()
	var found *merge.Item
	err := svc.store.ReadTx(context.Background(), "key1", func(tx domain.SyncStoreReader) error {
		categories, err := tx.Categories(context.Background())
		for _, c := range categories {
			if c.Key == key {
				found = c
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestPartMerge_ABeatenCategoryTombstoneComesBackInDeletionsInEveryPart(t *testing.T) {
	const count = 4
	lib := partLibrary()
	svc, cursor := seededByParts(t, lib, count)
	tombstone := []merge.Tombstone{{Kind: merge.KindCategory, Key: "uid:1"}}
	if _, err := svc.DeleteItems(context.Background(), "key1", domain.DeviceInfo{ID: "C"}, tombstone); err != nil {
		t.Fatal(err)
	}

	for index, resp := range syncParts(t, svc, "B", cursor, count, lib) {
		if got := deletionKeys(resp.Backup); !slices.Equal(got, []string{"category uid:1"}) {
			t.Errorf("part %d deletions = %q, want the category tombstone", index, got)
		}
		if len(resp.Backup.BackupCategories) != 0 {
			t.Errorf("part %d returned %d live categories, want none", index, len(resp.Backup.BackupCategories))
		}
	}
}

func TestPartMerge_DeletedCategoriesOnAPartRequestTombstoneTheCategory(t *testing.T) {
	const count = 2
	lib := partLibrary()
	svc, cursor := seededByParts(t, lib, count)
	part := Part{Index: 1, Count: count}

	resp, err := svc.Merge(context.Background(), MergeRequest{
		APIKey: "key1", Device: domain.DeviceInfo{ID: "B"}, Cursor: cursor, Full: true, Part: &part,
		Backup: bodyForPart(&pb.Backup{BackupManga: lib.BackupManga}, part), DeletedCategories: []int64{1},
	})

	if err != nil {
		t.Fatal(err)
	}
	if c := storedCategory(t, svc, "uid:1"); c == nil || !c.Deleted {
		t.Errorf("stored category = %+v, want it tombstoned", c)
	}
	if len(resp.Backup.BackupCategories) != 0 {
		t.Errorf("answer carries %d live categories, want none", len(resp.Backup.BackupCategories))
	}
}

func TestSuggestedParts_CountsTombstonedChapters(t *testing.T) {
	svc, _ := newTestService(t)
	lib := benchBackup(1, chaptersPerPart+1)
	syncPart(t, svc, "A", 0, Part{Index: 0, Count: 1}, lib)
	m := lib.BackupManga[0]
	gone := backup.ChapterKey(mangaKeyOf(m), m.Chapters[0].Url)
	if _, err := svc.DeleteItems(context.Background(), "key1", domain.DeviceInfo{ID: "A"}, []merge.Tombstone{{Kind: merge.KindChapter, Key: gone}}); err != nil {
		t.Fatal(err)
	}

	got, err := svc.SuggestedParts(context.Background(), "key1")

	if err != nil || got != 2 {
		t.Errorf("SuggestedParts = %d, %v, want 2: the tombstoned chapter still counts", got, err)
	}
}
