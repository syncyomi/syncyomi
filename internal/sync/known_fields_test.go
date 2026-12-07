package sync

import (
	"bytes"
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

const (
	limitedHeader = "manga=1-9,13,14,16-18,100,101,103-106,109,111,112;chapter=1-12;history=1,2"
	limitedDevice = "limited"
)

var (
	mangaOnlyFullClientsModel   = []protowire.Number{107, 108, 110, 113, 600, 602, 800, 805, 9100}
	chapterOnlyFullClientsModel = []protowire.Number{13, 9001}
	historyOnlyFullClientsModel = []protowire.Number{3, 9002}

	fullMangaKey   = backup.MangaKey(1, "/m")
	fullChapterKey = backup.ChapterKey(fullMangaKey, "/c1")
	fullHistoryKey = backup.HistoryKey(fullMangaKey, "/c1")
)

func knownFields(t *testing.T, header string) backup.KnownFields {
	t.Helper()
	known, err := backup.ParseKnownFields(header)
	if err != nil {
		t.Fatalf("ParseKnownFields(%q): %v", header, err)
	}
	return known
}

func unknownVarint(num protowire.Number, v uint64) []byte {
	return protowire.AppendVarint(protowire.AppendTag(nil, num, protowire.VarintType), v)
}

func unknownString(num protowire.Number, v string) []byte {
	return protowire.AppendString(protowire.AppendTag(nil, num, protowire.BytesType), v)
}

func fullClientLibrary() *pb.Backup {
	chapter := chapterOf("/c1", 1, false)
	chapter.LastModifiedAt = 1000
	chapter.Memo = []byte{1, 2, 3}
	chapter.ProtoReflect().SetUnknown(unknownString(9001, "chapter extra"))

	history := &pb.BackupHistory{Url: "/c1", LastRead: 1000, ReadDuration: 4200}
	history.ProtoReflect().SetUnknown(unknownVarint(9002, 7))

	manga := mangaOf(1, "/m", 1, true, chapter)
	manga.History = []*pb.BackupHistory{history}
	manga.LastModifiedAt = 1000
	manga.FavoriteModifiedAt = proto.Int64(900)
	manga.ExcludedScanlators = []string{"group-a", "group-b"}
	manga.Notes = "reread before the finale"
	manga.MergedMangaReferences = []*pb.BackupMergedMangaReference{{MergeUrl: "/merged", MangaUrl: "/m", MangaSourceId: 1}}
	manga.CustomStatus = 3
	manga.CustomTitle = proto.String("A custom title")
	manga.CustomGenre = []string{"slice of life", "drama"}
	manga.ProtoReflect().SetUnknown(slices.Concat(unknownVarint(113, 1700009999), unknownString(9100, "manga extra")))
	return library(nil, manga)
}

func limitedClientEdit() *pb.Backup {
	chapter := chapterOf("/c1", 2, true)
	chapter.LastModifiedAt = 2000
	manga := mangaOf(1, "/m", 2, true, chapter)
	manga.Title = "Renamed on the limited client"
	manga.LastModifiedAt = 2000
	manga.History = []*pb.BackupHistory{{Url: "/c1", LastRead: 2000}}
	return library(nil, manga)
}

func mergeAs(t *testing.T, svc *service, req MergeRequest) *MergeResponse {
	t.Helper()
	req.APIKey = "key1"
	defer svc.ObserveSyncRequest("key1", req.Device)()
	resp, err := svc.Merge(context.Background(), req)
	if err != nil {
		t.Fatalf("%s merge: %v", req.Device.ID, err)
	}
	return resp
}

func limitedDelta(t *testing.T, svc *service, cursor int64, header string, b *pb.Backup) *MergeResponse {
	t.Helper()
	req := MergeRequest{Device: device(limitedDevice), Cursor: cursor, Backup: b}
	if header != "" {
		req.KnownFields = knownFields(t, header)
	}
	return mergeAs(t, svc, req)
}

func storedPayload(t *testing.T, svc *service, kind merge.Kind, key string) []byte {
	t.Helper()
	item := storedItem(t, svc, kind, key)
	if item == nil {
		t.Fatalf("no stored %s %q", kind, key)
	}
	return item.Payload
}

func rawField(t *testing.T, payload []byte, want protowire.Number) []byte {
	t.Helper()
	var raw []byte
	for rest := payload; len(rest) > 0; {
		num, _, n := protowire.ConsumeField(rest)
		if n < 0 {
			t.Fatalf("payload %x is not valid protobuf", payload)
		}
		if num == want {
			raw = append(raw, rest[:n]...)
		}
		rest = rest[n:]
	}
	return raw
}

type storedFamily struct {
	manga, chapter, history []byte
}

func storedFullFamily(t *testing.T, svc *service) storedFamily {
	t.Helper()
	return storedFamily{
		manga:   storedPayload(t, svc, merge.KindManga, fullMangaKey),
		chapter: storedPayload(t, svc, merge.KindChapter, fullChapterKey),
		history: storedPayload(t, svc, merge.KindHistory, fullHistoryKey),
	}
}

func assertFieldsKept(t *testing.T, what string, before, after []byte, numbers []protowire.Number) {
	t.Helper()
	for _, num := range numbers {
		was, is := rawField(t, before, num), rawField(t, after, num)
		if len(was) == 0 {
			t.Fatalf("%s field %d was never stored: the fixture is wrong", what, num)
		}
		if !bytes.Equal(was, is) {
			t.Errorf("%s field %d = %x, want the stored bytes %x", what, num, is, was)
		}
	}
}

func assertFieldsGone(t *testing.T, what string, payload []byte, numbers []protowire.Number) {
	t.Helper()
	for _, num := range numbers {
		if raw := rawField(t, payload, num); len(raw) != 0 {
			t.Errorf("%s field %d = %x, want it gone", what, num, raw)
		}
	}
}

func assertLimitedEditStored(t *testing.T, after storedFamily) {
	t.Helper()
	manga, chapter, history := &pb.BackupManga{}, &pb.BackupChapter{}, &pb.BackupHistory{}
	for payload, msg := range map[*[]byte]proto.Message{&after.manga: manga, &after.chapter: chapter, &after.history: history} {
		if err := proto.Unmarshal(*payload, msg); err != nil {
			t.Fatalf("stored payload %x: %v", *payload, err)
		}
	}
	if manga.Title != "Renamed on the limited client" || manga.Version != 2 || manga.LastModifiedAt != 2000 {
		t.Errorf("stored manga title %q version %d modified %d, want the limited client's edit", manga.Title, manga.Version, manga.LastModifiedAt)
	}
	if !chapter.Read || chapter.Version != 2 {
		t.Errorf("stored chapter read %v version %d, want read at version 2", chapter.Read, chapter.Version)
	}
	if history.LastRead != 2000 {
		t.Errorf("stored history last read %d, want 2000", history.LastRead)
	}
}

func assertCarriesFullClientFields(t *testing.T, who string, answer *pb.Backup) {
	t.Helper()
	m := urls(answer)["/m"]
	if m == nil || len(m.Chapters) != 1 || len(m.History) != 1 {
		t.Fatalf("%s received %v, want /m with its chapter and history", who, answer.BackupManga)
	}
	if m.Title != "Renamed on the limited client" {
		t.Errorf("%s title = %q, want the limited client's edit", who, m.Title)
	}
	if m.Notes != "reread before the finale" || !slices.Equal(m.ExcludedScanlators, []string{"group-a", "group-b"}) ||
		m.GetFavoriteModifiedAt() != 900 || m.CustomStatus != 3 || m.GetCustomTitle() != "A custom title" ||
		!slices.Equal(m.CustomGenre, []string{"slice of life", "drama"}) ||
		len(m.MergedMangaReferences) != 1 || m.MergedMangaReferences[0].MergeUrl != "/merged" {
		t.Errorf("%s manga = %v, want every field the limited client does not model", who, m)
	}
	if want := slices.Concat(unknownVarint(113, 1700009999), unknownString(9100, "manga extra")); !bytes.Equal(m.ProtoReflect().GetUnknown(), want) {
		t.Errorf("%s manga unknown fields = %x, want %x", who, m.ProtoReflect().GetUnknown(), want)
	}
	ch := m.Chapters[0]
	if !ch.Read || !bytes.Equal(ch.Memo, []byte{1, 2, 3}) || !bytes.Equal(ch.ProtoReflect().GetUnknown(), unknownString(9001, "chapter extra")) {
		t.Errorf("%s chapter = %v, want it read with its memo and unknown field", who, ch)
	}
	h := m.History[0]
	if h.LastRead != 2000 || h.ReadDuration != 4200 || !bytes.Equal(h.ProtoReflect().GetUnknown(), unknownVarint(9002, 7)) {
		t.Errorf("%s history = %v, want last read 2000 with its read duration and unknown field", who, h)
	}
}

func TestKnownFields_ALimitedClientsWinningEditKeepsWhatItDoesNotModel(t *testing.T) {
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
			seed := sync2(t, svc, "phone", 0, true, fullClientLibrary())
			before := storedFullFamily(t, svc)

			req := tc.upload(seed.Cursor)
			req.Device, req.Backup, req.KnownFields = device(limitedDevice), limitedClientEdit(), knownFields(t, limitedHeader)
			mergeAs(t, svc, req)

			after := storedFullFamily(t, svc)
			assertLimitedEditStored(t, after)
			assertFieldsKept(t, "manga", before.manga, after.manga, mangaOnlyFullClientsModel)
			assertFieldsKept(t, "chapter", before.chapter, after.chapter, chapterOnlyFullClientsModel)
			assertFieldsKept(t, "history", before.history, after.history, historyOnlyFullClientsModel)
			assertCarriesFullClientFields(t, "a new full client", sync2(t, svc, "tablet", 0, true, &pb.Backup{}).Backup)
			assertCarriesFullClientFields(t, "the first full client", sync2(t, svc, "phone", seed.Cursor, false, &pb.Backup{}).Backup)
		})
	}
}

func TestKnownFields_WithoutTheHeaderTheSameEditErasesThem(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, fullClientLibrary())

	limitedDelta(t, svc, seed.Cursor, "", limitedClientEdit())

	after := storedFullFamily(t, svc)
	assertLimitedEditStored(t, after)
	assertFieldsGone(t, "manga", after.manga, mangaOnlyFullClientsModel)
	assertFieldsGone(t, "chapter", after.chapter, chapterOnlyFullClientsModel)
	assertFieldsGone(t, "history", after.history, historyOnlyFullClientsModel)
}

func TestKnownFields_AKindTheHeaderLeavesOutIsReplacedWhole(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, fullClientLibrary())
	before := storedFullFamily(t, svc)

	limitedDelta(t, svc, seed.Cursor, "history=1,2", limitedClientEdit())

	after := storedFullFamily(t, svc)
	assertFieldsGone(t, "manga", after.manga, mangaOnlyFullClientsModel)
	assertFieldsGone(t, "chapter", after.chapter, chapterOnlyFullClientsModel)
	assertFieldsKept(t, "history", before.history, after.history, historyOnlyFullClientsModel)
}

func TestKnownFields_ADeclaredFieldTheClientLeavesOutIsCleared(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, fullClientLibrary())
	before := storedFullFamily(t, svc)

	limitedDelta(t, svc, seed.Cursor, "manga=1-9,13,14,16-18,100,101,103-106,109-112;history=1-3", limitedClientEdit())

	after := storedFullFamily(t, svc)
	assertFieldsGone(t, "manga", after.manga, []protowire.Number{110})
	assertFieldsKept(t, "manga", before.manga, after.manga, []protowire.Number{107, 108, 113, 600, 602, 800, 805, 9100})
	assertFieldsGone(t, "history", after.history, []protowire.Number{3})
	assertFieldsKept(t, "history", before.history, after.history, []protowire.Number{9002})
}

func TestKnownFields_NothingIsPreservedOntoATombstone(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, fullClientLibrary())
	if _, err := svc.DeleteItems(context.Background(), "key1", device("phone"), []merge.Tombstone{{Kind: merge.KindManga, Key: fullMangaKey}}); err != nil {
		t.Fatal(err)
	}

	limitedDelta(t, svc, seed.Cursor, limitedHeader, limitedClientEdit())

	revived := storedItem(t, svc, merge.KindManga, fullMangaKey)
	if revived.Deleted {
		t.Fatal("the newer upload did not replace the tombstone")
	}
	assertFieldsGone(t, "manga", revived.Payload, mangaOnlyFullClientsModel)
}

func TestKnownFields_ATombstoneStillDeletesAPreservedItem(t *testing.T) {
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, fullClientLibrary())
	limitedDelta(t, svc, seed.Cursor, limitedHeader, limitedClientEdit())

	applied, err := svc.DeleteItems(context.Background(), "key1", device(limitedDevice), []merge.Tombstone{{Kind: merge.KindManga, Key: fullMangaKey}})

	if err != nil || applied != 1 {
		t.Fatalf("DeleteItems = %d, %v, want 1 applied", applied, err)
	}
	if !storedItem(t, svc, merge.KindManga, fullMangaKey).Deleted {
		t.Error("the manga is still live after its tombstone")
	}
}

func TestKnownFields_AnUploadTheServerCopyBeatsChangesNothing(t *testing.T) {
	svc, _ := newTestService(t)
	sync2(t, svc, "phone", 0, true, fullClientLibrary())
	newer := fullClientLibrary()
	newer.BackupManga[0].Version, newer.BackupManga[0].Chapters[0].Version, newer.BackupManga[0].History[0].LastRead = 5, 5, 5000
	seed := sync2(t, svc, "phone", 0, true, newer)
	before := storedFullFamily(t, svc)

	resp := limitedDelta(t, svc, seed.Cursor, limitedHeader, limitedClientEdit())

	after := storedFullFamily(t, svc)
	if !bytes.Equal(after.manga, before.manga) || !bytes.Equal(after.chapter, before.chapter) || !bytes.Equal(after.history, before.history) {
		t.Error("a stored payload changed although the server copy won")
	}
	if resp.Cursor != seed.Cursor {
		t.Errorf("cursor = %d, want it unmoved at %d", resp.Cursor, seed.Cursor)
	}
	if m := urls(resp.Backup)["/m"]; m == nil || m.Notes != "reread before the finale" {
		t.Errorf("answer = %v, want the server's manga with its notes", resp.Backup.BackupManga)
	}
}

func limitedClientEcho() *pb.Backup {
	chapter := chapterOf("/c1", 1, false)
	chapter.LastModifiedAt = 3000
	manga := mangaOf(1, "/m", 1, true, chapter)
	manga.LastModifiedAt = 3000
	return library(nil, manga)
}

func TestKnownFields_ReuploadingWhatTheClientModelsIsNotAChange(t *testing.T) {
	tests := []struct {
		name       string
		header     string
		wantWrites bool
	}{
		{name: "with the header nothing is written", header: limitedHeader},
		{name: "without it the poorer copy is written", wantWrites: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			seed := sync2(t, svc, "phone", 0, true, fullClientLibrary())

			resp := limitedDelta(t, svc, seed.Cursor, tc.header, limitedClientEcho())

			if wrote := resp.Cursor != seed.Cursor; wrote != tc.wantWrites {
				t.Errorf("store moved = %v (cursor %d to %d), want %v", wrote, seed.Cursor, resp.Cursor, tc.wantWrites)
			}
		})
	}
}

func TestKnownFields_AMergeRecomputedAfterAnotherWriteKeepsTheNewerStoredFields(t *testing.T) {
	svc, _ := newTestService(t)
	plain := svc.store
	seed := sync2(t, svc, "phone", 0, true, fullClientLibrary())
	rec := recordStore(svc)
	fired := false
	rec.afterRead = func(calls []string) {
		if fired || !slices.Contains(calls, "Categories") {
			return
		}
		fired = true
		rewritten := fullClientLibrary()
		rewritten.BackupManga[0].Notes = "rewritten while the limited client was merging"
		rewritten.BackupManga[0].LastModifiedAt = 1500
		writeThroughPlainStore(t, svc, plain, "phone", rewritten)
	}

	limitedDelta(t, svc, seed.Cursor, limitedHeader, limitedClientEdit())

	if !fired {
		t.Fatal("the merge never prepared against a read transaction")
	}
	stored := &pb.BackupManga{}
	if err := proto.Unmarshal(storedPayload(t, svc, merge.KindManga, fullMangaKey), stored); err != nil {
		t.Fatal(err)
	}
	if stored.Notes != "rewritten while the limited client was merging" || stored.Title != "Renamed on the limited client" {
		t.Errorf("stored notes %q title %q, want the notes written in between and the limited client's title", stored.Notes, stored.Title)
	}
}

func TestKnownFields_AClientThatDoesNotModelCategoriesKeepsTheMangasCategories(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   []int64
	}{
		{name: "with categories left out of the header", header: "manga=1-9,13,14,16,18,100,101,103-106,109,111,112", want: []int64{0}},
		{name: "without the header", header: "", want: nil},
		{name: "with categories declared and cleared", header: limitedHeader, want: nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			lib := fullClientLibrary()
			lib.BackupCategories = []*pb.BackupCategory{{Name: "Reading", Order: 0, Uid: 1, Version: 1}}
			lib.BackupManga[0].Categories = []int64{0}
			seed := sync2(t, svc, "phone", 0, true, lib)

			limitedDelta(t, svc, seed.Cursor, tc.header, limitedClientEdit())

			m := urls(sync2(t, svc, "tablet", 0, true, &pb.Backup{}).Backup)["/m"]
			if m == nil || !slices.Equal(m.Categories, tc.want) {
				t.Errorf("manga = %v, want categories %v", m, tc.want)
			}
		})
	}
}

func TestKnownFields_TheSyncHistoryCountsTheSameChanges(t *testing.T) {
	want := domain.SyncChanges{MangaChanged: 1, ChaptersChanged: 1, ChaptersRead: 1, HistoryChanged: 1}
	for _, header := range []string{"", limitedHeader} {
		t.Run("header "+header, func(t *testing.T) {
			svc, _ := newTestService(t)
			seed := sync2(t, svc, "phone", 0, true, fullClientLibrary())
			report(t, svc, "phone", "SYNC_SUCCESS", "")

			limitedDelta(t, svc, seed.Cursor, header, limitedClientEdit())

			if got := finishedSync(t, svc, limitedDevice).Changes; got != want {
				t.Errorf("changes = %+v, want %+v", got, want)
			}
		})
	}
}

func fullClientMangaAt(url string) *pb.BackupManga {
	manga := fullClientLibrary().BackupManga[0]
	manga.Url, manga.Title = url, url
	return manga
}

func limitedClientEditAt(url string) *pb.BackupManga {
	manga := limitedClientEdit().BackupManga[0]
	manga.Url = url
	return manga
}

func oneMangaPerPart(t *testing.T, count int) []*pb.BackupManga {
	t.Helper()
	byPart := make([]*pb.BackupManga, count)
	found := 0
	for i := 0; found < count; i++ {
		if i > 1000 {
			t.Fatalf("no manga url landed in every one of %d parts", count)
		}
		manga := fullClientMangaAt("/m" + strconv.Itoa(i))
		if index := partOf(manga, count).Index; byPart[index] == nil {
			byPart[index] = manga
			found++
		}
	}
	return byPart
}

func TestKnownFields_EachPartOfOneSyncFollowsItsOwnHeader(t *testing.T) {
	const count = 3
	seeded := oneMangaPerPart(t, count)
	svc, _ := newTestService(t)
	seed := sync2(t, svc, "phone", 0, true, library(nil, seeded...))
	before := make([][]byte, count)
	for index, manga := range seeded {
		before[index] = storedPayload(t, svc, merge.KindManga, mangaKeyOf(manga))
	}
	headers := []string{
		limitedHeader,
		"manga=1-9,13,14,16-18,100,101,103-106,109-112",
		"",
	}

	for index, manga := range seeded {
		req := MergeRequest{
			Device: device(limitedDevice), Cursor: seed.Cursor, Full: true, Part: &Part{Index: index, Count: count},
			Backup: library(nil, limitedClientEditAt(manga.Url)),
		}
		if headers[index] != "" {
			req.KnownFields = knownFields(t, headers[index])
		}
		mergeAs(t, svc, req)
	}

	after := make([][]byte, count)
	for index, manga := range seeded {
		after[index] = storedPayload(t, svc, merge.KindManga, mangaKeyOf(manga))
	}
	assertFieldsKept(t, "part 0 manga", before[0], after[0], mangaOnlyFullClientsModel)
	assertFieldsGone(t, "part 1 manga", after[1], []protowire.Number{110})
	assertFieldsKept(t, "part 1 manga", before[1], after[1], []protowire.Number{107, 108, 113, 600, 602, 800, 805, 9100})
	assertFieldsGone(t, "part 2 manga", after[2], mangaOnlyFullClientsModel)
}

func TestKnownFields_AlternatingReuploadsSettleWithoutGrowingOrWriting(t *testing.T) {
	svc, _ := newTestService(t)
	lib := fullClientLibrary()
	lib.BackupSources = []*pb.BackupSource{{Name: "A named source", SourceId: 1}}
	seed := sync2(t, svc, "phone", 0, true, lib)
	edited := limitedDelta(t, svc, seed.Cursor, limitedHeader, limitedClientEdit())
	settled := storedFullFamily(t, svc)
	phoneCursor := seed.Cursor

	for round := range int64(4) {
		limitedEcho := limitedClientEdit()
		limitedEcho.BackupManga[0].LastModifiedAt = 3000 + round
		limitedEcho.BackupManga[0].Chapters[0].LastModifiedAt = 3000 + round
		limitedDelta(t, svc, edited.Cursor, limitedHeader, limitedEcho)

		received := sync2(t, svc, "phone", phoneCursor, true, &pb.Backup{})
		fullEcho := proto.Clone(received.Backup).(*pb.Backup)
		fullEcho.BackupManga[0].LastModifiedAt = 4000 + round
		fullEcho.BackupManga[0].Chapters[0].LastModifiedAt = 4000 + round
		phoneCursor = sync2(t, svc, "phone", received.Cursor, true, fullEcho).Cursor

		now := storedFullFamily(t, svc)
		if !bytes.Equal(now.manga, settled.manga) || !bytes.Equal(now.chapter, settled.chapter) || !bytes.Equal(now.history, settled.history) {
			t.Fatalf("round %d: stored payloads changed: manga %d to %d bytes, chapter %d to %d, history %d to %d", round,
				len(settled.manga), len(now.manga), len(settled.chapter), len(now.chapter), len(settled.history), len(now.history))
		}
		if seq := currentSeq(t, svc); seq != edited.Cursor {
			t.Fatalf("round %d: store moved from %d to %d, want no write once settled", round, edited.Cursor, seq)
		}
	}
	assertCarriesFullClientFields(t, "a new full client", sync2(t, svc, "tablet", 0, true, &pb.Backup{}).Backup)
}
