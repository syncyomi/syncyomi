package database

import (
	"context"
	stderrors "errors"
	"fmt"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

func insertLogRows(t *testing.T, db *DB, apiKey string, rows int) {
	t.Helper()
	tx, err := db.handler.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := range rows {
		if _, err := tx.Exec(`INSERT INTO sync_log (user_api_key, device_id, kind, status, started_at, finished_at) VALUES ($1, $2, 'sync', 'success', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`, apiKey, fmt.Sprintf("d%d", i)); err != nil {
			t.Fatalf("insert sync_log row: %v", err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func seedKeyData(t *testing.T, db *DB, apiKey string) {
	t.Helper()
	repo := SyncRepo{log: zerolog.Nop(), db: db, historyLimit: 3}
	ctx := context.Background()
	if _, err := repo.SetSyncData(ctx, apiKey, []byte("library")); err != nil {
		t.Fatal(err)
	}
	if err := repo.TouchDevice(ctx, apiKey, domain.DeviceInfo{ID: "d"}, "", "", "", ""); err != nil {
		t.Fatal(err)
	}
	insertLog(t, repo, apiKey, logEntry("d", domain.SyncLogStatusSuccess, domain.SyncChanges{}))
}

func TestAPIRepo_SQLiteDeleteRevokesTheKeyAndLeavesItsDataForThePurge(t *testing.T) {
	db := newTestDB(t)
	insertTestAPIKey(t, db, "key1")
	seedKeyData(t, db, "key1")
	apiRepo := APIRepo{log: zerolog.Nop(), db: db}
	ctx := context.Background()

	if err := apiRepo.Delete(ctx, "key1"); err != nil {
		t.Fatal(err)
	}

	if _, err := apiRepo.Get(ctx, "key1"); err == nil {
		t.Error("deleted api key still readable")
	}
	if n := countRows(t, db, "sync_data", "key1"); n != 1 {
		t.Errorf("sync_data rows right after Delete() = %d, want 1 left for the purge", n)
	}
}

func TestAPIRepo_PurgeDeletedKeysRemovesOnlyTheDataOfDeletedKeys(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		insertTestAPIKey(t, db, "key1")
		insertTestAPIKey(t, db, "key2")
		seedKeyData(t, db, "key1")
		seedKeyData(t, db, "key2")
		apiRepo := APIRepo{log: zerolog.Nop(), db: db}
		ctx := context.Background()
		if err := apiRepo.Delete(ctx, "key1"); err != nil {
			t.Fatal(err)
		}

		if err := apiRepo.PurgeDeletedKeys(ctx); err != nil {
			t.Fatal(err)
		}

		for _, table := range apiKeyDependentTables {
			if n := countRows(t, db, table, "key1"); n != 0 {
				t.Errorf("%s rows for the deleted key = %d, want 0", table, n)
			}
		}
		for _, table := range []string{"sync_data", "sync_device", "sync_log"} {
			if n := countRows(t, db, table, "key2"); n != 1 {
				t.Errorf("%s rows for the other key = %d, want 1", table, n)
			}
		}
	})
}

func TestAPIRepo_PurgeDeletedKeysRemovesMoreRowsThanOneBatch(t *testing.T) {
	db := newTestDB(t)
	insertLogRows(t, db, "gone", 2*purgeBatchRows+1)
	apiRepo := APIRepo{log: zerolog.Nop(), db: db}

	if err := apiRepo.PurgeDeletedKeys(context.Background()); err != nil {
		t.Fatal(err)
	}

	if n := countRows(t, db, "sync_log", "gone"); n != 0 {
		t.Errorf("rows for the deleted key = %d, want 0", n)
	}
}

func TestAPIRepo_AnInterruptedPurgeIsFinishedByTheNextOne(t *testing.T) {
	db := newTestDB(t)
	insertLogRows(t, db, "gone", purgeBatchRows+1)
	apiRepo := APIRepo{log: zerolog.Nop(), db: db}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	if err := apiRepo.PurgeDeletedKeys(cancelled); !stderrors.Is(err, context.Canceled) {
		t.Fatalf("PurgeDeletedKeys() with a cancelled context error = %v, want context.Canceled", err)
	}
	if err := apiRepo.PurgeDeletedKeys(context.Background()); err != nil {
		t.Fatal(err)
	}

	if n := countRows(t, db, "sync_log", "gone"); n != 0 {
		t.Errorf("rows for the deleted key = %d, want 0", n)
	}
}
