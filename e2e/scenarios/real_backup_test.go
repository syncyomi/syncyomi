//go:build e2e

package scenarios

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/e2e/harness"
	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
)

const (
	realTestBudget        = 55 * time.Minute
	realRestoreWait       = 30 * time.Minute
	realDeviceCatchUpWait = 5 * time.Minute
	realSyncWait          = 20 * time.Minute
	realDeltaSyncWait     = 5 * time.Minute
	realCleanupWait       = 2 * time.Minute
	restorePollInterval   = 5 * time.Second
)

func TestS35_RealBackupFullSyncInParts(t *testing.T) {
	path := os.Getenv(realBackupEnv)
	if path == "" {
		t.Skipf("%s does not name a .tachibk file", realBackupEnv)
	}
	usePrivateScenarioDir(t)
	ctx, cancel := context.WithTimeout(context.Background(), realTestBudget)
	defer cancel()

	realBackup := readBackup(t, path)
	inBackup := harness.CountLibrary(realBackup)
	t.Logf("backup: %d manga (%d in the library), %d chapters (%d in the library), %d history entries, %d categories",
		len(realBackup.BackupManga), inBackup.Mangas, totalChapters(realBackup), inBackup.Chapters, inBackup.History, len(realBackup.BackupCategories))

	srv := startServer(t, mainPort)
	staged := stageStrippedBackup(t, realBackup)
	forgetRealLibraryOnExit(t, staged, emuA, emuB)
	harness.CollectPrefsOnFailure(t, artifactDir, emuA, emuB)
	if err := emuA.ResetApp(ctx, harness.SyncPrefs{}); err != nil {
		t.Fatalf("reset app on %s: %v", emuA.AVD, err)
	}

	restoredBefore, err := emuA.LastBackupRestoreNotification(ctx)
	if err != nil {
		t.Fatalf("read notifications on %s: %v", emuA.AVD, err)
	}
	restoreStart := time.Now()
	restoreBackupFile(t, ctx, emuA, staged)
	restored := awaitRestoreComplete(t, ctx, emuA, restoredBefore)
	if err := emuA.DeleteStagedBackup(ctx, staged); err != nil {
		t.Fatalf("delete the staged backup on %s: %v", emuA.AVD, err)
	}
	repoint(t, ctx, emuA, srv)
	t.Logf("device A restored in %s: %d library manga, %d library chapters, %d history entries (the backup holds %d, %d and %d)",
		time.Since(restoreStart).Round(time.Second), restored.Mangas, restored.Chapters, restored.History,
		inBackup.Mangas, inBackup.Chapters, inBackup.History)

	deviceA, wall := syncDeviceTimed(t, ctx, emuA, srv, realSyncWait)
	firstSync := partMergesOf(t, srv, deviceA)
	logSync(t, "device A first sync", wall, firstSync)
	uploaded := readDeviceCounts(t, ctx, emuA)
	suggested := suggestedParts(t, ctx, srv)
	t.Logf("the server suggests %d parts for the library device A uploaded", suggested)
	if partsRequired() && suggested < minPartsForLargeLibrary {
		t.Fatalf("the server suggests %d parts for %d library chapters, want at least %d with %s=1",
			suggested, uploaded.Chapters, minPartsForLargeLibrary, requirePartsEnv)
	}
	assertPartsUsed(t, firstSync, "device A", suggested)

	snap, err := srv.Snapshot(ctx)
	if err != nil {
		t.Fatalf("server snapshot: %v", err)
	}
	onServer := harness.CountLibrary(snap)
	t.Logf("server holds %d library manga, %d library chapters, %d history entries; device A holds %d, %d and %d",
		onServer.Mangas, onServer.Chapters, onServer.History, uploaded.Mangas, uploaded.Chapters, uploaded.History)
	if onServer.Mangas != uploaded.Mangas || onServer.Chapters != uploaded.Chapters {
		t.Errorf("server holds %d library manga and %d chapters, want the %d and %d device A uploaded",
			onServer.Mangas, onServer.Chapters, uploaded.Mangas, uploaded.Chapters)
	}

	resetApp(t, ctx, emuB, srv)
	deviceB, wall := syncDeviceTimed(t, ctx, emuB, srv, realSyncWait)
	if deviceB == deviceA {
		t.Fatalf("both emulators synced as device %q, so their merges cannot be told apart", deviceA)
	}
	pulled := partMergesOf(t, srv, deviceB)
	logSync(t, "device B first sync", wall, pulled)
	assertPartsMatchSuggestion(t, pulled, "device B", suggested)
	awaitDeviceLibrary(t, ctx, emuB, uploaded.Mangas, uploaded.Chapters)
	t.Logf("device B holds %+v", readDeviceCounts(t, ctx, emuB))

	t.Run("suwayomi", func(t *testing.T) { syncRealLibraryToSuwayomi(t, ctx, srv, snap, suggested) })

	mergesBefore := len(deviceMerges(t, srv, deviceA))
	_, wall = syncDeviceTimed(t, ctx, emuA, srv, realDeltaSyncWait)
	assertOneDeltaMergeSince(t, srv, deviceA, mergesBefore)
	t.Logf("device A sync with no changes took %s", wall.Round(time.Millisecond))
}

func syncRealLibraryToSuwayomi(t *testing.T, ctx context.Context, srv *harness.SyncServer, snap *pb.Backup, suggested int) {
	t.Helper()
	suwa := startSuwayomi(t, ctx, srv)
	merges := suwaSyncMerges(t, ctx, srv, suwa, realSyncWait)
	t.Logf("suwayomi first sync: %s", describeMerges(merges))
	assertPartsMatchSuggestion(t, merges, "suwayomi", suggested)
	assertSuwaChapterCountsMatch(t, ctx, suwa, snap)
}

func readBackup(t *testing.T, path string) *pb.Backup {
	t.Helper()
	b, err := harness.ReadFixture(path)
	if err != nil {
		t.Fatalf("decode the backup named by %s: %v", realBackupEnv, err)
	}
	return b
}

func totalChapters(b *pb.Backup) int {
	total := 0
	for _, m := range b.BackupManga {
		total += len(m.Chapters)
	}
	return total
}

func stageStrippedBackup(t *testing.T, b *pb.Backup) string {
	t.Helper()
	stripped, err := harness.StripBackupForRestore(b)
	if err != nil {
		t.Fatalf("strip the settings out of the backup: %v", err)
	}
	staged := filepath.Join(t.TempDir(), "library.tachibk")
	if err := harness.WriteFixture(staged, stripped); err != nil {
		t.Fatalf("write the stripped backup: %v", err)
	}
	return staged
}

func forgetRealLibraryOnExit(t *testing.T, staged string, emulators ...*harness.Emulator) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), realCleanupWait)
		defer cancel()
		for _, e := range emulators {
			if err := e.DeleteStagedBackup(ctx, staged); err != nil {
				t.Logf("delete the staged backup on %s: %v", e.AVD, err)
			}
			if err := e.ResetApp(ctx, harness.SyncPrefs{}); err != nil {
				t.Logf("clear the app on %s: %v", e.AVD, err)
			}
			if err := e.ClearLogcat(ctx); err != nil {
				t.Logf("clear the log buffer on %s: %v", e.AVD, err)
			}
		}
	})
}

func awaitRestoreComplete(t *testing.T, ctx context.Context, e *harness.Emulator, restoredBefore int64) harness.LibraryCounts {
	t.Helper()
	deadline := time.Now().Add(realRestoreWait)
	var previous harness.LibraryCounts
	reason := "no poll finished"
	loggedMissingNotification := false
	for ; ctx.Err() == nil && time.Now().Before(deadline); time.Sleep(restorePollInterval) {
		counts, err := pullDeviceCounts(t, ctx, e)
		if err != nil {
			reason = fmt.Sprintf("read the database: %v", err)
			continue
		}
		unchanged := counts == previous
		previous = counts
		if !unchanged {
			reason = fmt.Sprintf("counts still moving: %+v", counts)
			t.Logf("%s restore so far: %+v", e.AVD, counts)
			continue
		}
		if counts.Chapters == 0 {
			reason = "counts unchanged but the library holds no chapters"
			continue
		}
		restoredAt, err := e.LastBackupRestoreNotification(ctx)
		if err != nil {
			reason = fmt.Sprintf("read notifications: %v", err)
			continue
		}
		if restoredAt <= restoredBefore {
			reason = fmt.Sprintf("counts settled at %+v but the newest restore notification is at %d, not after %d", counts, restoredAt, restoredBefore)
			if !loggedMissingNotification {
				loggedMissingNotification = true
				t.Logf("%s: %s", e.AVD, reason)
			}
			continue
		}
		return counts
	}
	if err := ctx.Err(); err != nil {
		t.Fatalf("%s: stopped waiting for the restore: %v; last state: %s", e.AVD, err, reason)
	}
	t.Fatalf("%s: the restore did not complete within %s; last state: %s", e.AVD, realRestoreWait, reason)
	return harness.LibraryCounts{}
}

func awaitDeviceLibrary(t *testing.T, ctx context.Context, e *harness.Emulator, mangas, chapters int) {
	t.Helper()
	pollAppDB(t, ctx, e, realDeviceCatchUpWait, "the library to reach the expected counts", func(db *sql.DB) bool {
		counts, err := harness.ReadLibraryCounts(db)
		return err == nil && counts.Mangas == mangas && counts.Chapters == chapters
	})
}

func readDeviceCounts(t *testing.T, ctx context.Context, e *harness.Emulator) harness.LibraryCounts {
	t.Helper()
	counts, err := pullDeviceCounts(t, ctx, e)
	if err != nil {
		t.Fatalf("read the %s library counts: %v", e.AVD, err)
	}
	return counts
}

func pullDeviceCounts(t *testing.T, ctx context.Context, e *harness.Emulator) (harness.LibraryCounts, error) {
	t.Helper()
	var counts harness.LibraryCounts
	err := readAppDB(t, ctx, e, true, func(db *sql.DB) error {
		var err error
		counts, err = harness.ReadLibraryCounts(db)
		return err
	})
	return counts, err
}

func syncDeviceTimed(t *testing.T, ctx context.Context, e *harness.Emulator, srv *harness.SyncServer, timeout time.Duration) (string, time.Duration) {
	t.Helper()
	start := time.Now()
	device := syncViaBroadcastWithin(t, ctx, e, srv, timeout)
	return device, time.Since(start)
}

func logSync(t *testing.T, who string, wall time.Duration, merges []harness.PartMerge) {
	t.Helper()
	t.Logf("%s: %s, %s", who, wall.Round(time.Second), describeMerges(merges))
}

func describeMerges(merges []harness.PartMerge) string {
	slowest := "n/a"
	if total, known := harness.SlowestMerge(merges); known {
		slowest = total.Round(time.Millisecond).String()
	}
	return fmt.Sprintf("%d part merges, slowest merge %s", len(merges), slowest)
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
	if n < minPartsForLargeLibrary {
		t.Fatalf("%s used %d parts, want at least %d", who, n, minPartsForLargeLibrary)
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

func deviceMerges(t *testing.T, srv *harness.SyncServer, device string) []harness.Merge {
	t.Helper()
	merges, err := srv.Merges()
	if err != nil {
		t.Fatal(err)
	}
	return harness.MergesOf(merges, device)
}

func assertOneDeltaMergeSince(t *testing.T, srv *harness.SyncServer, device string, before int) {
	t.Helper()
	merges := deviceMerges(t, srv, device)
	if before > len(merges) {
		t.Fatalf("the server log holds %d merges of the device, fewer than the %d seen before", len(merges), before)
	}
	added := merges[before:]
	if len(added) != 1 {
		t.Fatalf("the sync with no changes sent %d merges, want one", len(added))
	}
	if added[0].Full {
		t.Errorf("the sync with no changes was a full sync, want a delta")
	}
}

func assertSuwaChapterCountsMatch(t *testing.T, ctx context.Context, suwa *harness.Suwayomi, snap *pb.Backup) {
	t.Helper()
	if n := suwa.OOMCount(); n != 0 {
		t.Fatalf("suwayomi logged OutOfMemoryError %d times (log: %s)", n, suwa.LogPath)
	}
	library, err := suwa.Library(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]int, 0, len(library))
	chapters := 0
	for _, m := range library {
		got = append(got, len(m.ChapterIDs))
		chapters += len(m.ChapterIDs)
	}
	slices.Sort(got)
	want := snapshotChapterCounts(snap)
	onServer := harness.CountLibrary(snap)
	t.Logf("suwayomi holds %d library manga and %d chapters; the server snapshot %d and %d", len(got), chapters, onServer.Mangas, onServer.Chapters)
	if !slices.Equal(got, want) {
		t.Errorf("suwayomi per-manga chapter counts differ from the server snapshot's (%d manga against %d)", len(got), len(want))
	}
}

func snapshotChapterCounts(snap *pb.Backup) []int {
	var counts []int
	for _, m := range snap.BackupManga {
		if backup.IsFavorite(m) {
			counts = append(counts, len(m.Chapters))
		}
	}
	slices.Sort(counts)
	return counts
}
