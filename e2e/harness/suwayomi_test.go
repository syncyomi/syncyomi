package harness

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSuwayomiStartupCrash(t *testing.T) {
	const mainThreadCrash = "00:10:40.190 [main] ERROR suwayomi.tachidesk.server.ServerSetup -- unhandled exception\n"

	tests := []struct {
		name        string
		log         string
		wantCause   string
		wantCrashed bool
	}{
		{
			name:        "names the exception a crashed startup logged",
			log:         loadDump(t, "suwayomi_startup_crash.txt"),
			wantCause:   "java.lang.NoSuchMethodError: 'void android.net.Network.<init>(int)'",
			wantCrashed: true,
		},
		{
			name: "reports no crash for a server that came up",
			log:  loadDump(t, "suwayomi_startup_ready.txt"),
		},
		{
			name: "reports no crash for an empty log",
		},
		{
			name: "waits for the exception line of a crash still being written",
			log:  mainThreadCrash,
		},
		{
			name: "waits for an exception line that is cut off mid-write",
			log:  mainThreadCrash + "java.lang.NoSuch",
		},
		{
			name: "ignores an exception that killed a background thread",
			log: "00:10:41.002 [Thread-5] ERROR suwayomi.tachidesk.server.ServerSetup -- unhandled exception\n" +
				"java.lang.IllegalStateException: background work failed\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cause, crashed := suwayomiStartupCrash(tc.log)

			if cause != tc.wantCause || crashed != tc.wantCrashed {
				t.Errorf("got cause %q crashed %v, want %q %v", cause, crashed, tc.wantCause, tc.wantCrashed)
			}
		})
	}
}

func TestSuwayomiWaitReadyGivesUpWhenStartupCrashed(t *testing.T) {
	const readinessBudget = 20 * time.Second
	unready := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(unready.Close)
	logPath := filepath.Join(t.TempDir(), "suwayomi.log")
	if err := os.WriteFile(logPath, []byte(loadDump(t, "suwayomi_startup_crash.txt")), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), readinessBudget)
	defer cancel()
	server := &Suwayomi{BaseURL: unready.URL, LogPath: logPath}
	started := time.Now()

	err := server.waitReady(ctx)

	if err == nil || !strings.Contains(err.Error(), "java.lang.NoSuchMethodError") {
		t.Fatalf("waitReady() error = %v, want the startup exception", err)
	}
	if waited := time.Since(started); waited > readinessBudget/2 {
		t.Errorf("waitReady() took %s, want it to give up on the first poll", waited)
	}
}
