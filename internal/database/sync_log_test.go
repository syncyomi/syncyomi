package database

import (
	"context"
	stderrors "errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

func logEntry(device string, status domain.SyncLogStatus, changes domain.SyncChanges) domain.SyncLogEntry {
	started := time.Date(2026, 12, 7, 14, 25, 0, 0, time.UTC)
	return domain.SyncLogEntry{
		DeviceID: device, DeviceName: "Reported " + device, Protocol: "v2", Kind: domain.SyncLogKindDelta, Status: status,
		StartedAt: started, FinishedAt: started.Add(8 * time.Millisecond), DurationMS: 8,
		UploadedItems: 3, SentItems: 2, BytesReceived: 512, Changes: changes,
	}
}

func insertLog(t *testing.T, repo SyncRepo, apiKey string, entry domain.SyncLogEntry) {
	t.Helper()
	if err := repo.InsertSyncLog(context.Background(), apiKey, entry); err != nil {
		t.Fatalf("InsertSyncLog() error = %v", err)
	}
}

func listLog(t *testing.T, repo SyncRepo, apiKey string, query domain.SyncLogQuery) *domain.SyncLogPage {
	t.Helper()
	if query.Limit == 0 {
		query.Limit = domain.SyncLogDefaultPageSize
	}
	page, err := repo.ListSyncLog(context.Background(), apiKey, query)
	if err != nil {
		t.Fatalf("ListSyncLog() error = %v", err)
	}
	return page
}

func statuses(page *domain.SyncLogPage) []string {
	out := make([]string, 0, len(page.Entries))
	for _, e := range page.Entries {
		out = append(out, string(e.Status))
	}
	return out
}

func TestSyncRepo_SyncLogRoundTrip(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		insertTestAPIKey(t, db, "key1")
		repo := SyncRepo{log: zerolog.Nop(), db: db}
		want := logEntry("d1", domain.SyncLogStatusFailed, domain.SyncChanges{MangaAdded: 2, ChaptersRead: 12, CategoriesRenamed: 1, OtherChanged: 4})
		want.Message = "HTTP 413"
		want.Kind = domain.SyncLogKindFull

		insertLog(t, repo, "key1", want)

		page := listLog(t, repo, "key1", domain.SyncLogQuery{})
		if len(page.Entries) != 1 {
			t.Fatalf("entries = %+v, want one", page.Entries)
		}
		got := page.Entries[0]
		if got.ID == 0 {
			t.Error("id = 0, want the assigned row id")
		}
		if !got.StartedAt.Equal(want.StartedAt) || !got.FinishedAt.Equal(want.FinishedAt) {
			t.Errorf("times = %v..%v, want %v..%v", got.StartedAt, got.FinishedAt, want.StartedAt, want.FinishedAt)
		}
		got.ID, got.StartedAt, got.FinishedAt = 0, want.StartedAt, want.FinishedAt
		if got != want {
			t.Errorf("entry = %+v, want %+v", got, want)
		}
		if page.NextBefore != nil {
			t.Errorf("next_before = %d, want none", *page.NextBefore)
		}
	})
}

func TestSyncRepo_SyncLogShowsTheDisplayNameWhenSet(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		insertTestAPIKey(t, db, "key1")
		repo := SyncRepo{log: zerolog.Nop(), db: db}
		ctx := context.Background()
		for _, id := range []string{"named", "plain"} {
			if err := repo.TouchDevice(ctx, "key1", domain.DeviceInfo{ID: id, Name: "Pixel"}, "", "", "", ""); err != nil {
				t.Fatal(err)
			}
		}
		devices, err := repo.ListDevices(ctx, "key1")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := repo.RenameDevice(ctx, "key1", deviceByID(t, devices, "named").ID, "Kitchen tablet"); err != nil {
			t.Fatal(err)
		}
		insertLog(t, repo, "key1", logEntry("plain", domain.SyncLogStatusSuccess, domain.SyncChanges{}))
		insertLog(t, repo, "key1", logEntry("named", domain.SyncLogStatusSuccess, domain.SyncChanges{}))
		insertLog(t, repo, "key1", logEntry("forgotten", domain.SyncLogStatusSuccess, domain.SyncChanges{}))

		page := listLog(t, repo, "key1", domain.SyncLogQuery{})

		got := []string{page.Entries[0].DeviceName, page.Entries[1].DeviceName, page.Entries[2].DeviceName}
		want := []string{"Reported forgotten", "Kitchen tablet", "Reported plain"}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("device names = %q, want %q", got, want)
		}
	})
}

func TestSyncRepo_SyncLogPagesNewestFirst(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		insertTestAPIKey(t, db, "key1")
		repo := SyncRepo{log: zerolog.Nop(), db: db}
		for i := range 5 {
			entry := logEntry("d1", domain.SyncLogStatusSuccess, domain.SyncChanges{})
			entry.UploadedItems = i
			insertLog(t, repo, "key1", entry)
		}

		first := listLog(t, repo, "key1", domain.SyncLogQuery{Limit: 2})
		if len(first.Entries) != 2 || first.Entries[0].UploadedItems != 4 || first.Entries[1].UploadedItems != 3 {
			t.Fatalf("first page = %+v, want the two newest", first.Entries)
		}
		if first.NextBefore == nil || *first.NextBefore != first.Entries[1].ID {
			t.Fatalf("next_before = %v, want the last id %d", first.NextBefore, first.Entries[1].ID)
		}

		second := listLog(t, repo, "key1", domain.SyncLogQuery{Limit: 2, Before: *first.NextBefore})
		if len(second.Entries) != 2 || second.Entries[0].UploadedItems != 2 || second.NextBefore == nil {
			t.Fatalf("second page = %+v next %v, want the next two and more to come", second.Entries, second.NextBefore)
		}

		last := listLog(t, repo, "key1", domain.SyncLogQuery{Limit: 2, Before: *second.NextBefore})
		if len(last.Entries) != 1 || last.Entries[0].UploadedItems != 0 || last.NextBefore != nil {
			t.Errorf("last page = %+v next %v, want the oldest row and no next page", last.Entries, last.NextBefore)
		}
	})
}

func TestSyncRepo_SyncLogFilters(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		insertTestAPIKey(t, db, "key1")
		repo := SyncRepo{log: zerolog.Nop(), db: db}
		insertLog(t, repo, "key1", logEntry("d1", domain.SyncLogStatusSuccess, domain.SyncChanges{}))
		insertLog(t, repo, "key1", logEntry("d1", domain.SyncLogStatusFailed, domain.SyncChanges{}))
		insertLog(t, repo, "key1", logEntry("d1", domain.SyncLogStatusError, domain.SyncChanges{}))
		insertLog(t, repo, "key1", logEntry("d1", domain.SyncLogStatusCancelled, domain.SyncChanges{}))
		insertLog(t, repo, "key1", logEntry("d1", domain.SyncLogStatusUnreported, domain.SyncChanges{HistoryChanged: 1}))
		insertLog(t, repo, "key1", logEntry("d1", domain.SyncLogStatusSuccess, domain.SyncChanges{ChaptersRead: 1, ChaptersChanged: 1}))

		tests := []struct {
			filter domain.SyncLogFilter
			want   []string
		}{
			{domain.SyncLogFilterAll, []string{"success", "unreported", "cancelled", "error", "failed", "success"}},
			{domain.SyncLogFilterChanges, []string{"success", "unreported"}},
			{domain.SyncLogFilterFailed, []string{"error", "failed"}},
		}
		for _, tc := range tests {
			t.Run(string(tc.filter), func(t *testing.T) {
				got := statuses(listLog(t, repo, "key1", domain.SyncLogQuery{Filter: tc.filter}))
				if fmt.Sprint(got) != fmt.Sprint(tc.want) {
					t.Errorf("statuses = %q, want %q", got, tc.want)
				}
			})
		}

		t.Run("a filtered page reports the next page from its own rows", func(t *testing.T) {
			page := listLog(t, repo, "key1", domain.SyncLogQuery{Filter: domain.SyncLogFilterFailed, Limit: 1})
			if len(page.Entries) != 1 || page.NextBefore == nil {
				t.Fatalf("page = %+v next %v, want one row and a next page", page.Entries, page.NextBefore)
			}
			rest := listLog(t, repo, "key1", domain.SyncLogQuery{Filter: domain.SyncLogFilterFailed, Limit: 1, Before: *page.NextBefore})
			if got := statuses(rest); fmt.Sprint(got) != "[failed]" || rest.NextBefore != nil {
				t.Errorf("rest = %q next %v, want the failed row and no next page", got, rest.NextBefore)
			}
		})
	})
}

func TestSyncRepo_SyncLogKeepsTheNewestRowsPerKey(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		insertTestAPIKey(t, db, "key1")
		insertTestAPIKey(t, db, "key2")
		repo := SyncRepo{log: zerolog.Nop(), db: db}
		insertLog(t, repo, "key2", logEntry("other", domain.SyncLogStatusSuccess, domain.SyncChanges{}))
		for i := range domain.SyncLogLimit + 5 {
			entry := logEntry("d1", domain.SyncLogStatusSuccess, domain.SyncChanges{})
			entry.UploadedItems = i
			insertLog(t, repo, "key1", entry)
		}

		if n := countRows(t, db, "sync_log", "key1"); n != domain.SyncLogLimit {
			t.Errorf("rows for key1 = %d, want %d", n, domain.SyncLogLimit)
		}
		newest := listLog(t, repo, "key1", domain.SyncLogQuery{Limit: 1})
		if newest.Entries[0].UploadedItems != domain.SyncLogLimit+4 {
			t.Errorf("newest row = %d, want the last insert", newest.Entries[0].UploadedItems)
		}
		var oldest int
		if err := db.handler.QueryRow(`SELECT uploaded_items FROM sync_log WHERE user_api_key = 'key1' ORDER BY id LIMIT 1`).Scan(&oldest); err != nil {
			t.Fatal(err)
		}
		if oldest != 5 {
			t.Errorf("oldest kept row = %d, want 5", oldest)
		}
		if n := countRows(t, db, "sync_log", "key2"); n != 1 {
			t.Errorf("rows for key2 = %d, want its one row untouched", n)
		}
	})
}

func TestSyncRepo_SyncLogOfAnUnknownKeyIsNotFound(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		insertTestAPIKey(t, db, "key1")
		repo := SyncRepo{log: zerolog.Nop(), db: db}
		insertLog(t, repo, "key1", logEntry("d1", domain.SyncLogStatusSuccess, domain.SyncChanges{}))

		_, err := repo.ListSyncLog(context.Background(), "key2", domain.SyncLogQuery{Limit: 25})

		if !stderrors.Is(err, domain.ErrNotFound) {
			t.Errorf("ListSyncLog(unknown key) error = %v, want ErrNotFound", err)
		}
	})
}

func TestAPIRepo_DeleteRemovesTheSyncLog(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		insertTestAPIKey(t, db, "key1")
		insertTestAPIKey(t, db, "key2")
		repo := SyncRepo{log: zerolog.Nop(), db: db}
		apiRepo := APIRepo{log: zerolog.Nop(), db: db}
		insertLog(t, repo, "key1", logEntry("d1", domain.SyncLogStatusSuccess, domain.SyncChanges{}))
		insertLog(t, repo, "key2", logEntry("d1", domain.SyncLogStatusSuccess, domain.SyncChanges{}))

		if err := apiRepo.Delete(context.Background(), "key1"); err != nil {
			t.Fatal(err)
		}

		if n := countRows(t, db, "sync_log", "key1"); n != 0 {
			t.Errorf("rows for the deleted key = %d, want 0", n)
		}
		if n := countRows(t, db, "sync_log", "key2"); n != 1 {
			t.Errorf("rows for the other key = %d, want 1", n)
		}
	})
}

func TestPostgresMigrationAddsTheSyncLog(t *testing.T) {
	db := newTestPostgresDB(t)
	insertTestAPIKey(t, db, "key1")
	dropQuietRoutineColumn(t, db)
	mustExec(t, db, `DROP TABLE sync_log`)
	dropAppearanceColumns(t, db)
	mustExec(t, db, fmt.Sprintf("UPDATE schema_migrations SET version = %d", len(postgresMigrations)-3))

	if err := db.migratePostgres(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	assertSyncLogUsableAfterMigration(t, db)
}

func assertSyncLogUsableAfterMigration(t *testing.T, db *DB) {
	t.Helper()
	repo := SyncRepo{log: zerolog.Nop(), db: db}
	insertLog(t, repo, "key1", logEntry("d1", domain.SyncLogStatusSuccess, domain.SyncChanges{MangaAdded: 1}))
	page := listLog(t, repo, "key1", domain.SyncLogQuery{Filter: domain.SyncLogFilterChanges})
	if len(page.Entries) != 1 || page.Entries[0].Changes.MangaAdded != 1 {
		t.Errorf("entries after migration = %+v, want the inserted row", page.Entries)
	}
}

func TestSyncRepo_SyncLogOfADeletedKeyIsNotWritten(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		insertTestAPIKey(t, db, "key1")
		repo := SyncRepo{log: zerolog.Nop(), db: db}
		apiRepo := APIRepo{log: zerolog.Nop(), db: db}
		if err := apiRepo.Delete(context.Background(), "key1"); err != nil {
			t.Fatal(err)
		}

		err := repo.InsertSyncLog(context.Background(), "key1", logEntry("d1", domain.SyncLogStatusUnreported, domain.SyncChanges{}))

		if err != nil {
			t.Errorf("InsertSyncLog() for a deleted key error = %v, want it skipped quietly", err)
		}
		if n := countRows(t, db, "sync_log", "key1"); n != 0 {
			t.Errorf("rows for the deleted key = %d, want 0", n)
		}
	})
}

func TestSyncRepo_SyncLogPagingIsStableWhileSyncsArrive(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		insertTestAPIKey(t, db, "key1")
		repo := SyncRepo{log: zerolog.Nop(), db: db}
		for i := range 4 {
			entry := logEntry("d1", domain.SyncLogStatusSuccess, domain.SyncChanges{})
			entry.UploadedItems = i
			insertLog(t, repo, "key1", entry)
		}
		first := listLog(t, repo, "key1", domain.SyncLogQuery{Limit: 2})

		arrived := logEntry("d1", domain.SyncLogStatusSuccess, domain.SyncChanges{})
		arrived.UploadedItems = 99
		insertLog(t, repo, "key1", arrived)
		second := listLog(t, repo, "key1", domain.SyncLogQuery{Limit: 2, Before: *first.NextBefore})

		got := []int{first.Entries[0].UploadedItems, first.Entries[1].UploadedItems, second.Entries[0].UploadedItems, second.Entries[1].UploadedItems}
		if fmt.Sprint(got) != "[3 2 1 0]" || second.NextBefore != nil {
			t.Errorf("pages = %v next %v, want 3 2 then 1 0 with nothing repeated or skipped", got, second.NextBefore)
		}
	})
}

func sqliteObjectSQL(t *testing.T, db *DB, table string) []string {
	t.Helper()
	rows, err := db.handler.Query(`SELECT sql FROM sqlite_master WHERE tbl_name = $1 AND sql IS NOT NULL ORDER BY name`, table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var ddl string
		if err := rows.Scan(&ddl); err != nil {
			t.Fatal(err)
		}
		out = append(out, strings.Join(strings.Fields(ddl), " "))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSQLiteMigratedSyncLogMatchesTheFreshSchema(t *testing.T) {
	fresh := sqliteObjectSQL(t, newTestDB(t), "sync_log")
	migrated := newTestDB(t)
	dropQuietRoutineColumn(t, migrated)
	mustExec(t, migrated, `DROP TABLE sync_log`)
	dropAppearanceColumns(t, migrated)
	mustExec(t, migrated, fmt.Sprintf("PRAGMA user_version = %d", len(sqliteMigrations)-3))

	if err := migrated.migrateSQLite(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	got := sqliteObjectSQL(t, migrated, "sync_log")
	if len(fresh) != 2 || fmt.Sprint(got) != fmt.Sprint(fresh) {
		t.Errorf("migrated sync_log =\n%v\nfresh schema =\n%v\nwant the same table and index", got, fresh)
	}
}
