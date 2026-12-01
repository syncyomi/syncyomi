//go:build e2e

package scenarios

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/e2e/harness"
	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
)

const (
	partsPrefix             = "E2E Parts"
	partsManga              = 400
	partsChaptersPerManga   = 30
	partsChapters           = partsManga * partsChaptersPerManga
	minPartsForLargeLibrary = 2
	partsRestoreWait        = 10 * time.Minute
	partsFeature            = "parts"
	requirePartsEnv         = "E2E_REQUIRE_PARTS"
)

func firstListedManga(b *pb.Backup) *pb.BackupManga {
	return slices.MaxFunc(b.BackupManga, func(x, y *pb.BackupManga) int {
		return strings.Compare(x.Title, y.Title)
	})
}

func partsFixture() *pb.Backup {
	return harness.FixtureBackup(partsPrefix, partsManga, partsChaptersPerManga)
}

func TestS33_DevicesFullSyncInParts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	stage := startServer(t, stagePortA)
	main := startServer(t, mainPort)
	harness.CollectOnFailure(t, artifactDir, main, emuA, emuB)
	requirePartsFeature(t, ctx, main)

	seed := harness.NewSyntheticClient(stage, "e2e-s33-seed")
	if _, err := seed.Merge(ctx, partsFixture(), harness.MergeOptions{Full: true}); err != nil {
		t.Fatalf("seed staging: %v", err)
	}
	resetApp(t, ctx, emuA, stage)
	syncViaBroadcast(t, ctx, emuA, stage)
	awaitDeviceCounts(t, ctx, emuA, partsManga, partsChapters, partsRestoreWait)

	repoint(t, ctx, emuA, main)
	deviceA := syncViaBroadcast(t, ctx, emuA, main)

	firstSync := partMergesOf(t, main, deviceA)
	requirePartsClient(t, firstSync, "the TachiyomiSY under test, on its first sync of a 12,000 chapter library")
	if n := requireFullCoverage(t, firstSync); n < minPartsForLargeLibrary {
		t.Errorf("the first sync used %d parts, want at least %d for %d chapters", n, minPartsForLargeLibrary, partsChapters)
	}
	assertSnapshotSize(t, ctx, main, partsManga, partsChapters)
	awaitDeviceCounts(t, ctx, emuA, partsManga, partsChapters, time.Minute)

	suggested := suggestedPartsFor(t, ctx, main)
	resetApp(t, ctx, emuB, main)
	deviceB := syncViaBroadcast(t, ctx, emuB, main)
	requireDistinctDevices(t, deviceA, deviceB)

	if n := requireFullCoverage(t, partMergesOf(t, main, deviceB)); n != suggested {
		t.Errorf("the empty device used %d parts, want the server's suggestion %d", n, suggested)
	}
	awaitDeviceCounts(t, ctx, emuB, partsManga, partsChapters, partsRestoreWait)
	titles, err := libraryTitles(t, ctx, emuB)
	if err != nil {
		t.Fatalf("read %s library: %v", emuB.AVD, err)
	}
	if want := harness.FixtureTitles(partsPrefix, partsManga); !sameStringSet(titles, want) {
		t.Errorf("%s library has %d titles, want the %d of the first device", emuB.AVD, len(titles), len(want))
	}
}

func TestS34_SuwayomiFullSyncInParts(t *testing.T) {
	suwayomiJar(t)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	srv := startServer(t, mainPort)
	harness.CollectOnFailure(t, artifactDir, srv, emuA)
	requirePartsFeature(t, ctx, srv)
	seed := harness.NewSyntheticClient(srv, "e2e-s34-seed")
	if _, err := seed.Merge(ctx, partsFixture(), harness.MergeOptions{Full: true}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	suggested := suggestedPartsFor(t, ctx, srv)

	suwa := startSuwayomi(t, ctx, srv)
	suwaParts := suwaSyncMerges(t, ctx, srv, suwa, 5*time.Minute)
	assertPartsMatchSuggestion(t, suwaParts, "suwayomi", suggested)
	assertSuwaLibraryShape(t, ctx, suwa, partsManga, partsChaptersPerManga)
	assertSuwaTitles(t, ctx, suwa, harness.FixtureTitles(partsPrefix, partsManga))

	resetApp(t, ctx, emuA, srv)
	syncViaBroadcast(t, ctx, emuA, srv)
	awaitDeviceCounts(t, ctx, emuA, partsManga, partsChapters, partsRestoreWait)

	watcher := harness.NewSyntheticClient(srv, "e2e-s34-watcher")
	watcher.Cursor = serverSeq(t, ctx, srv)

	removedManga := firstListedManga(partsFixture())
	removed := removedManga.Title
	if err := emuA.RunFlow(ctx, harness.FlowPath("remove_from_library.yaml"), artifactDir,
		map[string]string{"TITLE": removed}); err != nil {
		t.Fatalf("remove_from_library flow: %v", err)
	}
	awaitLibrary(t, ctx, emuA, partsManga-1)
	if err := emuA.RunFlow(ctx, harness.FlowPath("delete_category.yaml"), artifactDir,
		map[string]string{"INDEX": "0", "NAME": partsPrefix}); err != nil {
		t.Fatalf("delete_category flow: %v", err)
	}
	awaitCategoryGone(t, ctx, emuA, partsPrefix)
	syncViaBroadcast(t, ctx, emuA, srv)

	assertDeviceRemovalsInDelta(t, peerDelta(t, ctx, watcher), removedManga)

	suwaSync(t, ctx, suwa)
	wantTitles := slices.DeleteFunc(harness.FixtureTitles(partsPrefix, partsManga), func(title string) bool { return title == removed })
	assertSuwaTitles(t, ctx, suwa, wantTitles)
	categories, err := suwa.CategoryNames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(categories, partsPrefix) {
		t.Errorf("suwayomi still has category %q after the device deleted it: %v", partsPrefix, categories)
	}
}

func assertDeviceRemovalsInDelta(t *testing.T, delta *pb.Backup, removed *pb.BackupManga) {
	t.Helper()
	requireDeletion(t, delta, "category", fmt.Sprintf("uid:%d", harness.FixtureCategoryUID(partsPrefix)))
	if m := mangaByTitle(delta, removed.Title); m != nil {
		if backup.IsFavorite(m) {
			t.Errorf("the delta carries %q still in the library, want it removed", removed.Title)
		}
		return
	}
	requireDeletion(t, delta, "manga", backup.MangaKey(removed.Source, removed.Url))
}

func requireDistinctDevices(t *testing.T, a, b string) {
	t.Helper()
	if a == b {
		t.Fatalf("both emulators synced as device %q, so their merges cannot be told apart", a)
	}
}

func requirePartsFeature(t *testing.T, ctx context.Context, srv *harness.SyncServer) {
	t.Helper()
	caps, err := srv.Capabilities(ctx)
	if err != nil {
		t.Fatalf("capabilities: %v", err)
	}
	if !caps.HasFeature(partsFeature) {
		t.Fatalf("the server advertises features %v, want %q", caps.Features, partsFeature)
	}
}

func suggestedParts(t *testing.T, ctx context.Context, srv *harness.SyncServer) int {
	t.Helper()
	caps, err := srv.Capabilities(ctx)
	if err != nil {
		t.Fatalf("capabilities: %v", err)
	}
	return caps.SuggestedParts
}

func suggestedPartsFor(t *testing.T, ctx context.Context, srv *harness.SyncServer) int {
	t.Helper()
	suggested := suggestedParts(t, ctx, srv)
	if suggested < minPartsForLargeLibrary {
		t.Fatalf("the server suggests %d parts for %d chapters, want at least %d", suggested, partsChapters, minPartsForLargeLibrary)
	}
	return suggested
}

func suwaSyncMerges(t *testing.T, ctx context.Context, srv *harness.SyncServer, suwa *harness.Suwayomi, timeout time.Duration) []harness.PartMerge {
	t.Helper()
	start := time.Now()
	suwaSyncWithin(t, ctx, suwa, timeout)
	device, err := srv.WaitForDeviceSync(ctx, start, serverSeenWait)
	if err != nil {
		t.Fatalf("suwayomi synced but the server saw no device: %v", err)
	}
	return partMergesOf(t, srv, device.DeviceID)
}

func partMergesOf(t *testing.T, srv *harness.SyncServer, device string) []harness.PartMerge {
	t.Helper()
	merges, err := srv.PartMerges()
	if err != nil {
		t.Fatal(err)
	}
	return harness.PartMergesOf(merges, device)
}

func partsRequired() bool {
	return os.Getenv(requirePartsEnv) == "1"
}

func requirePartsClient(t *testing.T, merges []harness.PartMerge, who string) {
	t.Helper()
	if len(merges) > 0 {
		return
	}
	if partsRequired() {
		t.Fatalf("%s sent no part merge, and %s=1 says its build has full sync in parts", who, requirePartsEnv)
	}
	t.Skipf("%s sent no part merge: its build has no full sync in parts (set %s=1 to fail instead)", who, requirePartsEnv)
}

func requireFullCoverage(t *testing.T, merges []harness.PartMerge) int {
	t.Helper()
	count, err := harness.PartCoverage(merges)
	if err != nil {
		t.Fatalf("part merges %v: %v", merges, err)
	}
	return count
}

func assertPartsUsed(t *testing.T, merges []harness.PartMerge, who string, suggested int) int {
	t.Helper()
	if suggested < minPartsForLargeLibrary {
		if len(merges) == 0 {
			return 0
		}
		return requireFullCoverage(t, merges)
	}
	requirePartsClient(t, merges, fmt.Sprintf("%s, on a library the server suggests %d parts for", who, suggested))
	n := requireFullCoverage(t, merges)
	if n < suggested {
		t.Fatalf("%s used %d parts, want at least the server's suggestion %d", who, n, suggested)
	}
	return n
}

func assertPartsMatchSuggestion(t *testing.T, merges []harness.PartMerge, who string, suggested int) {
	t.Helper()
	n := assertPartsUsed(t, merges, who, suggested)
	if suggested >= minPartsForLargeLibrary && n != suggested {
		t.Errorf("%s used %d parts, want the server's suggestion %d", who, n, suggested)
	}
}

func awaitDeviceCounts(t *testing.T, ctx context.Context, e *harness.Emulator, mangas, chapters int, timeout time.Duration) {
	t.Helper()
	what := fmt.Sprintf("%d manga and %d chapters", mangas, chapters)
	pollAppDB(t, ctx, e, timeout, what, func(db *sql.DB) bool {
		gotMangas, gotChapters, _, err := harness.TableCounts(db)
		return err == nil && gotMangas == mangas && gotChapters == chapters
	})
}

func assertSuwaTitles(t *testing.T, ctx context.Context, suwa *harness.Suwayomi, want []string) {
	t.Helper()
	got, err := suwa.LibraryTitles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !sameStringSet(got, want) {
		t.Fatalf("suwayomi library has %d titles, want the %d expected ones", len(got), len(want))
	}
}
