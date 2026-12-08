package backup

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func zeroValuedBackup() *pb.Backup {
	return &pb.Backup{
		BackupManga: []*pb.BackupManga{{
			Title:    "Local series",
			Chapters: []*pb.BackupChapter{{}},
			Tracking: []*pb.BackupTracking{{SyncId: 1, MediaId: 42}},
			History:  []*pb.BackupHistory{{Url: "/c/1"}},
			MergedMangaReferences: []*pb.BackupMergedMangaReference{{
				MergeUrl: "/merged",
				MangaUrl: "/m/1",
			}},
			FlatMetadata: &pb.BackupFlatMetadata{
				SearchMetadata: &pb.BackupSearchMetadata{},
				SearchTags:     []*pb.BackupSearchTag{{}},
				SearchTitles:   []*pb.BackupSearchTitle{{}},
			},
		}},
		BackupCategories:        []*pb.BackupCategory{{Order: 1}},
		BackupSources:           []*pb.BackupSource{{Name: "Local source"}},
		BackupPreferences:       []*pb.BackupPreference{{Value: &pb.PreferenceValue{Type: "bool"}}},
		BackupSourcePreferences: []*pb.BackupSourcePreferences{{}},
		BackupExtensionStores:   []*pb.BackupExtensionStore{{}},
		BackupSavedSearches:     []*pb.BackupSavedSearch{{Query: "q"}},
	}
}

func missingRequiredFields(t *testing.T, wire []byte, desc protoreflect.MessageDescriptor, path string) []string {
	t.Helper()
	seen := map[protowire.Number]int{}
	var missing []string
	for len(wire) > 0 {
		num, typ, n := protowire.ConsumeTag(wire)
		if n < 0 {
			t.Fatalf("%s: bad tag", path)
		}
		wire = wire[n:]
		seen[num]++
		size := protowire.ConsumeFieldValue(num, typ, wire)
		if size < 0 {
			t.Fatalf("%s: bad value for field %d", path, num)
		}
		if fd := desc.Fields().ByNumber(num); fd != nil && fd.Message() != nil && typ == protowire.BytesType {
			nested, _ := protowire.ConsumeBytes(wire)
			child := fmt.Sprintf("%s.%s", path, fd.Name())
			missing = append(missing, missingRequiredFields(t, nested, fd.Message(), child)...)
		}
		wire = wire[size:]
	}
	for _, num := range clientRequiredFields[desc.Name()] {
		switch seen[num] {
		case 0:
			missing = append(missing, fmt.Sprintf("%s.%s", path, desc.Fields().ByNumber(num).Name()))
		case 1:
		default:
			t.Errorf("%s.%s is written %d times", path, desc.Fields().ByNumber(num).Name(), seen[num])
		}
	}
	return missing
}

func backupDescriptor() protoreflect.MessageDescriptor {
	return (&pb.Backup{}).ProtoReflect().Descriptor()
}

func TestEncode_WritesTheFieldsTheAppsRequireEvenAtZero(t *testing.T) {
	wire, err := Encode(zeroValuedBackup())
	if err != nil {
		t.Fatal(err)
	}

	if missing := missingRequiredFields(t, wire, backupDescriptor(), "Backup"); len(missing) > 0 {
		t.Errorf("fields the apps cannot decode without are missing: %v", missing)
	}
}

func TestEncode_WritesRequiredFieldsForALibraryRebuiltFromStoredItems(t *testing.T) {
	items, err := Split(zeroValuedBackup())
	if err != nil {
		t.Fatal(err)
	}
	rebuilt, err := Render(items)
	if err != nil {
		t.Fatal(err)
	}

	wire, err := Encode(rebuilt)
	if err != nil {
		t.Fatal(err)
	}

	if missing := missingRequiredFields(t, wire, backupDescriptor(), "Backup"); len(missing) > 0 {
		t.Errorf("fields the apps cannot decode without are missing: %v", missing)
	}
}

func TestEncode_KeepsNonZeroRequiredFieldsAsTheyAre(t *testing.T) {
	library := &pb.Backup{BackupManga: []*pb.BackupManga{{
		Source:   7,
		Url:      "/m/1",
		Tracking: []*pb.BackupTracking{{SyncId: 2, LibraryId: 99}},
	}}}

	wire, err := Encode(library)
	if err != nil {
		t.Fatal(err)
	}

	if missing := missingRequiredFields(t, wire, backupDescriptor(), "Backup"); len(missing) > 0 {
		t.Errorf("missing: %v", missing)
	}
	decoded := &pb.Backup{}
	if err := proto.Unmarshal(wire, decoded); err != nil {
		t.Fatal(err)
	}
	if got := decoded.BackupManga[0].Tracking[0].LibraryId; got != 99 {
		t.Errorf("library id = %d, want 99", got)
	}
}

func TestEncode_KeepsFieldsOtherAppsAddNextToTheOnesItWrites(t *testing.T) {
	forkField := protowire.AppendVarint(protowire.AppendTag(nil, 9000, protowire.VarintType), 7)
	tracking := &pb.BackupTracking{SyncId: 1}
	tracking.ProtoReflect().SetUnknown(forkField)
	library := &pb.Backup{BackupManga: []*pb.BackupManga{{Source: 1, Url: "/m", Tracking: []*pb.BackupTracking{tracking}}}}

	wire, err := Encode(library)
	if err != nil {
		t.Fatal(err)
	}

	if missing := missingRequiredFields(t, wire, backupDescriptor(), "Backup"); len(missing) > 0 {
		t.Errorf("missing: %v", missing)
	}
	decoded := &pb.Backup{}
	if err := proto.Unmarshal(wire, decoded); err != nil {
		t.Fatal(err)
	}
	if got := decoded.BackupManga[0].Tracking[0].ProtoReflect().GetUnknown(); !bytes.Equal(got, forkField) {
		t.Errorf("fork field after decoding = %x, want %x", got, forkField)
	}
	if got := tracking.ProtoReflect().GetUnknown(); !bytes.Equal(got, forkField) {
		t.Errorf("the caller's message was left changed: unknown = %x, want %x", got, forkField)
	}
}

func TestEncode_LeavesAMessageUsedTwiceAsItWas(t *testing.T) {
	shared := &pb.BackupChapter{Read: true}
	library := &pb.Backup{BackupManga: []*pb.BackupManga{
		{Source: 1, Url: "/a", Chapters: []*pb.BackupChapter{shared}},
		{Source: 1, Url: "/b", Chapters: []*pb.BackupChapter{shared}},
	}}

	if _, err := Encode(library); err != nil {
		t.Fatal(err)
	}

	if got := shared.ProtoReflect().GetUnknown(); len(got) != 0 {
		t.Errorf("the shared chapter was left changed: unknown = %x", got)
	}
}

func TestEncode_GivesTheSameBytesWhenRepeated(t *testing.T) {
	library := zeroValuedBackup()
	first, err := Encode(library)
	if err != nil {
		t.Fatal(err)
	}

	second, err := Encode(library)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(first, second) {
		t.Errorf("second encode differs: %d bytes, then %d", len(first), len(second))
	}
}

func TestEncode_LeavesNothingUnknownAfterDecoding(t *testing.T) {
	wire, err := Encode(zeroValuedBackup())
	if err != nil {
		t.Fatal(err)
	}

	decoded, err := Decode(wire, 1<<20)
	if err != nil {
		t.Fatal(err)
	}

	if !proto.Equal(decoded, zeroValuedBackup()) {
		t.Errorf("decoded library differs from the one encoded:\n got %v\nwant %v", decoded, zeroValuedBackup())
	}
}

func TestClientRequiredFields_NameScalarFieldsProto3LeavesOutAtZero(t *testing.T) {
	messages := (&pb.Backup{}).ProtoReflect().Descriptor().ParentFile().Messages()
	for name, numbers := range clientRequiredFields {
		desc := messages.ByName(name)
		if desc == nil {
			t.Errorf("%s is not a backup message", name)
			continue
		}
		for _, num := range numbers {
			fd := desc.Fields().ByNumber(num)
			switch {
			case fd == nil:
				t.Errorf("%s has no field %d", name, num)
			case fd.HasPresence() || fd.IsList() || fd.IsMap():
				t.Errorf("%s.%s is not left out at zero", name, fd.Name())
			case zeroFieldValue(fd) == nil:
				t.Errorf("%s.%s has a kind with no zero encoding here: %s", name, fd.Name(), fd.Kind())
			}
		}
	}
}
