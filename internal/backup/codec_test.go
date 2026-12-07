package backup

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func TestDecodeFavoriteDefault(t *testing.T) {
	var absent []byte
	absent = protowire.AppendTag(absent, 2, protowire.BytesType)
	absent = protowire.AppendString(absent, "/m/1")

	explicitFalse := append([]byte(nil), absent...)
	explicitFalse = protowire.AppendTag(explicitFalse, 100, protowire.VarintType)
	explicitFalse = protowire.AppendVarint(explicitFalse, 0)

	for _, tc := range []struct {
		name string
		raw  []byte
		want bool
	}{
		{"absent means favorite", absent, true},
		{"explicit false", explicitFalse, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &pb.BackupManga{}
			if err := proto.Unmarshal(tc.raw, m); err != nil {
				t.Fatal(err)
			}
			if got := IsFavorite(m); got != tc.want {
				t.Errorf("IsFavorite = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIsFavoritePayload(t *testing.T) {
	notFavorite := &pb.BackupManga{Source: 1, Url: "/m"}
	SetFavorite(notFavorite, false)
	favorite := &pb.BackupManga{Source: 1, Url: "/m"}
	SetFavorite(favorite, true)
	absent := &pb.BackupManga{Source: 1, Url: "/m"}

	for _, tc := range []struct {
		name string
		m    *pb.BackupManga
		want bool
	}{
		{"explicit true", favorite, true},
		{"explicit false", notFavorite, false},
		{"absent means favorite", absent, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, err := proto.Marshal(tc.m)
			if err != nil {
				t.Fatal(err)
			}

			got, err := IsFavoritePayload(payload)

			if err != nil || got != tc.want {
				t.Errorf("IsFavoritePayload = %v, %v, want %v", got, err, tc.want)
			}
		})
	}
}

func TestIsFavoritePayloadRejectsGarbage(t *testing.T) {
	if _, err := IsFavoritePayload([]byte{0xff, 0xff, 0xff}); err == nil {
		t.Error("IsFavoritePayload accepted a payload that is not a manga")
	}
}

func TestDecodeCategoriesPackedOrNot(t *testing.T) {
	var unpacked []byte
	for _, v := range []uint64{1, 3} {
		unpacked = protowire.AppendTag(unpacked, 17, protowire.VarintType)
		unpacked = protowire.AppendVarint(unpacked, v)
	}
	var packed []byte
	packed = protowire.AppendTag(packed, 17, protowire.BytesType)
	packed = protowire.AppendBytes(packed, []byte{1, 3})

	for name, raw := range map[string][]byte{"unpacked": unpacked, "packed": packed} {
		b, err := Decode(backupWithManga(raw), NoLimit)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		m := b.BackupManga[0]
		if len(m.Categories) != 2 || m.Categories[0] != 1 || m.Categories[1] != 3 {
			t.Errorf("%s: categories = %v", name, m.Categories)
		}
	}

	enc, err := Encode(&pb.Backup{BackupManga: []*pb.BackupManga{{Url: "/m", Categories: []int64{1, 3}}}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(enc, unpacked) {
		t.Errorf("categories not encoded unpacked: %x", enc)
	}
}

func TestDecodeGzipAndRaw(t *testing.T) {
	b := &pb.Backup{BackupManga: []*pb.BackupManga{{Source: 1, Url: "/m/1", Title: "t"}}}
	raw, err := Encode(b)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := EncodeGzip(b)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"raw": raw, "gzip": gz} {
		got, err := Decode(data, NoLimit)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !proto.Equal(got, b) {
			t.Errorf("%s: round trip mismatch", name)
		}
	}
	if _, err := Decode([]byte{0x1f, 0x8b, 0xff}, NoLimit); err == nil {
		t.Error("corrupt gzip accepted")
	}
}

func TestDecodeInflatedLimit(t *testing.T) {
	b := &pb.Backup{BackupManga: []*pb.BackupManga{{Source: 1, Url: "/m/1", Title: strings.Repeat("t", 4096)}}}
	raw, err := Encode(b)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := EncodeGzip(b)
	if err != nil {
		t.Fatal(err)
	}
	inflated := int64(len(raw))

	tests := []struct {
		name    string
		data    []byte
		limit   int64
		wantErr error
	}{
		{name: "rejects a gzip payload inflating past the limit", data: gz, limit: inflated - 1, wantErr: ErrTooLarge},
		{name: "accepts a gzip payload inflating exactly to the limit", data: gz, limit: inflated},
		{name: "ignores the byte limit for raw protobuf", data: raw, limit: inflated - 1},
		{name: "treats zero as unlimited", data: gz, limit: 0},
		{name: "treats a negative limit as unlimited", data: gz, limit: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Decode(tt.data, tt.limit)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && !proto.Equal(got, b) {
				t.Error("round trip mismatch")
			}
		})
	}
}

func TestUnknownFieldsSurvive(t *testing.T) {
	var raw []byte
	raw = protowire.AppendTag(raw, 2, protowire.BytesType)
	raw = protowire.AppendString(raw, "/m/1")
	raw = protowire.AppendTag(raw, 9000, protowire.BytesType)
	raw = protowire.AppendString(raw, "extra")

	m := &pb.BackupManga{}
	if err := proto.Unmarshal(raw, m); err != nil {
		t.Fatal(err)
	}
	out, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("extra")) {
		t.Error("unknown field dropped on re-encode")
	}
}

func loadFixture(t *testing.T) *pb.Backup {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "backup_scrubbed.tachibk"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Decode(raw, NoLimit)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestFixtureRoundTrip(t *testing.T) {
	b := loadFixture(t)
	if len(b.BackupManga) == 0 || len(b.BackupCategories) == 0 {
		t.Fatal("fixture is empty")
	}
	enc, err := Encode(b)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Decode(enc, NoLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(b, again) {
		t.Error("fixture does not round trip")
	}
}

func TestPrivateFixtureRoundTrip(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("testdata", "private", "*.tachibk"))
	if len(files) == 0 {
		t.Skip("no private fixture")
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		b, err := Decode(raw, NoLimit)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		enc, err := Encode(b)
		if err != nil {
			t.Fatal(err)
		}
		again, err := Decode(enc, NoLimit)
		if err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(b, again) {
			t.Errorf("%s: round trip mismatch", f)
		}
		for _, m := range b.BackupManga {
			if len(m.ProtoReflect().GetUnknown()) > 0 {
				t.Logf("%s: manga %q has unknown fields (fork-specific data?)", f, m.Url)
				break
			}
		}
	}
}

func TestScrubRemovesText(t *testing.T) {
	b := &pb.Backup{
		BackupManga: []*pb.BackupManga{{
			Source: 7, Url: "/secret/manga", Title: "Secret Title", Author: proto.String("Someone"),
			Version: 42, LastModifiedAt: 99, Memo: []byte(`{"note":"private"}`),
			Chapters: []*pb.BackupChapter{{Url: "/secret/ch1", Name: "Chapter 1", Version: 3}},
			History:  []*pb.BackupHistory{{Url: "/secret/ch1", LastRead: 5}},
		}},
		BackupCategories:  []*pb.BackupCategory{{Name: "My Category", Order: 2, Uid: 11}},
		BackupPreferences: []*pb.BackupPreference{{Key: "theme", Value: &pb.PreferenceValue{Type: "StringPreferenceValue", Value: []byte("\x0a\x05dark!")}}},
	}
	b.BackupManga[0].ProtoReflect().SetUnknown([]byte{0xc2, 0x3e, 0x01, 0x41})

	s := Scrub(b)
	enc, _ := Encode(s)
	for _, secret := range []string{"secret", "Secret Title", "Someone", "private", "Chapter 1", "My Category", "dark!"} {
		if bytes.Contains(enc, []byte(secret)) {
			t.Errorf("%q survived scrubbing", secret)
		}
	}
	m := s.BackupManga[0]
	if m.Source != 7 || m.Version != 42 || m.LastModifiedAt != 99 || m.Chapters[0].Version != 3 || s.BackupCategories[0].Uid != 11 {
		t.Error("numeric fields changed")
	}
	if m.Url == "" || m.Chapters[0].Url == "" || s.BackupCategories[0].Name == "" {
		t.Error("keys blanked instead of replaced")
	}
	if s.BackupPreferences[0].Key != "theme" {
		t.Error("preference key should be kept")
	}
	if len(m.ProtoReflect().GetUnknown()) != 0 {
		t.Error("unknown fields kept")
	}
	if proto.Equal(b, s) || b.BackupManga[0].Title != "Secret Title" {
		t.Error("Scrub must not modify its input")
	}
}

func TestScrubKeepsClientItemKinds(t *testing.T) {
	b := &pb.Backup{Items: []*pb.BackupSyncItem{{Kind: "source_category", Key: "uid:7", Version: 3, ModifiedAt: 9, Payload: []byte("private")}}}

	got := Scrub(b).Items[0]
	if got.Kind != "source_category" || got.Version != 3 || got.ModifiedAt != 9 {
		t.Errorf("kind or numbers changed: %+v", got)
	}
	if got.Key == "uid:7" || len(got.Key) == 0 || bytes.Contains(got.Payload, []byte("private")) {
		t.Errorf("key or payload not scrubbed: %+v", got)
	}
}

// kotlinx always writes the polymorphic preference payload, even when empty.
func TestEmptyPreferencePayloadIsPreserved(t *testing.T) {
	var value []byte
	value = protowire.AppendTag(value, 1, protowire.BytesType)
	value = protowire.AppendString(value, "eu.kanade.tachiyomi.data.backup.models.StringPreferenceValue")
	value = protowire.AppendTag(value, 2, protowire.BytesType)
	value = protowire.AppendBytes(value, nil)

	var pref []byte
	pref = protowire.AppendTag(pref, 1, protowire.BytesType)
	pref = protowire.AppendString(pref, "theme")
	pref = protowire.AppendTag(pref, 2, protowire.BytesType)
	pref = protowire.AppendBytes(pref, value)

	var raw []byte
	raw = protowire.AppendTag(raw, 104, protowire.BytesType)
	raw = protowire.AppendBytes(raw, pref)

	b, err := Decode(raw, NoLimit)
	if err != nil {
		t.Fatal(err)
	}
	if b.BackupPreferences[0].Value.Value == nil {
		t.Fatal("empty payload decoded as absent")
	}

	check := func(name string, out *pb.Backup) {
		enc, err := Encode(out)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(enc, []byte{0x12, 0x00}) {
			t.Errorf("%s: empty preference payload dropped: %x", name, enc)
		}
	}
	check("encode", b)

	items, err := Split(b)
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := Render(items)
	if err != nil {
		t.Fatal(err)
	}
	check("split+render", rendered)

	if Scrub(b).BackupPreferences[0].Value.Value == nil {
		t.Error("scrub dropped the preference payload")
	}
}

func TestDecodeSplitManga(t *testing.T) {
	b := &pb.Backup{
		BackupManga: []*pb.BackupManga{
			{Source: 1, Url: "/m/1", Title: "one"},
			{Source: 1, Url: "/m/2", Title: "two"},
		},
		BackupCategories: []*pb.BackupCategory{{Name: "Reading", Order: 1}},
		BackupSources:    []*pb.BackupSource{{Name: "Source", SourceId: 1}},
	}
	whole, err := Encode(b)
	if err != nil {
		t.Fatal(err)
	}

	var split []byte
	for _, m := range b.BackupManga {
		raw, err := proto.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		split = protowire.AppendTag(split, 1, protowire.BytesType)
		split = protowire.AppendBytes(split, raw)
	}
	meta := proto.Clone(b).(*pb.Backup)
	meta.BackupManga = nil
	rest, err := Encode(meta)
	if err != nil {
		t.Fatal(err)
	}
	split = append(split, rest...)

	got, err := Decode(split, NoLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(got, b) {
		t.Error("split manga records did not merge into the whole backup")
	}
	if !bytes.Equal(split, whole) {
		t.Errorf("split encoding differs from whole encoding:\n%x\n%x", split, whole)
	}
}

func TestIsReadChapterPayload(t *testing.T) {
	encode := func(ch *pb.BackupChapter) []byte {
		payload, err := proto.Marshal(ch)
		if err != nil {
			t.Fatal(err)
		}
		return payload
	}
	tests := []struct {
		name    string
		payload []byte
		want    bool
		wantErr bool
	}{
		{name: "read chapter", payload: encode(&pb.BackupChapter{Url: "/c", Read: true}), want: true},
		{name: "unread chapter", payload: encode(&pb.BackupChapter{Url: "/c"})},
		{name: "empty payload is unread", payload: nil},
		{name: "full chapter read", payload: encode(&pb.BackupChapter{Url: "/c", Name: "One", Scanlator: new("s"), Read: true, Bookmark: true, LastPageRead: 3, ChapterNumber: 1.5, Memo: []byte{1}}), want: true},
		{name: "truncated chapter", payload: encode(&pb.BackupChapter{Url: "/chapter", Read: true})[:4], wantErr: true},
		{name: "bytes that are not a chapter", payload: []byte{0xff, 0xff, 0xff}, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := IsReadChapterPayload(tc.payload)
			if got != tc.want || (err != nil) != tc.wantErr {
				t.Errorf("IsReadChapterPayload() = %v, %v, want %v, error %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}

func FuzzIsReadChapterPayload(f *testing.F) {
	for _, ch := range []*pb.BackupChapter{
		{},
		{Url: "/c", Read: true},
		{Url: "/c", Name: "One", Scanlator: new("s"), Bookmark: true, LastPageRead: 3, ChapterNumber: 1.5, Memo: []byte{1}},
	} {
		payload, err := proto.Marshal(ch)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(payload)
	}
	f.Add([]byte{0xff, 0xff, 0xff})
	f.Add(protowire.AppendVarint(protowire.AppendTag(nil, 4, protowire.VarintType), 2))
	f.Add(protowire.AppendString(protowire.AppendTag(nil, 4, protowire.BytesType), "not a bool"))

	f.Fuzz(func(t *testing.T, payload []byte) {
		var want pb.BackupChapter
		if err := proto.Unmarshal(payload, &want); err != nil {
			return
		}

		got, err := IsReadChapterPayload(payload)

		if err != nil || got != want.Read {
			t.Errorf("IsReadChapterPayload(%x) = %v, %v, want %v as proto.Unmarshal reads it", payload, got, err, want.Read)
		}
	})
}
