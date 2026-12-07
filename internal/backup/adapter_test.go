package backup

import (
	"sort"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"google.golang.org/protobuf/proto"
)

func TestRenderErrorsNameTheKindButNotTheItemKey(t *testing.T) {
	const secretKey = "3|/manga/secret-title"
	kinds := []merge.Kind{
		merge.KindCategory, merge.KindChapter, merge.KindHistory, merge.KindManga, merge.KindSource,
		merge.KindAppPref, merge.KindSourcePref, merge.KindExtStore, merge.KindSavedSearch,
	}
	for _, kind := range kinds {
		t.Run(string(kind), func(t *testing.T) {
			corrupt := &merge.Item{Kind: kind, Key: secretKey, ParentKey: "parent", Payload: []byte{0xff, 0xff, 0xff}}

			_, err := Render([]*merge.Item{corrupt})

			if err == nil {
				t.Fatal("Render succeeded, want the corrupt payload to fail")
			}
			for _, leaked := range []string{"secret-title", "3|/manga"} {
				if strings.Contains(err.Error(), leaked) {
					t.Errorf("error %q contains %q", err, leaked)
				}
			}
		})
	}
}

func TestSameContentIgnoresTimestamps(t *testing.T) {
	enc := func(m proto.Message) []byte {
		b, err := encodeMsg(m)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	fav := int64(5)
	a := enc(&pb.BackupManga{Source: 1, Url: "/m", Title: "M", LastModifiedAt: 100})
	b := enc(&pb.BackupManga{Source: 1, Url: "/m", Title: "M", LastModifiedAt: 200, FavoriteModifiedAt: &fav})
	if !SameContent(merge.KindManga, a, b) {
		t.Error("manga differing only by timestamps must compare equal")
	}
	if SameContent(merge.KindManga, a, enc(&pb.BackupManga{Source: 1, Url: "/m", Title: "Renamed", LastModifiedAt: 100})) {
		t.Error("a title change is content")
	}

	c := enc(&pb.BackupChapter{Url: "/c", Read: true, LastModifiedAt: 1})
	if !SameContent(merge.KindChapter, c, enc(&pb.BackupChapter{Url: "/c", Read: true, LastModifiedAt: 2})) {
		t.Error("chapter differing only by timestamp must compare equal")
	}
	if SameContent(merge.KindChapter, c, enc(&pb.BackupChapter{Url: "/c", Read: false, LastModifiedAt: 1})) {
		t.Error("read state is content")
	}

	if !SameContent(merge.KindCategory, enc(&pb.BackupCategory{Name: "Read", LastModifiedAt: 1}), enc(&pb.BackupCategory{Name: "Read", LastModifiedAt: 2})) {
		t.Error("category differing only by timestamp must compare equal")
	}
	if !SameContent(merge.KindAppPref, []byte("x"), []byte("x")) || SameContent(merge.KindAppPref, []byte("x"), []byte("y")) {
		t.Error("section kinds compare by bytes")
	}
}

func TestSplitRenderFixtureRoundTrip(t *testing.T) {
	b := loadFixture(t)
	items, err := Split(b)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[merge.Kind]int{}
	for _, it := range items {
		counts[it.Kind]++
	}
	chapters := 0
	for _, m := range b.BackupManga {
		chapters += len(m.Chapters)
	}
	if counts[merge.KindManga] != len(b.BackupManga) || counts[merge.KindChapter] != chapters || counts[merge.KindCategory] != len(b.BackupCategories) {
		t.Errorf("counts = %v", counts)
	}

	out, err := Render(items)
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(normalize(b), normalize(out)) {
		t.Error("Split+Render changed the backup")
	}
}

func normalize(b *pb.Backup) *pb.Backup {
	c := proto.Clone(b).(*pb.Backup)
	sort.SliceStable(c.BackupCategories, func(i, j int) bool { return c.BackupCategories[i].Order < c.BackupCategories[j].Order })
	for _, m := range c.BackupManga {
		sort.SliceStable(m.Chapters, func(i, j int) bool {
			if m.Chapters[i].SourceOrder != m.Chapters[j].SourceOrder {
				return m.Chapters[i].SourceOrder < m.Chapters[j].SourceOrder
			}
			return m.Chapters[i].Url < m.Chapters[j].Url
		})
		sort.Slice(m.Categories, func(i, j int) bool { return m.Categories[i] < m.Categories[j] })
		sort.SliceStable(m.History, func(i, j int) bool { return m.History[i].Url < m.History[j].Url })
	}
	return c
}

func TestSplitMangaPayloadHasNoChaptersOrCategories(t *testing.T) {
	b := &pb.Backup{
		BackupCategories: []*pb.BackupCategory{{Name: "A", Order: 0, Uid: 10}, {Name: "B", Order: 1}},
		BackupManga: []*pb.BackupManga{{
			Source: 1, Url: "/m", Categories: []int64{0, 1, 7},
			Chapters: []*pb.BackupChapter{{Url: "/c1"}, {Url: "/c2"}},
		}},
	}
	items, err := Split(b)
	if err != nil {
		t.Fatal(err)
	}
	var manga *merge.Item
	for _, it := range items {
		if it.Kind == merge.KindManga {
			manga = it
		}
	}
	if manga == nil {
		t.Fatal("no manga item")
	}
	m := &pb.BackupManga{}
	if err := proto.Unmarshal(manga.Payload, m); err != nil {
		t.Fatal(err)
	}
	if len(m.Chapters) != 0 || len(m.Categories) != 0 {
		t.Errorf("payload still carries chapters/categories: %v", m)
	}
	if len(manga.Refs) != 2 || manga.Refs[0] != "uid:10" || manga.Refs[1] != "name:B" {
		t.Errorf("refs = %v (unknown order 7 must be dropped)", manga.Refs)
	}
	for _, it := range items {
		if it.Kind == merge.KindChapter && it.ParentKey != "1|/m" {
			t.Errorf("chapter parent = %q", it.ParentKey)
		}
	}
}

func TestRenderSkipsTombstonesAndRemapsOrders(t *testing.T) {
	items := []*merge.Item{
		{Kind: merge.KindCategory, Key: "uid:1", Payload: mustEncode(t, &pb.BackupCategory{Name: "Keep", Order: 5, Uid: 1})},
		{Kind: merge.KindCategory, Key: "uid:2", Deleted: true, Payload: mustEncode(t, &pb.BackupCategory{Name: "Gone", Order: 6, Uid: 2})},
		{Kind: merge.KindManga, Key: "3|/m", Refs: []string{"uid:1", "uid:2", "uid:404"}, Payload: mustEncode(t, &pb.BackupManga{Source: 3, Url: "/m"})},
		{Kind: merge.KindChapter, Key: ChapterKey("3|/m", "/c2"), ParentKey: "3|/m", Payload: mustEncode(t, &pb.BackupChapter{Url: "/c2", SourceOrder: 1})},
		{Kind: merge.KindChapter, Key: ChapterKey("3|/m", "/c1"), ParentKey: "3|/m", Payload: mustEncode(t, &pb.BackupChapter{Url: "/c1", SourceOrder: 0})},
		{Kind: merge.KindChapter, Key: ChapterKey("9|/x", "/c9"), ParentKey: "9|/x", Payload: mustEncode(t, &pb.BackupChapter{Url: "/c9"})},
	}
	b, err := Render(items)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.BackupCategories) != 1 || b.BackupCategories[0].Name != "Keep" {
		t.Errorf("categories = %v", b.BackupCategories)
	}
	if len(b.BackupManga) != 1 {
		t.Fatalf("manga = %v", b.BackupManga)
	}
	m := b.BackupManga[0]
	if len(m.Categories) != 1 || m.Categories[0] != 5 {
		t.Errorf("manga categories = %v, want [5]", m.Categories)
	}
	if len(m.Chapters) != 2 || m.Chapters[0].Url != "/c1" {
		t.Errorf("chapters = %v", m.Chapters)
	}
	if len(b.BackupSources) != 1 || b.BackupSources[0].SourceId != 3 {
		t.Errorf("missing source auto-added: %v", b.BackupSources)
	}
}

func TestRenderSkipsDeletedSectionKinds(t *testing.T) {
	deleted := []*merge.Item{
		{Kind: merge.KindSource, Key: "1", Deleted: true, Payload: mustEncode(t, &pb.BackupSource{SourceId: 1})},
		{Kind: merge.KindAppPref, Key: "theme", Deleted: true, Payload: mustEncode(t, &pb.BackupPreference{Key: "theme"})},
		{Kind: merge.KindSourcePref, Key: "theme", ParentKey: "1", Deleted: true, Payload: mustEncode(t, &pb.BackupPreference{Key: "theme"})},
		{Kind: merge.KindExtStore, Key: "ext", Deleted: true, Payload: mustEncode(t, &pb.BackupExtensionStore{})},
		{Kind: merge.KindSavedSearch, Key: "q", Deleted: true, Payload: mustEncode(t, &pb.BackupSavedSearch{Name: "q"})},
		{Kind: merge.KindExtra, Key: merge.ExtraItemKey, Deleted: true, Payload: []byte{0xc2, 0xb2, 0x04, 0x01, 0x41}},
	}

	b, err := Render(deleted)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.BackupSources) != 0 || len(b.BackupPreferences) != 0 || len(b.BackupSourcePreferences) != 0 ||
		len(b.BackupExtensionStores) != 0 || len(b.BackupSavedSearches) != 0 {
		t.Errorf("deleted section rows rendered: sources=%v prefs=%v sourcePrefs=%v ext=%v searches=%v",
			b.BackupSources, b.BackupPreferences, b.BackupSourcePreferences, b.BackupExtensionStores, b.BackupSavedSearches)
	}
	if len(b.ProtoReflect().GetUnknown()) != 0 {
		t.Errorf("deleted extra rendered: %x", b.ProtoReflect().GetUnknown())
	}
}

func TestRenderSkipsTombstonedChapters(t *testing.T) {
	items := []*merge.Item{
		{Kind: merge.KindManga, Key: "3|/m", Payload: mustEncode(t, &pb.BackupManga{Source: 3, Url: "/m"})},
		{Kind: merge.KindChapter, Key: ChapterKey("3|/m", "/c1"), ParentKey: "3|/m", Payload: mustEncode(t, &pb.BackupChapter{Url: "/c1"})},
		{Kind: merge.KindChapter, Key: ChapterKey("3|/m", "/c2"), ParentKey: "3|/m", Deleted: true, Payload: mustEncode(t, &pb.BackupChapter{Url: "/c2"})},
	}
	b, err := Render(items)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.BackupManga) != 1 || len(b.BackupManga[0].Chapters) != 1 || b.BackupManga[0].Chapters[0].Url != "/c1" {
		t.Fatalf("tombstoned chapter leaked into render: %v", b.BackupManga)
	}
}

func TestSplitKeepsUnknownTopLevelFields(t *testing.T) {
	b := &pb.Backup{}
	b.ProtoReflect().SetUnknown([]byte{0xc2, 0xb2, 0x04, 0x01, 0x41})
	items, err := Split(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Kind != merge.KindExtra {
		t.Fatalf("items = %+v", items)
	}
	out, err := Render(items)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.ProtoReflect().GetUnknown()) == 0 {
		t.Error("extra fields lost on render")
	}
}

func mustEncode(t *testing.T, m proto.Message) []byte {
	t.Helper()
	data, err := encodeMsg(m)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestSplitDedupesRepeatedKeys(t *testing.T) {
	b := &pb.Backup{
		BackupCategories: []*pb.BackupCategory{{Name: "A", Uid: 1, Version: 1}, {Name: "A renamed", Uid: 1, Version: 2}},
		BackupManga: []*pb.BackupManga{
			{Source: 1, Url: "/m", Version: 3, Chapters: []*pb.BackupChapter{{Url: "/c", Version: 1}, {Url: "/c", Version: 5, Read: true}, {Url: "/c", Version: 2}}},
			{Source: 1, Url: "/m", Version: 1},
		},
		BackupPreferences: []*pb.BackupPreference{{Key: "k", Value: &pb.PreferenceValue{Type: "x"}}, {Key: "k", Value: &pb.PreferenceValue{Type: "y"}}},
	}
	items, err := Split(b)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]*merge.Item{}
	for _, it := range items {
		id := string(it.Kind) + "|" + it.Key
		if seen[id] != nil {
			t.Errorf("duplicate item %s", id)
		}
		seen[id] = it
	}
	if seen["category|uid:1"].Version != 2 || seen["manga|1|/m"].Version != 3 || seen["chapter|"+ChapterKey("1|/m", "/c")].Version != 5 {
		t.Errorf("highest version not kept: %+v", seen)
	}
	p := &pb.BackupPreference{}
	if err := proto.Unmarshal(seen["app_pref|k"].Payload, p); err != nil || p.Value.Type != "y" {
		t.Errorf("later occurrence not kept for ties: %v %v", p, err)
	}
}

func TestSplitPopulatesModifiedAt(t *testing.T) {
	lm := int64(1700000000)
	b := &pb.Backup{
		BackupCategories: []*pb.BackupCategory{{Name: "A", Uid: 1, LastModifiedAt: lm}},
		BackupManga: []*pb.BackupManga{
			{Source: 1, Url: "/m", LastModifiedAt: lm + 1, Chapters: []*pb.BackupChapter{
				{Url: "/c", LastModifiedAt: lm + 2},
				{Url: "/c2", LastModifiedAt: lm + 2, DateFetch: 1_700_000_000_000},
			}},
			{Source: 1, Url: "/dup", LastModifiedAt: lm + 9},
			{Source: 1, Url: "/dup", LastModifiedAt: lm + 3},
		},
	}
	items, err := Split(b)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, it := range items {
		got[string(it.Kind)+"|"+it.Key] = it.ModifiedAt
	}
	if got["category|uid:1"] != lm || got["manga|1|/m"] != lm+1 || got["chapter|"+ChapterKey("1|/m", "/c")] != lm+2 {
		t.Errorf("ModifiedAt not extracted: %v", got)
	}
	if got["chapter|"+ChapterKey("1|/m", "/c2")] != lm+2 {
		t.Errorf("a chapter must compare on last_modified_at, not date_fetch: %v", got)
	}
	if got["manga|1|/dup"] != lm+9 {
		t.Errorf("dedupe kept the older timestamp: %v", got["manga|1|/dup"])
	}
}

func TestSplitMovesHistoryIntoItems(t *testing.T) {
	b := &pb.Backup{BackupManga: []*pb.BackupManga{{
		Source: 1, Url: "/m",
		History: []*pb.BackupHistory{{Url: "/c1", LastRead: 100, ReadDuration: 7}, {Url: "", LastRead: 5}},
	}}}

	items, err := Split(b)
	if err != nil {
		t.Fatal(err)
	}

	var history []*merge.Item
	for _, it := range items {
		switch it.Kind {
		case merge.KindManga:
			m := &pb.BackupManga{}
			if err := proto.Unmarshal(it.Payload, m); err != nil {
				t.Fatal(err)
			}
			if len(m.History) != 0 {
				t.Errorf("manga payload still carries history: %v", m.History)
			}
		case merge.KindHistory:
			history = append(history, it)
		}
	}
	if len(history) != 1 {
		t.Fatalf("history items = %v, want one (empty url dropped)", history)
	}
	h := history[0]
	if h.Key != HistoryKey("1|/m", "/c1") || h.ParentKey != "1|/m" || h.ModifiedAt != 100 {
		t.Errorf("history item = %+v", h)
	}
}

type splitStore struct{}

func (splitStore) Get(merge.Kind, string) *merge.Item { return nil }
func (splitStore) CategoryByName(string) *merge.Item  { return nil }
func (splitStore) SameContent(a, b *merge.Item) bool  { return false }

func TestIngestionNormalizesHistoryModifiedAtToSeconds(t *testing.T) {
	const ms = int64(1_700_000_000_123)
	const sec = int64(1_700_000_000)
	b := &pb.Backup{BackupManga: []*pb.BackupManga{{
		Source: 1, Url: "/m", LastModifiedAt: sec,
		Chapters: []*pb.BackupChapter{{Url: "/c", LastModifiedAt: sec}},
		History:  []*pb.BackupHistory{{Url: "/c", LastRead: ms}},
	}}}

	items, err := Split(b)
	if err != nil {
		t.Fatal(err)
	}
	res := merge.Merge(splitStore{}, merge.Request{Items: items})
	got := map[string]int64{}
	for _, it := range res.Writes {
		got[string(it.Kind)+"|"+it.Key] = it.ModifiedAt
	}
	if v := got["history|"+HistoryKey("1|/m", "/c")]; v != sec {
		t.Errorf("history ModifiedAt = %d, want seconds %d", v, sec)
	}
	if v := got["manga|1|/m"]; v != sec {
		t.Errorf("manga seconds timestamp changed: %d", v)
	}
	if v := got["chapter|"+ChapterKey("1|/m", "/c")]; v != sec {
		t.Errorf("chapter seconds timestamp changed: %d", v)
	}
}

func TestRenderAttachesHistoryKeepingNewestPerChapter(t *testing.T) {
	embedded := []*pb.BackupHistory{{Url: "/c1", LastRead: 300}, {Url: "/c2", LastRead: 100}, {Url: "/c3", LastRead: 50}}
	items := []*merge.Item{
		{Kind: merge.KindManga, Key: "1|/m", Payload: mustEncode(t, &pb.BackupManga{Source: 1, Url: "/m", History: embedded})},
		{Kind: merge.KindHistory, Key: HistoryKey("1|/m", "/c1"), ParentKey: "1|/m", Payload: mustEncode(t, &pb.BackupHistory{Url: "/c1", LastRead: 200})},
		{Kind: merge.KindHistory, Key: HistoryKey("1|/m", "/c2"), ParentKey: "1|/m", Payload: mustEncode(t, &pb.BackupHistory{Url: "/c2", LastRead: 400})},
		{Kind: merge.KindHistory, Key: HistoryKey("9|/x", "/c9"), ParentKey: "9|/x", Payload: mustEncode(t, &pb.BackupHistory{Url: "/c9", LastRead: 1})},
	}

	b, err := Render(items)
	if err != nil {
		t.Fatal(err)
	}

	if len(b.BackupManga) != 1 {
		t.Fatalf("manga = %v", b.BackupManga)
	}
	lastRead := map[string]int64{}
	for _, h := range b.BackupManga[0].History {
		lastRead[h.Url] = h.LastRead
	}
	want := map[string]int64{"/c1": 300, "/c2": 400, "/c3": 50}
	if len(lastRead) != len(want) {
		t.Fatalf("history = %v, want %v", lastRead, want)
	}
	for url, at := range want {
		if lastRead[url] != at {
			t.Errorf("%s last read = %d, want %d", url, lastRead[url], at)
		}
	}
}

func TestSameContentIgnoresEmbeddedHistory(t *testing.T) {
	withHistory := mustEncode(t, &pb.BackupManga{Source: 1, Url: "/m", History: []*pb.BackupHistory{{Url: "/c1", LastRead: 1}}})
	without := mustEncode(t, &pb.BackupManga{Source: 1, Url: "/m"})

	if !SameContent(merge.KindManga, withHistory, without) {
		t.Error("history moved to its own items must not make a stored manga differ")
	}
}

func TestDeletedItems(t *testing.T) {
	if got := DeletedItems(nil); got != nil {
		t.Errorf("empty item list = %v, want nil", got)
	}
	if got := DeletedItems([]*merge.Item{{Kind: merge.KindChapter, Key: "1|/m\x1f/c", Seq: 8}}); got != nil {
		t.Errorf("live items only = %v, want nil", got)
	}

	items := []*merge.Item{
		{Kind: merge.KindSavedSearch, Key: "b|1", Deleted: true, Seq: 7, ModifiedAt: 1_700_000_700},
		{Kind: merge.KindManga, Key: "1|/x", Deleted: true, Seq: 5, ModifiedAt: 1_700_000_500},
		{Kind: merge.KindManga, Key: "1|/a", Deleted: true, Seq: 6},
		{Kind: merge.KindChapter, Key: "1|/a\x1f/c", Seq: 9, ModifiedAt: 1_700_000_900},
		{Kind: merge.KindAppPref, Key: "theme", Deleted: true, Seq: 4, ModifiedAt: 1_700_000_400},
	}
	want := []*pb.BackupDeletedItem{
		{Kind: string(merge.KindAppPref), Key: "theme", Seq: 4, At: 1_700_000_400},
		{Kind: string(merge.KindManga), Key: "1|/a", Seq: 6},
		{Kind: string(merge.KindManga), Key: "1|/x", Seq: 5, At: 1_700_000_500},
		{Kind: string(merge.KindSavedSearch), Key: "b|1", Seq: 7, At: 1_700_000_700},
	}
	got := DeletedItems(items)
	if len(got) != len(want) {
		t.Fatalf("deletions = %v, want %v", got, want)
	}
	for i := range want {
		if got[i].Kind != want[i].Kind || got[i].Key != want[i].Key || got[i].Seq != want[i].Seq || got[i].At != want[i].At {
			t.Errorf("deletion %d = {%s %s seq=%d at=%d}, want {%s %s seq=%d at=%d}", i,
				got[i].Kind, got[i].Key, got[i].Seq, got[i].At, want[i].Kind, want[i].Key, want[i].Seq, want[i].At)
		}
	}
}

func TestIsUnnamedSource(t *testing.T) {
	tests := []struct {
		name string
		item *merge.Item
		want bool
	}{
		{name: "a source without a name", item: &merge.Item{Kind: merge.KindSource, Key: "1", Payload: mustEncode(t, &pb.BackupSource{SourceId: 1})}, want: true},
		{name: "a source with an empty payload", item: &merge.Item{Kind: merge.KindSource, Key: "0"}, want: true},
		{name: "a source whose name is only spaces", item: &merge.Item{Kind: merge.KindSource, Key: "1", Payload: mustEncode(t, &pb.BackupSource{Name: " \t", SourceId: 1})}, want: true},
		{name: "a named source", item: &merge.Item{Kind: merge.KindSource, Key: "1", Payload: mustEncode(t, &pb.BackupSource{Name: "Source", SourceId: 1})}},
		{name: "a source that cannot be decoded", item: &merge.Item{Kind: merge.KindSource, Key: "1", Payload: []byte{0x0a, 0x05, 'x'}}},
		{name: "another kind with the same bytes", item: &merge.Item{Kind: merge.KindAppPref, Key: "1", Payload: mustEncode(t, &pb.BackupSource{SourceId: 1})}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsUnnamedSource(tc.item); got != tc.want {
				t.Errorf("IsUnnamedSource = %v, want %v", got, tc.want)
			}
		})
	}
}
