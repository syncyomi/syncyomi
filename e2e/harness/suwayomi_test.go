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

const fakeRestoreID = "restore-1"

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
			var status struct {
				Variables struct {
					ID string `json:"id"`
				} `json:"variables"`
			}
			if err := json.NewDecoder(r.Body).Decode(&status); err != nil || status.Variables.ID != fakeRestoreID {
				t.Errorf("status query polls id %q (decode error %v), want %q", status.Variables.ID, err, fakeRestoreID)
			}
			if f.statusQueries >= len(f.statuses) {
				_, _ = io.WriteString(w, `{"data":{"restoreStatus":null}}`)
				return
			}
			state := f.statuses[f.statusQueries]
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
		var operations struct {
			Query     string                     `json:"query"`
			Variables map[string]json.RawMessage `json:"variables"`
		}
		if err := json.Unmarshal([]byte(r.FormValue("operations")), &operations); err != nil {
			t.Errorf("decode operations %q: %v", r.FormValue("operations"), err)
			return
		}
		if !strings.Contains(operations.Query, "restoreBackup") || !strings.Contains(operations.Query, "$backup: Upload!") {
			t.Errorf("query = %q, want restoreBackup taking a non-null Upload", operations.Query)
		}
		if placeholder, declared := operations.Variables["backup"]; !declared || string(placeholder) != "null" {
			t.Errorf("variables = %v, want a null backup placeholder for the server to fill", operations.Variables)
		}
		_, _ = io.WriteString(w, `{"data":{"restoreBackup":{"id":"`+fakeRestoreID+`"}}}`)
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

	t.Run("reports a restore the server no longer knows", func(t *testing.T) {
		fake := &fakeSuwayomiRestore{}
		server := fake.serve(t)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()

		err := server.ImportBackup(ctx, backup)

		if err == nil || !strings.Contains(err.Error(), "has no restore "+fakeRestoreID) {
			t.Errorf("ImportBackup() error = %v, want it to name the unknown restore", err)
		}
	})

	t.Run("keeps the server's reason for a rejected upload", func(t *testing.T) {
		rejecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "backup exceeds the upload limit", http.StatusRequestEntityTooLarge)
		}))
		t.Cleanup(rejecting.Close)
		server := &Suwayomi{BaseURL: rejecting.URL}

		err := server.ImportBackup(t.Context(), backup)

		if err == nil || !strings.Contains(err.Error(), "413") || !strings.Contains(err.Error(), "backup exceeds the upload limit") {
			t.Errorf("ImportBackup() error = %v, want the status and the server's reason", err)
		}
	})
}
