package harness

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func appDBWithHistoryQueue(t *testing.T, statements ...string) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tachiyomi.db")
	seed, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	schema := `CREATE TABLE pending_history_deletion(
		id INTEGER NOT NULL PRIMARY KEY,
		source_id INTEGER NOT NULL,
		manga_url TEXT NOT NULL,
		chapter_url TEXT NOT NULL,
		removed_at_ms INTEGER NOT NULL,
		UNIQUE(source_id, manga_url, chapter_url)
	)`
	for _, stmt := range append([]string{schema}, statements...) {
		if _, err := seed.Exec(stmt); err != nil {
			t.Fatalf("seed %q: %v", stmt, err)
		}
	}
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := OpenAppDB(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestPendingHistoryRemoval(t *testing.T) {
	const queueOtherChapter = `INSERT INTO pending_history_deletion(source_id, manga_url, chapter_url, removed_at_ms)
		VALUES (9999999999, '/e2e/E2E Alpha/01', '/e2e/E2E Alpha/01/ch02', 1790000000123)`
	const queueChapter = `INSERT INTO pending_history_deletion(source_id, manga_url, chapter_url, removed_at_ms)
		VALUES (9999999999, '/e2e/E2E Alpha/01', '/e2e/E2E Alpha/01/ch01', 1790473678527)`

	tests := []struct {
		name            string
		seed            []string
		wantRemovedAtMs int64
		wantQueued      bool
	}{
		{
			name:            "reports the moment a queued removal was made",
			seed:            []string{queueOtherChapter, queueChapter},
			wantRemovedAtMs: 1790473678527,
			wantQueued:      true,
		},
		{
			name: "reports nothing queued for a chapter only another row names",
			seed: []string{queueOtherChapter},
		},
		{
			name: "reports nothing queued on an empty queue",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := appDBWithHistoryQueue(t, tc.seed...)

			removedAtMs, queued, err := PendingHistoryRemoval(db, "/e2e/E2E Alpha/01/ch01")

			if err != nil {
				t.Fatalf("PendingHistoryRemoval: %v", err)
			}
			if removedAtMs != tc.wantRemovedAtMs || queued != tc.wantQueued {
				t.Errorf("got removedAtMs %d queued %v, want %d %v", removedAtMs, queued, tc.wantRemovedAtMs, tc.wantQueued)
			}
		})
	}
}

func TestPendingHistoryRemovalFailsWithoutTheQueueTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tachiyomi.db")
	seed, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seed.Exec(`CREATE TABLE history(chapter_id INTEGER, last_read INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := OpenAppDB(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	_, _, err = PendingHistoryRemoval(db, "/e2e/E2E Alpha/01/ch01")

	if err == nil {
		t.Fatal("got no error from a client build without pending_history_deletion, want one")
	}
}
