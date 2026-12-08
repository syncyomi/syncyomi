package database

import (
	"database/sql"
	"fmt"
	"testing"
)

func insertRenders(t *testing.T, db *DB) {
	t.Helper()
	insertTestAPIKey(t, db, "rebuilt")
	insertTestAPIKey(t, db, "uploaded")
	mustExec(t, db, `INSERT INTO sync_data (user_api_key, data, data_etag, rendered_seq) VALUES ('rebuilt', 'r', 'seq=5', 5)`)
	mustExec(t, db, `INSERT INTO sync_data (user_api_key, data, data_etag) VALUES ('uploaded', 'u', 'uuid=old')`)
}

func renderedSeq(t *testing.T, db *DB, apiKey string) sql.NullInt64 {
	t.Helper()
	var seq sql.NullInt64
	if err := db.handler.QueryRow(`SELECT rendered_seq FROM sync_data WHERE user_api_key = $1`, apiKey).Scan(&seq); err != nil {
		t.Fatalf("read rendered_seq: %v", err)
	}
	return seq
}

func assertRebuiltRendersAreStale(t *testing.T, db *DB) {
	t.Helper()
	if seq := renderedSeq(t, db, "rebuilt"); !seq.Valid || seq.Int64 == 5 {
		t.Errorf("a library the server rebuilt must be rendered again: rendered_seq = %v", seq)
	}
	if seq := renderedSeq(t, db, "uploaded"); seq.Valid {
		t.Errorf("a library kept as uploaded must stay as it is: rendered_seq = %v", seq)
	}
}

func TestSQLiteMigrationMakesRebuiltLibrariesRenderAgain(t *testing.T) {
	db := newTestDB(t)
	insertRenders(t, db)
	mustExec(t, db, fmt.Sprintf("PRAGMA user_version = %d", len(sqliteMigrations)-1))

	if err := db.migrateSQLite(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	assertRebuiltRendersAreStale(t, db)
}

func TestPostgresMigrationMakesRebuiltLibrariesRenderAgain(t *testing.T) {
	db := newTestPostgresDB(t)
	insertRenders(t, db)
	mustExec(t, db, fmt.Sprintf("UPDATE schema_migrations SET version = %d", len(postgresMigrations)-1))

	if err := db.migratePostgres(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	assertRebuiltRendersAreStale(t, db)
}
