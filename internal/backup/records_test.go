package backup

import (
	"bytes"
	"compress/gzip"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func emptyMangaRecords(n int) []byte {
	return bytes.Repeat([]byte{0x0a, 0x00}, n)
}

func gzipped(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func mangaWithChapters(chapters int) *pb.Backup {
	m := &pb.BackupManga{Source: 1, Url: "/m"}
	for range chapters {
		m.Chapters = append(m.Chapters, &pb.BackupChapter{Url: "/c"})
	}
	return &pb.Backup{BackupManga: []*pb.BackupManga{m}}
}

func TestDecodeRecordBudget(t *testing.T) {
	nested, err := Encode(mangaWithChapters(5))
	if err != nil {
		t.Fatal(err)
	}

	manyItems, err := Encode(&pb.Backup{Items: slices.Repeat([]*pb.BackupSyncItem{{Kind: "note", Key: "k"}}, 10)})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		data    []byte
		budget  int64
		wantErr error
	}{
		{name: "rejects raw records past the budget", data: emptyMangaRecords(10), budget: 9, wantErr: ErrTooLarge},
		{name: "accepts raw records exactly at the budget", data: emptyMangaRecords(10), budget: 10},
		{name: "rejects gzipped records past the budget", data: gzipped(t, emptyMangaRecords(10)), budget: 9, wantErr: ErrTooLarge},
		{name: "counts nested chapters against the budget", data: nested, budget: 5, wantErr: ErrTooLarge},
		{name: "accepts nested chapters exactly at the budget", data: nested, budget: 6},
		{name: "counts client-defined items against the budget", data: manyItems, budget: 9, wantErr: ErrTooLarge},
		{name: "accepts client-defined items exactly at the budget", data: manyItems, budget: 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decode(tt.data, NoLimit, tt.budget)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

const (
	defaultInflatedLimit  = 256 << 20
	recordsOverDefaultCap = 4_194_305
)

func TestRecordBudget(t *testing.T) {
	tests := []struct {
		name  string
		limit int64
		want  int64
	}{
		{name: "one record per 64 inflated bytes", limit: 64 * 9, want: 9},
		{name: "about 4.2 million at the default limit", limit: defaultInflatedLimit, want: 4_194_304},
		{name: "none below one record's worth", limit: 63, want: 0},
		{name: "unlimited for no limit", limit: NoLimit, want: math.MaxInt64},
		{name: "unlimited for a negative limit", limit: -1, want: math.MaxInt64},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := recordBudget(tt.limit); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestDecodeRecordBudgetFollowsInflatedLimit(t *testing.T) {
	tests := []struct {
		name    string
		data    []byte
		limit   int64
		wantErr error
	}{
		{name: "rejects raw records past the derived budget", data: emptyMangaRecords(10), limit: 64 * 9, wantErr: ErrTooLarge},
		{name: "accepts raw records at the derived budget", data: emptyMangaRecords(10), limit: 64 * 10},
		{name: "rejects gzipped records past the derived budget", data: gzipped(t, emptyMangaRecords(10)), limit: 64 * 9, wantErr: ErrTooLarge},
		{name: "accepts any record count without a limit", data: emptyMangaRecords(5000), limit: NoLimit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Decode(tt.data, tt.limit)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func emptySearchTagsInOneManga(n int) []byte {
	const flatMetadataField = 601
	flatMetadata := bytes.Repeat([]byte{0x12, 0x00}, n)
	manga := protowire.AppendTag(nil, flatMetadataField, protowire.BytesType)
	return backupWithManga(protowire.AppendBytes(manga, flatMetadata))
}

func TestDecodeRejectsRecordAmplificationWithoutAllocating(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{name: "empty manga records", data: emptyMangaRecords(recordsOverDefaultCap)},
		{name: "empty search tags in one manga", data: emptySearchTagsInOneManga(recordsOverDefaultCap)},
		{name: "packed categories", data: backupWithManga(packedCategories(bytes.Repeat([]byte{0x01}, 32<<20)))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)

			_, err := Decode(tt.data, defaultInflatedLimit)

			runtime.ReadMemStats(&after)
			if !errors.Is(err, ErrTooLarge) {
				t.Fatalf("err = %v, want ErrTooLarge", err)
			}
			if grown := after.TotalAlloc - before.TotalAlloc; grown > 1<<20 {
				t.Errorf("rejecting the payload allocated %d bytes", grown)
			}
		})
	}
}

func TestDecodeRecordBudgetAppliesToGzipWithinByteLimit(t *testing.T) {
	data := gzipped(t, emptyMangaRecords(recordsOverDefaultCap))

	_, err := Decode(data, defaultInflatedLimit)

	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}

func TestDecodeWalkCountsEveryRecordKind(t *testing.T) {
	flatMetadata, err := Encode(&pb.Backup{BackupManga: []*pb.BackupManga{{FlatMetadata: &pb.BackupFlatMetadata{
		SearchTags: []*pb.BackupSearchTag{{}, {}, {}, {}, {}},
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	genres, err := Encode(&pb.Backup{BackupManga: []*pb.BackupManga{{Genre: []string{"a", "b", "c", "d", "e"}}}})
	if err != nil {
		t.Fatal(err)
	}
	unpacked, err := Encode(&pb.Backup{BackupManga: []*pb.BackupManga{{Categories: []int64{1, 2, 3, 4, 5}}}})
	if err != nil {
		t.Fatal(err)
	}
	packed := backupWithManga(packedCategories([]byte{1, 2, 3, 4, 5}))
	packedMultiByte := backupWithManga(packedCategories([]byte{0x01, 0xac, 0x02, 0x03}))

	tests := []struct {
		name    string
		data    []byte
		budget  int64
		wantErr error
	}{
		{name: "rejects tags inside a singular message past the budget", data: flatMetadata, budget: 5, wantErr: ErrTooLarge},
		{name: "accepts tags inside a singular message at the budget", data: flatMetadata, budget: 6},
		{name: "rejects strings past the budget", data: genres, budget: 5, wantErr: ErrTooLarge},
		{name: "counts each string once", data: genres, budget: 6},
		{name: "rejects unpacked scalars past the budget", data: unpacked, budget: 5, wantErr: ErrTooLarge},
		{name: "counts each unpacked scalar once", data: unpacked, budget: 6},
		{name: "rejects packed scalars past the budget", data: packed, budget: 5, wantErr: ErrTooLarge},
		{name: "counts each packed scalar once", data: packed, budget: 6},
		{name: "counts a multi-byte packed varint once", data: packedMultiByte, budget: 4},
		{name: "rejects a multi-byte packed run past the budget", data: packedMultiByte, budget: 3, wantErr: ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := decode(tt.data, NoLimit, tt.budget)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func packedCategories(varints []byte) []byte {
	const categoriesField = 17
	manga := protowire.AppendTag(nil, categoriesField, protowire.BytesType)
	return protowire.AppendBytes(manga, varints)
}

func backupWithManga(manga []byte) []byte {
	const backupMangaField = 1
	data := protowire.AppendTag(nil, backupMangaField, protowire.BytesType)
	return protowire.AppendBytes(data, manga)
}

func TestPackedElements(t *testing.T) {
	tests := []struct {
		name    string
		kind    protoreflect.Kind
		payload []byte
		want    int64
	}{
		{name: "one varint per byte below 0x80", kind: protoreflect.Int64Kind, payload: []byte{0x01, 0xac, 0x02, 0x03}, want: 3},
		{name: "bool varints", kind: protoreflect.BoolKind, payload: []byte{1, 0, 1}, want: 3},
		{name: "fixed32 takes four bytes", kind: protoreflect.Fixed32Kind, payload: make([]byte, 12), want: 3},
		{name: "float takes four bytes", kind: protoreflect.FloatKind, payload: make([]byte, 8), want: 2},
		{name: "fixed64 takes eight bytes", kind: protoreflect.Fixed64Kind, payload: make([]byte, 16), want: 2},
		{name: "double takes eight bytes", kind: protoreflect.DoubleKind, payload: make([]byte, 24), want: 3},
		{name: "empty payload", kind: protoreflect.Int64Kind, payload: nil, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := packedElements(tt.kind, tt.payload); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestDecodeFixtureWithinRecordBudget(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "backup_scrubbed.tachibk"))
	if err != nil {
		t.Fatal(err)
	}

	b, err := Decode(raw, NoLimit)

	if err != nil || len(b.GetBackupManga()) == 0 {
		t.Fatalf("fixture rejected: manga = %d err = %v", len(b.GetBackupManga()), err)
	}
}

func TestDecodeMalformedRecordsAreErrors(t *testing.T) {
	tests := map[string][]byte{
		"truncated length":      {0x0a, 0x05, 0x01},
		"truncated tag":         {0x80},
		"length overflow":       {0x0a, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01},
		"truncated nested":      {0x0a, 0x03, 0x82, 0x01, 0x05},
		"unterminated group":    {0x0b, 0x08, 0x01},
		"reserved field number": {0x00, 0x01},
	}
	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(data, NoLimit); err == nil {
				t.Error("malformed payload accepted")
			}
		})
	}
}

func FuzzDecode(f *testing.F) {
	fixture, err := os.ReadFile(filepath.Join("testdata", "backup_scrubbed.tachibk"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(fixture)
	f.Add(emptyMangaRecords(64))
	f.Add([]byte{0x0a, 0x05, 0x01})
	f.Add([]byte{0x0a, 0x03, 0x82, 0x01, 0x05})
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = decode(data, 1<<20, 1000)
	})
}
