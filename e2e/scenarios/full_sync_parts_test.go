//go:build e2e

package scenarios

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/e2e/harness"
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
)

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
	syncViaBroadcast(t, ctx, emuA, main)

	firstSync := partMergesSince(t, main, 0)
	if len(firstSync) == 0 {
		t.Skip("the TachiyomiSY under test sent its first sync of a 12,000 chapter library without parts; it has no full sync in parts")
	}
	if n := requireFullCoverage(t, firstSync); n < minPartsForLargeLibrary {
		t.Errorf("the first sync used %d parts, want at least %d for %d chapters", n, minPartsForLargeLibrary, partsChapters)
	}
	assertSnapshotSize(t, ctx, main, partsManga, partsChapters)
	awaitDeviceCounts(t, ctx, emuA, partsManga, partsChapters, time.Minute)

	suggested := suggestedPartsFor(t, ctx, main)
	seen := len(firstSync)
	resetApp(t, ctx, emuB, main)
	syncViaBroadcast(t, ctx, emuB, main)

	if n := requireFullCoverage(t, partMergesSince(t, main, seen)); n != suggested {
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

func TestS34_SuwayomiFullSyncInPartsAppliesDeviceRemovals(t *testing.T) {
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
	suwaSyncWithin(t, ctx, suwa, 5*time.Minute)
	suwaParts := partMergesSince(t, srv, 0)
	if len(suwaParts) == 0 {
		t.Skip("the Suwayomi under test synced a 12,000 chapter library without parts; it has no full sync in parts")
	}
	if n := requireFullCoverage(t, suwaParts); n != suggested {
		t.Errorf("suwayomi used %d parts, want the server's suggestion %d", n, suggested)
	}
	assertSuwaLibraryShape(t, ctx, suwa, partsManga, partsChaptersPerManga)
	assertSuwaTitles(t, ctx, suwa, harness.FixtureTitles(partsPrefix, partsManga))

	resetApp(t, ctx, emuA, srv)
	syncViaBroadcast(t, ctx, emuA, srv)
	awaitDeviceCounts(t, ctx, emuA, partsManga, partsChapters, partsRestoreWait)

	removed := harness.FixtureTitles(partsPrefix, 1)[0]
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

	assertSnapshotRemoved(t, ctx, srv, removed)
	snap, err := srv.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if names := categoryNames(snap.BackupCategories); slices.Contains(names, partsPrefix) {
		t.Errorf("server still has category %q after the device deleted it: %v", partsPrefix, names)
	}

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

func suggestedPartsFor(t *testing.T, ctx context.Context, srv *harness.SyncServer) int {
	t.Helper()
	caps, err := srv.Capabilities(ctx)
	if err != nil {
		t.Fatalf("capabilities: %v", err)
	}
	if caps.SuggestedParts < minPartsForLargeLibrary {
		t.Fatalf("the server suggests %d parts for %d chapters, want at least %d", caps.SuggestedParts, partsChapters, minPartsForLargeLibrary)
	}
	return caps.SuggestedParts
}

func partMergesSince(t *testing.T, srv *harness.SyncServer, seen int) []harness.PartMerge {
	t.Helper()
	merges, err := srv.PartMerges()
	if err != nil {
		t.Fatal(err)
	}
	if seen > len(merges) {
		t.Fatalf("the server log holds %d part merges, fewer than the %d already seen", len(merges), seen)
	}
	return merges[seen:]
}

func requireFullCoverage(t *testing.T, merges []harness.PartMerge) int {
	t.Helper()
	count, err := harness.PartCoverage(merges)
	if err != nil {
		t.Fatalf("part merges %v: %v", merges, err)
	}
	return count
}

func awaitDeviceCounts(t *testing.T, ctx context.Context, e *harness.Emulator, mangas, chapters int, timeout time.Duration) {
	t.Helper()
	what := fmt.Sprintf("%d manga and %d chapters", mangas, chapters)
	pollLiveDB(t, ctx, e, timeout, what, func(dbPath string) bool {
		db, err := harness.OpenAppDB(dbPath)
		if err != nil {
			return false
		}
		defer db.Close()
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
