//go:build e2e

package scenarios

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/e2e/harness"
	"github.com/SyncYomi/SyncYomi/internal/backup/pb"
)

const requireItemsEnv = "E2E_REQUIRE_ITEMS"

type wantSourceCategory struct {
	Name    string
	Sources []int64
}

func TestS36_SourceCategoriesAsItems(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Minute)
	defer cancel()

	srv := startServer(t, mainPort)
	harness.CollectOnFailure(t, artifactDir, srv, emuA, emuB)
	pairBoth(t, ctx, srv)
	if !hasSourceCategoryTable(t, ctx, emuA) {
		skipWithoutItems(t, "TachiyomiSY keeps no source category table")
	}

	t.Log("step 1: A creates Alpha and Beta, puts Local source in Alpha")
	createSourceCategory(t, ctx, emuA, "Alpha")
	createSourceCategory(t, ctx, emuA, "Beta")
	assignSource(t, ctx, emuA, "Local source", "Alpha")
	requireSourceCategories(t, ctx, emuA, []wantSourceCategory{{"Alpha", []int64{harness.LocalSourceID}}, {"Beta", nil}})
	syncViaBroadcast(t, ctx, emuA, srv)
	snap := snapshotNow(t, ctx, srv)
	if len(snap.Items) == 0 {
		skipWithoutItems(t, "TachiyomiSY uploaded no items")
	}
	if got := len(itemsOfKind(snap, harness.SourceCategoryKind)); got != 2 {
		t.Fatalf("server holds %d %s items after A's sync, want 2: %v", got, harness.SourceCategoryKind, itemKeys(snap))
	}
	wantOrderItems := 1
	if harness.SourceCategoriesInUIDOrder(readSourceCategories(t, ctx, emuA)) {
		wantOrderItems = 0
	}
	if got := len(itemsOfKind(snap, harness.SourceCategoryOrderKind)); got != wantOrderItems {
		t.Errorf("server holds %d %s items after A's sync, want %d: %v", got, harness.SourceCategoryOrderKind, wantOrderItems, itemKeys(snap))
	}
	syncViaBroadcast(t, ctx, emuB, srv)
	requireSourceCategories(t, ctx, emuB, []wantSourceCategory{{"Alpha", []int64{harness.LocalSourceID}}, {"Beta", nil}})

	t.Log("step 2: B renames Beta to Gamma")
	renameSourceCategory(t, ctx, emuB, "Beta", "Gamma")
	requireSourceCategories(t, ctx, emuB, []wantSourceCategory{{"Alpha", []int64{harness.LocalSourceID}}, {"Gamma", nil}})
	syncViaBroadcast(t, ctx, emuB, srv)
	syncViaBroadcast(t, ctx, emuA, srv)
	requireSourceCategories(t, ctx, emuA, []wantSourceCategory{{"Alpha", []int64{harness.LocalSourceID}}, {"Gamma", nil}})

	t.Log("step 3: A moves Gamma above Alpha")
	moveSecondSourceCategoryUp(t, ctx, emuA, "Gamma")
	afterMove := []wantSourceCategory{{"Gamma", nil}, {"Alpha", []int64{harness.LocalSourceID}}}
	requireSourceCategories(t, ctx, emuA, afterMove)
	syncViaBroadcast(t, ctx, emuA, srv)
	syncViaBroadcast(t, ctx, emuB, srv)
	requireSourceCategories(t, ctx, emuB, afterMove)
	syncViaBroadcast(t, ctx, emuB, srv)
	requireSourceCategories(t, ctx, emuB, afterMove)
	syncViaBroadcast(t, ctx, emuA, srv)
	requireSourceCategories(t, ctx, emuA, afterMove)

	t.Log("step 4: B deletes Alpha")
	alpha := sourceCategoryByName(t, ctx, emuB, "Alpha")
	alphaKey := fmt.Sprintf("uid:%d", alpha.UID)
	peer := harness.NewSyntheticClient(srv, "e2e-items-peer")
	if _, err := peer.Merge(ctx, nil, harness.MergeOptions{}); err != nil {
		t.Fatalf("peer initial merge: %v", err)
	}
	deleteSourceCategory(t, ctx, emuB, 1, "Alpha")
	onlyGamma := []wantSourceCategory{{"Gamma", nil}}
	requireSourceCategories(t, ctx, emuB, onlyGamma)
	syncViaBroadcast(t, ctx, emuB, srv)
	requireDeletion(t, peerDelta(t, ctx, peer), harness.SourceCategoryKind, alphaKey)
	if hasItem(snapshotNow(t, ctx, srv), harness.SourceCategoryKind, alphaKey) {
		t.Errorf("server snapshot still lists the deleted item %s", alphaKey)
	}
	syncViaBroadcast(t, ctx, emuA, srv)
	requireSourceCategories(t, ctx, emuA, onlyGamma)
	syncViaBroadcast(t, ctx, emuA, srv)
	requireSourceCategories(t, ctx, emuA, onlyGamma)
	syncViaBroadcast(t, ctx, emuA, srv)
	requireSourceCategories(t, ctx, emuA, onlyGamma)
	syncViaBroadcast(t, ctx, emuB, srv)
	requireSourceCategories(t, ctx, emuB, onlyGamma)
	if hasItem(snapshotNow(t, ctx, srv), harness.SourceCategoryKind, alphaKey) {
		t.Errorf("server snapshot lists %s again after the later syncs", alphaKey)
	}

	t.Log("step 5: both devices create Twin before syncing")
	createSourceCategory(t, ctx, emuA, "Twin")
	assignSource(t, ctx, emuA, "Local source", "Twin")
	createSourceCategory(t, ctx, emuB, "Twin")
	assignSource(t, ctx, emuB, "E-Hentai", "Twin")
	syncViaBroadcast(t, ctx, emuA, srv)
	syncViaBroadcast(t, ctx, emuB, srv)
	syncViaBroadcast(t, ctx, emuA, srv)
	syncViaBroadcast(t, ctx, emuB, srv)
	syncViaBroadcast(t, ctx, emuA, srv)
	twinA := requireNamedOnce(t, ctx, emuA, []string{"Gamma", "Twin"}, "Twin")
	twinB := requireNamedOnce(t, ctx, emuB, []string{"Gamma", "Twin"}, "Twin")
	wantSources := []int64{harness.LocalSourceID, harness.EHentaiSourceID}
	if !slices.Equal(twinA.SourceIDs, wantSources) || !slices.Equal(twinB.SourceIDs, wantSources) {
		t.Errorf("Twin holds sources %v on A and %v on B, want %v on both", twinA.SourceIDs, twinB.SourceIDs, wantSources)
	}
	if final := snapshotNow(t, ctx, srv); len(itemsOfKind(final, harness.SourceCategoryKind)) != 2 {
		t.Errorf("server holds %v after the Twin syncs, want one item each for Gamma and Twin", itemKeys(final))
	}
}

func skipWithoutItems(t *testing.T, found string) {
	t.Helper()
	if os.Getenv(requireItemsEnv) == "1" {
		t.Fatalf("%s, and %s=1 says its build syncs source categories as items", found, requireItemsEnv)
	}
	t.Skipf("%s: its build does not sync source categories as items (set %s=1 to fail instead)", found, requireItemsEnv)
}

func hasSourceCategoryTable(t *testing.T, ctx context.Context, e *harness.Emulator) bool {
	t.Helper()
	var has bool
	err := readAppDB(t, ctx, e, false, func(db *sql.DB) error {
		var err error
		has, err = harness.HasSourceCategoryTable(db)
		return err
	})
	if err != nil {
		t.Fatalf("look for the source category table on %s: %v", e.AVD, err)
	}
	return has
}

func createSourceCategory(t *testing.T, ctx context.Context, e *harness.Emulator, name string) {
	t.Helper()
	if err := e.RunFlow(ctx, harness.FlowPath("create_source_category.yaml"), artifactDir,
		map[string]string{"NAME": name}); err != nil {
		t.Fatalf("create source category %q on %s: %v", name, e.AVD, err)
	}
}

func assignSource(t *testing.T, ctx context.Context, e *harness.Emulator, source, category string) {
	t.Helper()
	if err := e.RunFlow(ctx, harness.FlowPath("assign_source_category.yaml"), artifactDir,
		map[string]string{"SOURCE": source, "CATEGORY": category}); err != nil {
		t.Fatalf("put %q in source category %q on %s: %v", source, category, e.AVD, err)
	}
}

func renameSourceCategory(t *testing.T, ctx context.Context, e *harness.Emulator, oldName, newName string) {
	t.Helper()
	if err := e.RunFlow(ctx, harness.FlowPath("rename_source_category_open.yaml"), artifactDir,
		map[string]string{"OLD": oldName}); err != nil {
		t.Fatalf("open rename of %q on %s: %v", oldName, e.AVD, err)
	}
	if _, err := e.Adb(ctx, "shell", "input", "keyevent", "KEYCODE_MOVE_END"); err != nil {
		t.Fatalf("move cursor: %v", err)
	}
	if err := e.RunFlow(ctx, harness.FlowPath("rename_category_finish.yaml"), artifactDir,
		map[string]string{"NEW": newName}); err != nil {
		t.Fatalf("rename %q to %q on %s: %v", oldName, newName, e.AVD, err)
	}
}

func moveSecondSourceCategoryUp(t *testing.T, ctx context.Context, e *harness.Emulator, name string) {
	t.Helper()
	if err := e.RunFlow(ctx, harness.FlowPath("move_second_source_category_up.yaml"), artifactDir,
		map[string]string{"NAME": name}); err != nil {
		t.Fatalf("move source category %q up on %s: %v", name, e.AVD, err)
	}
}

func deleteSourceCategory(t *testing.T, ctx context.Context, e *harness.Emulator, index int, name string) {
	t.Helper()
	if err := e.RunFlow(ctx, harness.FlowPath("delete_source_category.yaml"), artifactDir,
		map[string]string{"INDEX": fmt.Sprint(index), "NAME": name}); err != nil {
		t.Fatalf("delete source category %q on %s: %v", name, e.AVD, err)
	}
}

func readSourceCategories(t *testing.T, ctx context.Context, e *harness.Emulator) []harness.SourceCategory {
	t.Helper()
	var cats []harness.SourceCategory
	err := readAppDB(t, ctx, e, false, func(db *sql.DB) error {
		var err error
		cats, err = harness.SourceCategories(db)
		return err
	})
	if err != nil {
		t.Fatalf("read source categories on %s: %v", e.AVD, err)
	}
	return cats
}

func sourceCategoryByName(t *testing.T, ctx context.Context, e *harness.Emulator, name string) harness.SourceCategory {
	t.Helper()
	cat, ok := harness.SourceCategoryNamed(readSourceCategories(t, ctx, e), name)
	if !ok {
		t.Fatalf("%s has no source category %q", e.AVD, name)
	}
	return cat
}

func sourceCategoriesMatch(got []harness.SourceCategory, want []wantSourceCategory) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i].Name != want[i].Name || !slices.Equal(got[i].SourceIDs, want[i].Sources) {
			return false
		}
	}
	return true
}

const sourceCategorySettle = 4 * time.Second

func requireSourceCategories(t *testing.T, ctx context.Context, e *harness.Emulator, want []wantSourceCategory) {
	t.Helper()
	pollAppDB(t, ctx, e, 60*time.Second, fmt.Sprintf("source categories %v", want), func(db *sql.DB) bool {
		got, err := harness.SourceCategories(db)
		return err == nil && sourceCategoriesMatch(got, want)
	})
	time.Sleep(sourceCategorySettle)
	if got := readSourceCategories(t, ctx, e); !sourceCategoriesMatch(got, want) {
		t.Fatalf("%s source categories changed after settling: got %+v, want %v", e.AVD, got, want)
	}
}

func requireNamedOnce(t *testing.T, ctx context.Context, e *harness.Emulator, wantNames []string, name string) harness.SourceCategory {
	t.Helper()
	pollAppDB(t, ctx, e, 60*time.Second, fmt.Sprintf("source categories named %v", wantNames), func(db *sql.DB) bool {
		got, err := harness.SourceCategories(db)
		return err == nil && slices.Equal(harness.SourceCategoryNames(got), wantNames)
	})
	time.Sleep(sourceCategorySettle)
	got := readSourceCategories(t, ctx, e)
	if names := harness.SourceCategoryNames(got); !slices.Equal(names, wantNames) {
		t.Fatalf("%s source categories = %v after settling, want %v", e.AVD, names, wantNames)
	}
	cat, ok := harness.SourceCategoryNamed(got, name)
	if !ok {
		t.Fatalf("%s has no source category %q", e.AVD, name)
	}
	return cat
}

func itemsOfKind(snap *pb.Backup, kind string) []*pb.BackupSyncItem {
	var out []*pb.BackupSyncItem
	for _, it := range snap.Items {
		if it.Kind == kind {
			out = append(out, it)
		}
	}
	return out
}

func hasItem(snap *pb.Backup, kind, key string) bool {
	return slices.ContainsFunc(snap.Items, func(it *pb.BackupSyncItem) bool {
		return it.Kind == kind && it.Key == key
	})
}

func itemKeys(snap *pb.Backup) []string {
	keys := make([]string, 0, len(snap.Items))
	for _, it := range snap.Items {
		keys = append(keys, it.Kind+"/"+it.Key)
	}
	return keys
}
