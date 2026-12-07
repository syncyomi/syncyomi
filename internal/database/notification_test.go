package database

import (
	"context"
	"fmt"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

func dropQuietRoutineColumn(t *testing.T, db *DB) {
	t.Helper()
	mustExec(t, db, `ALTER TABLE notification DROP COLUMN quiet_routine`)
}

func storedTarget(t *testing.T, repo *NotificationRepo, quiet bool) domain.Notification {
	t.Helper()
	stored, err := repo.Store(context.Background(), domain.Notification{
		Name:         "hook",
		Type:         domain.NotificationTypeWebhook,
		Enabled:      true,
		Events:       []string{string(domain.NotificationEventSyncSuccess)},
		Webhook:      "http://127.0.0.1:9/hook",
		QuietRoutine: quiet,
	})
	if err != nil {
		t.Fatalf("Store() error = %v", err)
	}
	return *stored
}

func quietByEveryRead(t *testing.T, repo *NotificationRepo, id int) []bool {
	t.Helper()
	ctx := context.Background()
	listed, err := repo.List(ctx)
	if err != nil || len(listed) != 1 {
		t.Fatalf("List() = %+v, %v, want the one target", listed, err)
	}
	found, _, err := repo.Find(ctx, domain.NotificationQueryParams{})
	if err != nil || len(found) != 1 {
		t.Fatalf("Find() = %+v, %v, want the one target", found, err)
	}
	byID, err := repo.FindByID(ctx, id)
	if err != nil {
		t.Fatalf("FindByID() error = %v", err)
	}
	return []bool{listed[0].QuietRoutine, found[0].QuietRoutine, byID.QuietRoutine}
}

func TestNotificationRepo_KeepsTheQuietRoutineSetting(t *testing.T) {
	forEachDriver(t, func(t *testing.T, db *DB) {
		repo := &NotificationRepo{log: zerolog.Nop(), db: db}

		target := storedTarget(t, repo, true)

		if got := quietByEveryRead(t, repo, target.ID); fmt.Sprint(got) != "[true true true]" {
			t.Errorf("quiet_routine after Store = %v, want it on in every read", got)
		}

		target.QuietRoutine = false
		if _, err := repo.Update(context.Background(), target); err != nil {
			t.Fatalf("Update() error = %v", err)
		}

		if got := quietByEveryRead(t, repo, target.ID); fmt.Sprint(got) != "[false false false]" {
			t.Errorf("quiet_routine after Update = %v, want it off in every read", got)
		}
	})
}

func assertExistingTargetStaysLoud(t *testing.T, db *DB) {
	t.Helper()
	repo := &NotificationRepo{log: zerolog.Nop(), db: db}
	listed, err := repo.List(context.Background())
	if err != nil || len(listed) != 1 {
		t.Fatalf("List() = %+v, %v, want the target from before the upgrade", listed, err)
	}
	if listed[0].Name != "old" || listed[0].QuietRoutine {
		t.Errorf("target = %+v, want the old row with quiet delivery off", listed[0])
	}
	listed[0].QuietRoutine = true
	if _, err := repo.Update(context.Background(), listed[0]); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if got := quietByEveryRead(t, repo, listed[0].ID); fmt.Sprint(got) != "[true true true]" {
		t.Errorf("quiet_routine after turning it on = %v, want it kept", got)
	}
}

const insertOldTarget = `INSERT INTO notification (name, type, enabled, events, webhook) VALUES ('old', 'WEBHOOK', true, '{SYNC_SUCCESS}', 'http://127.0.0.1:9/hook')`

func TestSQLiteMigrationAddsQuietRoutineKeepingTargets(t *testing.T) {
	db := newTestDB(t)
	dropQuietRoutineColumn(t, db)
	mustExec(t, db, insertOldTarget)
	dropAppearanceColumns(t, db)
	mustExec(t, db, fmt.Sprintf("PRAGMA user_version = %d", len(sqliteMigrations)-2))

	if err := db.migrateSQLite(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	assertExistingTargetStaysLoud(t, db)
}

func TestPostgresMigrationAddsQuietRoutineKeepingTargets(t *testing.T) {
	db := newTestPostgresDB(t)
	dropQuietRoutineColumn(t, db)
	mustExec(t, db, insertOldTarget)
	dropAppearanceColumns(t, db)
	mustExec(t, db, fmt.Sprintf("UPDATE schema_migrations SET version = %d", len(postgresMigrations)-2))

	if err := db.migratePostgres(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	assertExistingTargetStaysLoud(t, db)
}

func sqliteColumns(t *testing.T, db *DB, table string) []string {
	t.Helper()
	rows, err := db.handler.Query(`SELECT cid, name, type, "notnull", COALESCE(dflt_value, ''), pk FROM pragma_table_info($1) ORDER BY cid`, table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var (
			cid, notNull, pk       int
			name, kind, defaultSQL string
		)
		if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultSQL, &pk); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%d %s %s notnull=%d default=%s pk=%d", cid, name, kind, notNull, defaultSQL, pk))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSQLiteMigratedNotificationTableMatchesTheFreshSchema(t *testing.T) {
	fresh := sqliteColumns(t, newTestDB(t), "notification")
	migrated := newTestDB(t)
	dropQuietRoutineColumn(t, migrated)
	dropAppearanceColumns(t, migrated)
	mustExec(t, migrated, fmt.Sprintf("PRAGMA user_version = %d", len(sqliteMigrations)-2))

	if err := migrated.migrateSQLite(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	got := sqliteColumns(t, migrated, "notification")
	if len(fresh) == 0 || fmt.Sprint(got) != fmt.Sprint(fresh) {
		t.Errorf("migrated columns:\n got %v\nwant %v", got, fresh)
	}
}
