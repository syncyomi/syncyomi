package harness

import (
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

const unmodelledRootField = 4242

func backupWithSettings() *pb.Backup {
	b := FixtureBackup("S35", 3, 4)
	b.BackupManga[0].History = []*pb.BackupHistory{{Url: "/e2e/S35/01/ch01", LastRead: 1}, {Url: "/e2e/S35/01/ch02", LastRead: 2}}
	b.BackupPreferences = []*pb.BackupPreference{{Key: "sync_client_host"}, {Key: "sync_client_api_key"}}
	b.BackupSourcePreferences = []*pb.BackupSourcePreferences{{SourceKey: "source_1"}}
	b.BackupExtensionStores = []*pb.BackupExtensionStore{{}}
	b.BackupSavedSearches = []*pb.BackupSavedSearch{{Name: "search"}}
	b.Deletions = []*pb.BackupDeletedItem{{Kind: "manga", Key: "k"}}
	b.ProtoReflect().SetUnknown(protowire.AppendVarint(protowire.AppendTag(nil, unmodelledRootField, protowire.VarintType), 7))
	return b
}

func TestStripBackupForRestore_DropsEverySettingsSection(t *testing.T) {
	b := backupWithSettings()

	stripped := mustStripBackupForRestore(t, b)

	encoded, err := backup.Encode(stripped)
	if err != nil {
		t.Fatal(err)
	}
	got, err := backup.Decode(encoded, backup.NoLimit)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(got.BackupPreferences); n != 0 {
		t.Errorf("%d app preferences survived", n)
	}
	if n := len(got.BackupSourcePreferences); n != 0 {
		t.Errorf("%d source preferences survived", n)
	}
	if n := len(got.BackupExtensionStores); n != 0 {
		t.Errorf("%d extension stores survived", n)
	}
	if n := len(got.BackupSavedSearches); n != 0 {
		t.Errorf("%d saved searches survived", n)
	}
	if n := len(got.Deletions); n != 0 {
		t.Errorf("%d deletions survived", n)
	}
	if unknown := got.ProtoReflect().GetUnknown(); len(unknown) != 0 {
		t.Errorf("%d bytes of unmodelled root fields survived", len(unknown))
	}
}

func TestStripBackupForRestore_KeepsMangaChaptersHistoryCategoriesAndSources(t *testing.T) {
	b := backupWithSettings()

	stripped := mustStripBackupForRestore(t, b)

	if got, want := len(stripped.BackupManga), 3; got != want {
		t.Errorf("manga = %d, want %d", got, want)
	}
	chapters, history := 0, 0
	for _, m := range stripped.BackupManga {
		chapters += len(m.Chapters)
		history += len(m.History)
	}
	if chapters != 12 || history != 2 {
		t.Errorf("chapters = %d and history = %d, want 12 and 2", chapters, history)
	}
	if got, want := len(stripped.BackupCategories), 1; got != want {
		t.Errorf("categories = %d, want %d", got, want)
	}
	if got, want := len(stripped.BackupSources), 1; got != want {
		t.Errorf("sources = %d, want %d", got, want)
	}
}

func TestStripBackupForRestore_LeavesTheInputUntouched(t *testing.T) {
	b := backupWithSettings()

	mustStripBackupForRestore(t, b)

	if len(b.BackupPreferences) != 2 || len(b.BackupSourcePreferences) != 1 || len(b.ProtoReflect().GetUnknown()) == 0 {
		t.Error("the input backup lost its settings sections")
	}
}

func mustStripBackupForRestore(t *testing.T, b *pb.Backup) *pb.Backup {
	t.Helper()
	stripped, err := StripBackupForRestore(b)
	if err != nil {
		t.Fatal(err)
	}
	return stripped
}

func withUnknownField(m proto.Message) {
	m.ProtoReflect().SetUnknown(protowire.AppendVarint(protowire.AppendTag(nil, unmodelledRootField, protowire.VarintType), 9))
}

func TestStripBackupForRestore_DropsUnmodelledFieldsAtEveryDepth(t *testing.T) {
	b := backupWithSettings()
	manga := b.BackupManga[0]
	manga.FlatMetadata = &pb.BackupFlatMetadata{}
	manga.Tracking = []*pb.BackupTracking{{}}
	for _, m := range []proto.Message{manga, manga.Chapters[0], manga.FlatMetadata, manga.History[0], manga.Tracking[0], b.BackupCategories[0], b.BackupSources[0]} {
		withUnknownField(m)
	}

	stripped := mustStripBackupForRestore(t, b)

	kept := stripped.BackupManga[0]
	tests := []struct {
		name string
		from proto.Message
	}{
		{"manga", kept},
		{"chapter", kept.Chapters[0]},
		{"flat metadata", kept.FlatMetadata},
		{"history entry", kept.History[0]},
		{"tracking entry", kept.Tracking[0]},
		{"category", stripped.BackupCategories[0]},
		{"source", stripped.BackupSources[0]},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if n := len(tc.from.ProtoReflect().GetUnknown()); n != 0 {
				t.Errorf("%d bytes of unmodelled fields survived", n)
			}
		})
	}
}

func TestStripBackupForRestore_SharesNothingWithTheInput(t *testing.T) {
	b := backupWithSettings()

	stripped := mustStripBackupForRestore(t, b)
	stripped.BackupManga[0].Title = "changed"
	stripped.BackupManga[0].Chapters[0].Name = "changed"

	if b.BackupManga[0].Title == "changed" || b.BackupManga[0].Chapters[0].Name == "changed" {
		t.Error("changing the stripped copy changed the input")
	}
}

func TestStripBackupForRestore_DropsCoverUrlsFromEveryManga(t *testing.T) {
	b := backupWithSettings()
	for _, m := range b.BackupManga {
		m.ThumbnailUrl = proto.String("https://covers.example/" + m.Title)
		m.CustomThumbnailUrl = proto.String("https://custom.example/" + m.Title)
	}

	stripped := mustStripBackupForRestore(t, b)

	for _, m := range stripped.BackupManga {
		if m.ThumbnailUrl != nil || m.CustomThumbnailUrl != nil {
			t.Errorf("%q kept a cover url: thumbnail %q, custom thumbnail %q", m.Title, m.GetThumbnailUrl(), m.GetCustomThumbnailUrl())
		}
	}
	for _, m := range b.BackupManga {
		if m.ThumbnailUrl == nil || m.CustomThumbnailUrl == nil {
			t.Errorf("the input manga %q lost a cover url", m.Title)
		}
	}
}
