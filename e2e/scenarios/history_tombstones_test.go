//go:build e2e

package scenarios

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/e2e/harness"
	"github.com/SyncYomi/SyncYomi/internal/backup"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
)

func TestS31_DeviceHistoryTombstoneReachesPeer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()

	srv := startServer(t, mainPort)
	harness.CollectOnFailure(t, artifactDir, srv, emuA, emuB)
	pairBoth(t, ctx, srv)

	readAt := time.Now().Add(-time.Hour).Truncate(time.Second).UnixMilli()
	staged := historyOnly(t, ctx, srv, stateTitle, stateChapterURL, readAt)
	if _, err := harness.NewSyntheticClient(srv, "e2e-history-seed").Merge(ctx, staged, harness.MergeOptions{}); err != nil {
		t.Fatalf("history merge: %v", err)
	}
	for _, e := range []*harness.Emulator{emuA, emuB} {
		syncViaBroadcast(t, ctx, e, srv)
		awaitLastReadAt(t, ctx, e, stateTitle, stateChapterURL, readAt)
	}

	peer := harness.NewSyntheticClient(srv, "e2e-history-peer")
	peerDelta(t, ctx, peer)
	histKey := backup.HistoryKey(backup.MangaKey(harness.FixtureSource, "/e2e/E2E Alpha/01"), stateChapterURL)

	if err := emuA.RunFlow(ctx, harness.FlowPath("mark_read.yaml"), artifactDir,
		map[string]string{"TITLE": stateTitle}); err != nil {
		t.Fatalf("mark_read flow: %v", err)
	}
	awaitReadCount(t, ctx, emuA, stateTitle, fixtureAChapters)
	before := deviceStateNow(t, ctx, emuA, stateTitle)
	if before.readCount != fixtureAChapters {
		t.Fatalf("A has %d read chapters of %q before the clear, want the %d mark_read.yaml marks",
			before.readCount, stateTitle, fixtureAChapters)
	}

	if err := emuA.RunFlow(ctx, harness.FlowPath("clear_history.yaml"), artifactDir, nil); err != nil {
		t.Fatalf("clear_history flow: %v", err)
	}
	queuedAt := awaitQueuedHistory(t, ctx, emuA, stateChapterURL)

	for deadline := time.Now().Add(5 * time.Second); time.Now().Unix() <= queuedAt && time.Now().Before(deadline); {
		time.Sleep(100 * time.Millisecond)
	}
	syncStarted := time.Now().Unix()
	skewAhead := queuedAt >= syncStarted
	if skewAhead {
		t.Logf("%s: the device clock is %ds ahead of this host, comparing the tombstone time clamped", emuA.AVD, queuedAt-syncStarted)
	}
	syncViaBroadcast(t, ctx, emuA, srv)

	requireNoHistoryURL(t, snapshotNow(t, ctx, srv), stateTitle, stateChapterURL)
	delta := peerDelta(t, ctx, peer)
	queued := deletionsOfKind(delta, "history")
	if len(queued) != 1 {
		t.Fatalf("the peer delta carries %d history tombstones, want exactly the one A queued: %v",
			len(queued), delta.Deletions)
	}
	if got := queued[0].Key; got != histKey {
		t.Errorf("the peer delta's history tombstone keys %q, want the chapter key %q", got, histKey)
	}
	if serverAt := queued[0].At; skewAhead {
		if serverAt <= 0 || serverAt > queuedAt {
			t.Errorf("the peer delta's history tombstone carries at = %d, want the action time %d the client queued, clamped to the server's clock",
				serverAt, queuedAt)
		}
	} else if serverAt != queuedAt {
		t.Errorf("the peer delta's history tombstone carries at = %d, want the %d the client queued with the removal: a receipt stamp lands after it and would not match",
			serverAt, queuedAt)
	}
	awaitQueueCleared(t, ctx, emuA, stateChapterURL)
	after := deviceStateNow(t, ctx, emuA, stateTitle)
	if len(after.titles) != fixtureAManga {
		t.Errorf("clearing history changed A's library: %d entries, want %d: %v",
			len(after.titles), fixtureAManga, after.titles)
	}
	if after.readCount != before.readCount {
		t.Errorf("clearing history unmarked chapters of %q: %d read before, %d after, want unchanged",
			stateTitle, before.readCount, after.readCount)
	}

	syncViaBroadcast(t, ctx, emuB, srv)
	awaitHistoryGone(t, ctx, emuB, stateTitle, stateChapterURL)

	stale := historyOnly(t, ctx, srv, stateTitle, stateChapterURL, readAt)
	if _, err := harness.NewSyntheticClient(srv, "e2e-history-stale").Merge(ctx, stale, harness.MergeOptions{}); err != nil {
		t.Fatalf("stale history merge: %v", err)
	}
	requireNoHistoryURL(t, snapshotNow(t, ctx, srv), stateTitle, stateChapterURL)
	for _, e := range []*harness.Emulator{emuA, emuB, emuA, emuB} {
		syncViaBroadcast(t, ctx, e, srv)
		awaitHistoryGone(t, ctx, e, stateTitle, stateChapterURL)
	}
	requireNoHistoryURL(t, snapshotNow(t, ctx, srv), stateTitle, stateChapterURL)

	const (
		secondTitle = "E2E Alpha 02"
		secondURL   = "/e2e/E2E Alpha/02/ch01"
	)
	secondReadAt := time.Now().Add(-30 * time.Minute).Truncate(time.Second).UnixMilli()
	secondKey := backup.HistoryKey(backup.MangaKey(harness.FixtureSource, "/e2e/E2E Alpha/02"), secondURL)
	second := historyOnly(t, ctx, srv, secondTitle, secondURL, secondReadAt)
	if _, err := harness.NewSyntheticClient(srv, "e2e-history-second").Merge(ctx, second, harness.MergeOptions{}); err != nil {
		t.Fatalf("second history merge: %v", err)
	}
	for _, e := range []*harness.Emulator{emuA, emuB} {
		syncViaBroadcast(t, ctx, e, srv)
		awaitLastReadAt(t, ctx, e, secondTitle, secondURL, secondReadAt)
	}
	for _, e := range []*harness.Emulator{emuB, emuA} {
		if err := e.RunFlow(ctx, harness.FlowPath("clear_history.yaml"), artifactDir, nil); err != nil {
			t.Fatalf("clear_history flow on %s: %v", e.AVD, err)
		}
		awaitQueuedHistory(t, ctx, e, secondURL)
	}

	watchBeforeB := harness.NewSyntheticClient(srv, "e2e-history-second-before-b")
	peerDelta(t, ctx, watchBeforeB)
	syncViaBroadcast(t, ctx, emuB, srv)
	requireNoHistoryURL(t, snapshotNow(t, ctx, srv), secondTitle, secondURL)
	applied := deltaDeletion(t, peerDelta(t, ctx, watchBeforeB), "history", secondKey)
	if applied.Seq <= 0 || applied.At <= 0 {
		t.Fatalf("the tombstone B applied carries seq %d at %d, want both recorded: the decline check needs them",
			applied.Seq, applied.At)
	}

	watchBeforeA := harness.NewSyntheticClient(srv, "e2e-history-second-before-a")
	peerDelta(t, ctx, watchBeforeA)

	syncViaBroadcast(t, ctx, emuA, srv)
	requireNoHistoryURL(t, snapshotNow(t, ctx, srv), secondTitle, secondURL)
	requireNoDeletion(t, peerDelta(t, ctx, watchBeforeA), "history", secondKey)
	requireNoDeletion(t, peerDelta(t, ctx, watchBeforeB), "history", secondKey)
	awaitQueueCleared(t, ctx, emuA, secondURL)
	for _, e := range []*harness.Emulator{emuA, emuB} {
		awaitHistoryGone(t, ctx, e, secondTitle, secondURL)
	}
	syncViaBroadcast(t, ctx, emuA, srv)
	awaitQueueCleared(t, ctx, emuA, secondURL)
}

func TestS32_TombstoneSecondGranularity(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()

	srv := startServer(t, mainPort)
	harness.CollectOnFailure(t, artifactDir, srv, emuA, emuB)
	pairBoth(t, ctx, srv)

	t0 := time.Now().Add(-time.Hour).Unix()
	readAt := t0*1000 + 900
	seeder := harness.NewSyntheticClient(srv, "e2e-granularity")
	staged := historyOnly(t, ctx, srv, stateTitle, stateChapterURL, readAt)
	if _, err := seeder.Merge(ctx, staged, harness.MergeOptions{}); err != nil {
		t.Fatalf("history merge: %v", err)
	}
	syncViaBroadcast(t, ctx, emuA, srv)
	awaitLastReadAt(t, ctx, emuA, stateTitle, stateChapterURL, readAt)

	histKey := backup.HistoryKey(backup.MangaKey(harness.FixtureSource, "/e2e/E2E Alpha/01"), stateChapterURL)
	requireAppliedDeletion(t, ctx, srv, seeder, "a deletion at the second the read falls inside",
		harness.DeletionsOptions{Items: []harness.DeletionItem{{Kind: "history", Key: histKey, At: t0}}})

	syncViaBroadcast(t, ctx, emuA, srv)
	awaitHistoryGone(t, ctx, emuA, stateTitle, stateChapterURL)

	const (
		newerTitle = "E2E Alpha 02"
		newerURL   = "/e2e/E2E Alpha/02/ch01"
	)
	newerAt := (t0 + 120) * 1000
	newerKey := backup.HistoryKey(backup.MangaKey(harness.FixtureSource, "/e2e/E2E Alpha/02"), newerURL)
	newer := historyOnly(t, ctx, srv, newerTitle, newerURL, newerAt)
	if _, err := seeder.Merge(ctx, newer, harness.MergeOptions{}); err != nil {
		t.Fatalf("newer history merge: %v", err)
	}
	for _, e := range []*harness.Emulator{emuA, emuB} {
		syncViaBroadcast(t, ctx, e, srv)
		awaitLastReadAt(t, ctx, e, newerTitle, newerURL, newerAt)
	}

	watcher := harness.NewSyntheticClient(srv, "e2e-granularity-watch")
	peerDelta(t, ctx, watcher)
	requireDeclinedDeletion(t, ctx, srv, seeder, "a deletion older than the newer read",
		harness.DeletionsOptions{Items: []harness.DeletionItem{{Kind: "history", Key: newerKey, At: t0}}})
	if got := snapshotLastRead(snapshotNow(t, ctx, srv), newerTitle, newerURL); got != newerAt {
		t.Errorf("the declined deletion dropped the newer read: server last read = %d, want %d", got, newerAt)
	}
	requireNoDeletion(t, peerDelta(t, ctx, watcher), "history", newerKey)
	live := serverRender(t, ctx, srv, "e2e-granularity-render")
	if urls := historyURLs(requireManga(t, live, newerTitle)); !slices.Contains(urls, newerURL) {
		t.Errorf("the declined deletion left the server without the live read %s: %v", newerURL, urls)
	}
	for _, e := range []*harness.Emulator{emuA, emuB} {
		syncViaBroadcast(t, ctx, e, srv)
		awaitLastReadAt(t, ctx, e, newerTitle, newerURL, newerAt)
	}
}

type deviceState struct {
	titles    []string
	readCount int
}

func deviceStateNow(t *testing.T, ctx context.Context, e *harness.Emulator, title string) deviceState {
	t.Helper()
	dbPath, err := e.PullAppDB(ctx, filepath.Join(artifactDir, harness.SanitizeName(t.Name()), "db-"+e.AVD))
	if err != nil {
		t.Fatalf("pull %s database: %v", e.AVD, err)
	}
	db, err := harness.OpenAppDB(dbPath)
	if err != nil {
		t.Fatalf("open %s database: %v", e.AVD, err)
	}
	defer db.Close()
	titles, err := harness.LibraryTitles(db)
	if err != nil {
		t.Fatalf("read %s library: %v", e.AVD, err)
	}
	read, err := harness.ReadChapterCount(db, title)
	if err != nil {
		t.Fatalf("read %s read count of %q: %v", e.AVD, title, err)
	}
	return deviceState{titles: titles, readCount: read}
}

func requireNoHistoryURL(t *testing.T, b *pb.Backup, title, chapterURL string) {
	t.Helper()
	if urls := historyURLs(requireManga(t, b, title)); slices.Contains(urls, chapterURL) {
		t.Errorf("%q still carries the history entry %s: %v", title, chapterURL, urls)
	}
}

func awaitHistoryGone(t *testing.T, ctx context.Context, e *harness.Emulator, title, chapterURL string) {
	t.Helper()
	awaitLastReadAt(t, ctx, e, title, chapterURL, 0)
}

func pendingHistoryRemoval(e *harness.Emulator, dbPath, chapterURL string) (removedAtMs int64, queued bool, err error) {
	db, err := harness.OpenAppDB(dbPath)
	if err != nil {
		return 0, false, fmt.Errorf("open %s database: %w", e.AVD, err)
	}
	defer db.Close()
	return harness.PendingHistoryRemoval(db, chapterURL)
}

func awaitQueuedHistory(t *testing.T, ctx context.Context, e *harness.Emulator, chapterURL string) int64 {
	t.Helper()
	var removedAtMs int64
	pollLiveDB(t, ctx, e, 60*time.Second, "queued history tombstone of "+chapterURL, func(dbPath string) bool {
		at, queued, err := pendingHistoryRemoval(e, dbPath, chapterURL)
		if err != nil {
			t.Logf("%s: %v", e.AVD, err)
			return false
		}
		removedAtMs = at
		return queued && at > 0
	})
	return time.UnixMilli(removedAtMs).Unix()
}

func awaitQueueCleared(t *testing.T, ctx context.Context, e *harness.Emulator, chapterURL string) {
	t.Helper()
	pollLiveDB(t, ctx, e, 30*time.Second, "acknowledged history tombstone of "+chapterURL+" leaving the queue", func(dbPath string) bool {
		_, queued, err := pendingHistoryRemoval(e, dbPath, chapterURL)
		if err != nil {
			t.Logf("%s: %v", e.AVD, err)
			return false
		}
		return !queued
	})
}
