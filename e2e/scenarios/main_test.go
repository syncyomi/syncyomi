//go:build e2e

package scenarios

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/e2e/harness"
)

const realBackupEnv = "E2E_REAL_BACKUP"

var (
	emuA, emuB  *harness.Emulator
	apkPath     string
	artifactDir string
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	apkPath = os.Getenv("E2E_TACHIYOMI_APK")
	if apkPath == "" {
		home, _ := os.UserHomeDir()
		apkPath = filepath.Join(home, "projects", "TachiyomiSY",
			"app", "build", "outputs", "apk", "debug", "app-x86_64-debug.apk")
	}
	if _, err := os.Stat(apkPath); err != nil {
		fmt.Fprintf(os.Stderr, "TachiyomiSY APK not found at %s (set E2E_TACHIYOMI_APK)\n", apkPath)
		return 1
	}

	artifactDir = filepath.Join(harness.E2ERoot(), "artifacts", time.Now().Format("20060102-150405"))
	if err := os.MkdirAll(artifactDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println("artifacts:", artifactDir)

	emulatorLogs := harness.EmulatorLogs{Dir: artifactDir, CaptureLogcat: true}
	if os.Getenv(realBackupEnv) != "" {
		privateDir, err := os.MkdirTemp("", "e2e-emulator-logs-")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer os.RemoveAll(privateDir)
		emulatorLogs = harness.EmulatorLogs{Dir: privateDir}
		fmt.Println("emulator output is private to this run and no logcat is captured:", privateDir)
	}

	portA, portB, err := harness.EmulatorPorts()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	ctx := context.Background()
	fmt.Println("booting emulators (first boot can take a few minutes)...")
	type bootResult struct {
		emu *harness.Emulator
		err error
	}
	chA := make(chan bootResult, 1)
	chB := make(chan bootResult, 1)
	go func() {
		e, err := harness.StartEmulator(ctx, "syncE2E-a", portA, emulatorLogs, false)
		chA <- bootResult{e, err}
	}()
	go func() {
		e, err := harness.StartEmulator(ctx, "syncE2E-b", portB, emulatorLogs, false)
		chB <- bootResult{e, err}
	}()
	ra, rb := <-chA, <-chB
	emuA, emuB = ra.emu, rb.emu
	keep := os.Getenv("E2E_KEEP") == "1"
	defer func() {
		if keep {
			fmt.Println("E2E_KEEP=1: leaving emulators running")
			return
		}
		if emuA != nil {
			emuA.Stop()
		}
		if emuB != nil {
			emuB.Stop()
		}
	}()
	if ra.err != nil || rb.err != nil {
		fmt.Fprintf(os.Stderr, "emulator boot failed: a=%v b=%v\n", ra.err, rb.err)
		return 1
	}

	for _, e := range []*harness.Emulator{emuA, emuB} {
		if err := e.InstallApp(ctx, apkPath); err != nil {
			fmt.Fprintf(os.Stderr, "install on %s: %v\n", e.AVD, err)
			return 1
		}
	}
	return m.Run()
}

func startServer(t *testing.T, port int) *harness.SyncServer {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	dir := filepath.Join(scenarioDir(t), fmt.Sprintf("server-%d", port))
	srv, err := harness.StartServer(ctx, harness.RepoRoot(), dir, port)
	if err != nil {
		t.Fatalf("start server on %d: %v", port, err)
	}
	t.Cleanup(srv.Stop)
	return srv
}

func seedServer(t *testing.T, ctx context.Context, srv *harness.SyncServer, prefix string) {
	t.Helper()
	c := harness.NewSyntheticClient(srv, "e2e-seed-"+prefix)
	if _, err := c.Merge(ctx, harness.FixtureBackup(prefix, fixtureAManga, fixtureAChapters), harness.MergeOptions{Full: true}); err != nil {
		t.Fatalf("seed %s: %v", prefix, err)
	}
}

func repoint(t *testing.T, ctx context.Context, e *harness.Emulator, srv *harness.SyncServer) {
	t.Helper()
	err := e.WriteSyncPrefs(ctx, harness.SyncPrefs{Host: srv.HostURLForEmulator(), APIKey: srv.APIKey})
	if err != nil {
		t.Fatalf("repoint %s: %v", e.AVD, err)
	}
}

func resetApp(t *testing.T, ctx context.Context, e *harness.Emulator, srv *harness.SyncServer) {
	t.Helper()
	err := e.ResetApp(ctx, harness.SyncPrefs{Host: srv.HostURLForEmulator(), APIKey: srv.APIKey})
	if err != nil {
		t.Fatalf("reset app on %s: %v", e.AVD, err)
	}
}

func libraryTitles(t *testing.T, ctx context.Context, e *harness.Emulator) ([]string, error) {
	t.Helper()
	var titles []string
	err := readAppDB(t, ctx, e, false, func(db *sql.DB) error {
		var err error
		titles, err = harness.LibraryTitles(db)
		return err
	})
	return titles, err
}

func readAppDB(t *testing.T, ctx context.Context, e *harness.Emulator, live bool, read func(db *sql.DB) error) error {
	t.Helper()
	pull, dir := e.PullAppDB, filepath.Join(scenarioDir(t), "db-"+e.AVD)
	if live {
		pull, dir = e.PullAppDBLive, filepath.Join(scenarioDir(t), "db-live-"+e.AVD)
	}
	dbPath, err := pull(ctx, dir)
	if err != nil {
		return err
	}
	db, err := harness.OpenAppDB(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	return read(db)
}

var privateScenarioDirs = map[string]string{}

func scenarioDir(t *testing.T) string {
	t.Helper()
	root := artifactDir
	if private, ok := privateScenarioDirs[rootTestName(t)]; ok {
		root = private
	}
	return filepath.Join(root, harness.SanitizeName(t.Name()))
}

func usePrivateScenarioDir(t *testing.T) {
	t.Helper()
	name := rootTestName(t)
	privateScenarioDirs[name] = t.TempDir()
	t.Cleanup(func() { delete(privateScenarioDirs, name) })
}

func rootTestName(t *testing.T) string {
	name, _, _ := strings.Cut(t.Name(), "/")
	return name
}

func awaitLibrary(t *testing.T, ctx context.Context, e *harness.Emulator, want int) {
	t.Helper()
	awaitLibraryFor(t, ctx, e, want, 60*time.Second)
}
