package database

import (
	"database/sql"
	"fmt"
	"net/url"
	"time"

	"github.com/SyncYomi/SyncYomi/pkg/errors"
	_ "modernc.org/sqlite"
)

const (
	sqliteBusyTimeout = 30 * time.Second

	// sqliteSynchronousWAL NORMAL under WAL can lose the last commits on power loss but never corrupts the database.
	sqliteSynchronousWAL = "NORMAL"

	// sqliteSynchronousRollbackJournal FULL is needed without WAL, where NORMAL can corrupt the database on power loss.
	sqliteSynchronousRollbackJournal = "FULL"

	sqliteCacheSizeKiB     = 8 * 1024
	sqliteJournalSizeLimit = 64 * 1024 * 1024
)

// sqliteDSN takes the write lock at BEGIN so concurrent writers queue instead of failing with SQLITE_BUSY after having read.
func sqliteDSN(base, synchronous string) string {
	query := url.Values{}
	for _, pragma := range []string{
		fmt.Sprintf("busy_timeout=%d", sqliteBusyTimeout.Milliseconds()),
		"synchronous=" + synchronous,
		fmt.Sprintf("cache_size=-%d", sqliteCacheSizeKiB),
		fmt.Sprintf("journal_size_limit=%d", sqliteJournalSizeLimit),
	} {
		query.Add("_pragma", pragma)
	}
	query.Set("_txlock", "immediate")
	return base + "?" + query.Encode()
}

func (db *DB) connectSQLite(synchronous string) (journalMode string, err error) {
	if db.handler, err = sql.Open("sqlite", sqliteDSN(db.DSN, synchronous)); err != nil {
		db.log.Fatal().Err(err).Msg("could not open db connection")
		return "", err
	}
	if err = db.handler.QueryRow(`PRAGMA journal_mode = wal;`).Scan(&journalMode); err != nil {
		return "", errors.Wrap(err, "enable wal")
	}
	return journalMode, nil
}

func (db *DB) openSQLite() error {
	if db.DSN == "" {
		return errors.New("DSN required")
	}

	journalMode, err := db.connectSQLite(sqliteSynchronousWAL)
	if err != nil {
		return err
	}
	if journalMode != "wal" {
		db.log.Warn().Str("journal_mode", journalMode).Msg("SQLite refused WAL mode; readers will wait for writers and every commit is synced to disk, keep the database on a local filesystem")
		if err = db.handler.Close(); err != nil {
			return errors.Wrap(err, "close wal-less handler")
		}
		if _, err = db.connectSQLite(sqliteSynchronousRollbackJournal); err != nil {
			return err
		}
	}

	if _, err = db.handler.Exec(`PRAGMA wal_checkpoint(TRUNCATE);`); err != nil {
		return errors.Wrap(err, "commit wal")
	}

	if err = db.migrateSQLite(); err != nil {
		db.log.Fatal().Err(err).Msg("could not migrate db")
		return err
	}

	return nil
}

func (db *DB) migrateSQLite() error {
	db.lock.Lock()
	defer db.lock.Unlock()

	var version int
	if err := db.handler.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return errors.Wrap(err, "failed to query schema version")
	}

	if version == len(sqliteMigrations) {
		return nil
	} else if version > len(sqliteMigrations) {
		return errors.New("SyncYomi (version %d) older than schema (version: %d)", len(sqliteMigrations), version)
	}

	db.log.Info().Msgf("Beginning database schema upgrade from version %v to version: %v", version, len(sqliteMigrations))

	tx, err := db.handler.Begin()
	if err != nil {
		return err
	}
	defer func(tx *sql.Tx) {
		if err := tx.Rollback(); err != nil && err != sql.ErrTxDone {
			db.log.Error().Msgf("Failed to rollback DB: %v", err)
		}
	}(tx)

	if version == 0 {
		if _, err := tx.Exec(sqliteSchema); err != nil {
			return errors.Wrap(err, "failed to initialize schema")
		}
	} else {
		for i := version; i < len(sqliteMigrations); i++ {
			db.log.Info().Msgf("Upgrading Database schema to version: %v", i)
			if _, err := tx.Exec(sqliteMigrations[i]); err != nil {
				return errors.Wrap(err, "failed to execute migration #%v", i)
			}
		}
	}

	_, err = tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", len(sqliteMigrations)))
	if err != nil {
		return errors.Wrap(err, "failed to bump schema version")
	}

	db.log.Info().Msgf("Database schema upgraded to version: %v", len(sqliteMigrations))

	return tx.Commit()
}
