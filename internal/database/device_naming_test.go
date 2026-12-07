package database

import (
	"context"
	"database/sql"
	stderrors "errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

const postgresDSNEnv = "SYNCYOMI_TEST_POSTGRES_DSN"

func newTestPostgresDB(t *testing.T) *DB {
	t.Helper()

	dsn := os.Getenv(postgresDSNEnv)
	if dsn == "" {
		t.Skipf("%s is not set", postgresDSNEnv)
	}
	databaseDriver = "postgres"

	schema := fmt.Sprintf("t_%d", time.Now().UnixNano())
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	if _, err := admin.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
		_ = admin.Close()
	})

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()

	db := &DB{
		squirrel: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
		log:      zerolog.Nop(),
		Driver:   "postgres",
		DSN:      u.String(),
	}
	db.ctx, db.cancel = context.WithCancel(context.Background())
	if err := db.openPostgres(); err != nil {
		t.Fatalf("open postgres schema: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return db
}

func forEachDriver(t *testing.T, fn func(t *testing.T, db *DB)) {
	t.Helper()
	t.Run("sqlite", func(t *testing.T) { fn(t, newTestDB(t)) })
	t.Run("postgres", func(t *testing.T) { fn(t, newTestPostgresDB(t)) })
}

func deviceByID(t *testing.T, devices []domain.SyncDevice, deviceID string) domain.SyncDevice {
	t.Helper()
	for _, d := range devices {
		if d.DeviceID == deviceID {
			return d
		}
	}
	t.Fatalf("device %q not in %+v", deviceID, devices)
	return domain.SyncDevice{}
}

func TestSyncRepo_RenameDeviceSurvivesSyncWrites(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		insertTestAPIKey(t, db, "key1")
		repo := SyncRepo{log: zerolog.Nop(), db: db}
		store := &SyncStoreRepo{log: zerolog.Nop(), db: db, history: repo}
		ctx := context.Background()

		if err := repo.TouchDevice(ctx, "key1", domain.DeviceInfo{ID: "d1", Name: "Phone"}, "", "", "", ""); err != nil {
			t.Fatal(err)
		}
		devices, _ := repo.ListDevices(ctx, "key1")
		id := deviceByID(t, devices, "d1").ID

		renamed, err := repo.RenameDevice(ctx, "key1", id, "Kitchen tablet")
		if err != nil {
			t.Fatalf("RenameDevice() = %v", err)
		}
		if renamed.DisplayName != "Kitchen tablet" || renamed.DeviceName != "Phone" || renamed.DeviceID != "d1" || renamed.ID != id {
			t.Errorf("RenameDevice() = %+v, want display name set and device name kept", renamed)
		}

		if err := repo.TouchDevice(ctx, "key1", domain.DeviceInfo{ID: "d1", Name: "Pixel 9"}, "SYNC_SUCCESS", "success", "", "v2"); err != nil {
			t.Fatal(err)
		}
		err = store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
			return tx.SetDeviceCursor(ctx, domain.DeviceCursor{Device: domain.DeviceInfo{ID: "d1", Name: "Galaxy"}, Cursor: 3, Protocol: "v2"})
		})
		if err != nil {
			t.Fatal(err)
		}

		devices, _ = repo.ListDevices(ctx, "key1")
		got := deviceByID(t, devices, "d1")
		if got.DisplayName != "Kitchen tablet" {
			t.Errorf("display_name = %q after sync writes, want %q", got.DisplayName, "Kitchen tablet")
		}
		if got.DeviceName != "Galaxy" {
			t.Errorf("device_name = %q, want the name the device reports", got.DeviceName)
		}
	})
}

func TestSyncRepo_RenameDeviceEmptyNameClears(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		insertTestAPIKey(t, db, "key1")
		repo := SyncRepo{log: zerolog.Nop(), db: db}
		ctx := context.Background()
		_ = repo.TouchDevice(ctx, "key1", domain.DeviceInfo{ID: "d1", Name: "Phone"}, "", "", "", "")
		devices, _ := repo.ListDevices(ctx, "key1")
		id := deviceByID(t, devices, "d1").ID
		if _, err := repo.RenameDevice(ctx, "key1", id, "Kitchen"); err != nil {
			t.Fatal(err)
		}

		cleared, err := repo.RenameDevice(ctx, "key1", id, "")
		if err != nil {
			t.Fatalf("RenameDevice(empty) = %v", err)
		}

		if cleared.DisplayName != "" {
			t.Errorf("display_name = %q, want cleared", cleared.DisplayName)
		}
	})
}

func TestSyncRepo_RenameDeviceOfAnotherKeyIsNotFound(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		insertTestAPIKey(t, db, "key1")
		insertTestAPIKey(t, db, "key2")
		repo := SyncRepo{log: zerolog.Nop(), db: db}
		ctx := context.Background()
		_ = repo.TouchDevice(ctx, "key1", domain.DeviceInfo{ID: "d1", Name: "Phone"}, "", "", "", "")
		devices, _ := repo.ListDevices(ctx, "key1")
		id := deviceByID(t, devices, "d1").ID

		_, otherKey := repo.RenameDevice(ctx, "key2", id, "Stolen")
		_, missingKey := repo.RenameDevice(ctx, "nope", id, "Stolen")
		_, missingID := repo.RenameDevice(ctx, "key1", id+100, "Stolen")

		for name, err := range map[string]error{"other key": otherKey, "missing key": missingKey, "missing id": missingID} {
			if !stderrors.Is(err, domain.ErrNotFound) {
				t.Errorf("%s: err = %v, want ErrNotFound", name, err)
			}
		}
		devices, _ = repo.ListDevices(ctx, "key1")
		if got := deviceByID(t, devices, "d1"); got.DisplayName != "" {
			t.Errorf("display_name = %q, want unchanged", got.DisplayName)
		}
	})
}

func TestSyncRepo_AppFieldsFollowNonEmptyValues(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		insertTestAPIKey(t, db, "key1")
		repo := SyncRepo{log: zerolog.Nop(), db: db}
		store := &SyncStoreRepo{log: zerolog.Nop(), db: db, history: repo}
		ctx := context.Background()
		read := func() domain.SyncDevice {
			devices, err := repo.ListDevices(ctx, "key1")
			if err != nil {
				t.Fatal(err)
			}
			return deviceByID(t, devices, "d1")
		}
		cursor := func(info domain.DeviceInfo) {
			t.Helper()
			err := store.Tx(ctx, "key1", func(tx domain.SyncStoreTx) error {
				return tx.SetDeviceCursor(ctx, domain.DeviceCursor{Device: info, Cursor: 1, Protocol: "v2"})
			})
			if err != nil {
				t.Fatal(err)
			}
		}

		_ = repo.TouchDevice(ctx, "key1", domain.DeviceInfo{ID: "d1"}, "", "", "", "")
		if got := read(); got.AppName != "" || got.AppVersion != "" {
			t.Errorf("fresh device = %+v, want empty app fields", got)
		}

		_ = repo.TouchDevice(ctx, "key1", domain.DeviceInfo{ID: "d1", AppName: "TachiyomiSY", AppVersion: "1.12.0"}, "", "", "", "")
		if got := read(); got.AppName != "TachiyomiSY" || got.AppVersion != "1.12.0" {
			t.Errorf("after touch = %q %q, want TachiyomiSY 1.12.0", got.AppName, got.AppVersion)
		}

		_ = repo.TouchDevice(ctx, "key1", domain.DeviceInfo{ID: "d1"}, "", "", "", "")
		cursor(domain.DeviceInfo{ID: "d1"})
		if got := read(); got.AppName != "TachiyomiSY" || got.AppVersion != "1.12.0" {
			t.Errorf("after empty writes = %q %q, want values kept", got.AppName, got.AppVersion)
		}

		cursor(domain.DeviceInfo{ID: "d1", AppName: "Mihon", AppVersion: "0.19.0"})
		if got := read(); got.AppName != "Mihon" || got.AppVersion != "0.19.0" {
			t.Errorf("after cursor write = %q %q, want Mihon 0.19.0", got.AppName, got.AppVersion)
		}

		_ = repo.TouchDevice(ctx, "key1", domain.DeviceInfo{ID: "d1", AppVersion: "0.19.1"}, "", "", "", "")
		if got := read(); got.AppName != "Mihon" || got.AppVersion != "0.19.1" {
			t.Errorf("after version-only touch = %q %q, want Mihon 0.19.1", got.AppName, got.AppVersion)
		}
	})
}

func TestSQLiteMigrationAddsDeviceNamingColumnsKeepingRows(t *testing.T) {
	db := newTestDB(t)
	insertTestAPIKey(t, db, "key1")
	dropDeviceNamingColumns(t, db)
	mustExec(t, db, `INSERT INTO sync_device (user_api_key, device_id, device_name) VALUES ('key1', 'd1', 'Phone')`)
	dropAppearanceColumns(t, db)
	mustExec(t, db, fmt.Sprintf("PRAGMA user_version = %d", len(sqliteMigrations)-4))

	if err := db.migrateSQLite(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	repo := SyncRepo{log: zerolog.Nop(), db: db}
	devices, err := repo.ListDevices(context.Background(), "key1")
	if err != nil || len(devices) != 1 {
		t.Fatalf("ListDevices() = %+v, %v", devices, err)
	}
	if d := devices[0]; d.DeviceName != "Phone" || d.DisplayName != "" || d.AppName != "" || d.AppVersion != "" {
		t.Errorf("device = %+v, want the old row with empty new columns", d)
	}
}

func TestPostgresMigrationAddsDeviceNamingColumnsKeepingRows(t *testing.T) {
	db := newTestPostgresDB(t)
	insertTestAPIKey(t, db, "key1")
	dropDeviceNamingColumns(t, db)
	mustExec(t, db, `INSERT INTO sync_device (user_api_key, device_id, device_name) VALUES ('key1', 'd1', 'Phone')`)
	dropAppearanceColumns(t, db)
	mustExec(t, db, fmt.Sprintf("UPDATE schema_migrations SET version = %d", len(postgresMigrations)-4))

	if err := db.migratePostgres(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	repo := SyncRepo{log: zerolog.Nop(), db: db}
	devices, err := repo.ListDevices(context.Background(), "key1")
	if err != nil || len(devices) != 1 {
		t.Fatalf("ListDevices() = %+v, %v", devices, err)
	}
	if d := devices[0]; d.DeviceName != "Phone" || d.DisplayName != "" || d.AppName != "" || d.AppVersion != "" {
		t.Errorf("device = %+v, want the old row with empty new columns", d)
	}
}

func dropDeviceNamingColumns(t *testing.T, db *DB) {
	t.Helper()
	dropQuietRoutineColumn(t, db)
	mustExec(t, db, `DROP TABLE sync_log`)
	for _, column := range []string{"display_name", "app_name", "app_version"} {
		mustExec(t, db, `ALTER TABLE sync_device DROP COLUMN `+column)
	}
}
