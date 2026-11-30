package harness

import (
	"context"
	"encoding/json"
	"io"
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

	err := server.waitReady(ctx)

	if err == nil || !strings.Contains(err.Error(), "java.lang.NoSuchMethodError") {
		t.Fatalf("waitReady() error = %v, want the startup exception before the %s budget runs out", err, readinessBudget)
	}
}

type fakeSuwayomiRestore struct {
	statuses       []string
	uploaded       []byte
	mappedVariable []string
	statusQueries  int
}

func (f *fakeSuwayomiRestore) serve(t *testing.T) *Suwayomi {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			state := f.statuses[min(f.statusQueries, len(f.statuses)-1)]
			f.statusQueries++
			_, _ = io.WriteString(w, `{"data":{"restoreStatus":{"state":"`+state+`"}}}`)
			return
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse upload: %v", err)
			return
		}
		var fileVariables map[string][]string
		if err := json.Unmarshal([]byte(r.FormValue("map")), &fileVariables); err != nil {
			t.Errorf("decode map %q: %v", r.FormValue("map"), err)
			return
		}
		for part, variables := range fileVariables {
			file, _, err := r.FormFile(part)
			if err != nil {
				t.Errorf("read part %q: %v", part, err)
				return
			}
			f.uploaded, _ = io.ReadAll(file)
			f.mappedVariable = variables
		}
		if !strings.Contains(r.FormValue("operations"), "restoreBackup") {
			t.Errorf("operations = %q, want the restoreBackup mutation", r.FormValue("operations"))
		}
		_, _ = io.WriteString(w, `{"data":{"restoreBackup":{"id":"restore-1"}}}`)
	}))
	t.Cleanup(srv.Close)
	return &Suwayomi{BaseURL: srv.URL}
}

func TestSuwayomiImportBackup(t *testing.T) {
	backup := []byte{0x1f, 0x8b, 0x08, 0x00, 0x01, 0x02}

	t.Run("uploads the backup and waits for the restore to succeed", func(t *testing.T) {
		fake := &fakeSuwayomiRestore{statuses: []string{"RESTORING_MANGA", "SUCCESS"}}
		server := fake.serve(t)

		err := server.ImportBackup(t.Context(), backup)

		if err != nil {
			t.Fatalf("ImportBackup() error = %v", err)
		}
		if string(fake.uploaded) != string(backup) || len(fake.mappedVariable) != 1 || fake.mappedVariable[0] != "variables.backup" {
			t.Errorf("uploaded %v mapped to %v, want %v mapped to [variables.backup]", fake.uploaded, fake.mappedVariable, backup)
		}
		if fake.statusQueries != 2 {
			t.Errorf("status queries = %d, want polling until SUCCESS", fake.statusQueries)
		}
	})

	t.Run("reports a restore the server failed", func(t *testing.T) {
		fake := &fakeSuwayomiRestore{statuses: []string{"FAILURE"}}
		server := fake.serve(t)

		err := server.ImportBackup(t.Context(), backup)

		if err == nil || !strings.Contains(err.Error(), "FAILURE") {
			t.Errorf("ImportBackup() error = %v, want the failed restore", err)
		}
	})
}
