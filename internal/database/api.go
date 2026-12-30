package database

import (
	"context"
	"database/sql"
	stderrors "errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/logger"
	"github.com/SyncYomi/SyncYomi/pkg/errors"
	"github.com/lib/pq"
	"github.com/rs/zerolog"
	"time"
)

func NewAPIRepo(log logger.Logger, db *DB) domain.APIRepo {
	return &APIRepo{
		log: log.With().Str("repo", "api").Logger(),
		db:  db,
	}
}

type APIRepo struct {
	log zerolog.Logger
	db  *DB
}

func (r *APIRepo) Get(ctx context.Context, key string) (*domain.APIKey, error) {
	queryBuilder := r.db.squirrel.
		Select(
			"name",
			"key",
			"scopes",
			"created_at",
		).
		From("api_key")

	queryBuilder = queryBuilder.Where(sq.Eq{"key": key})

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "error building query")
	}

	row := r.db.handler.QueryRowContext(ctx, query, args...)

	var a domain.APIKey

	var name sql.NullString

	if err := row.Scan(&name, &a.Key, pq.Array(&a.Scopes), &a.CreatedAt); err != nil {
		return nil, errors.Wrap(err, "error scanning row")
	}

	a.Name = name.String

	return &a, nil
}

func (r *APIRepo) Store(ctx context.Context, key *domain.APIKey) error {
	queryBuilder := r.db.squirrel.
		Insert("api_key").
		Columns(
			"name",
			"key",
			"scopes",
		).
		Values(
			key.Name,
			key.Key,
			pq.Array(key.Scopes),
		).
		Suffix("RETURNING created_at").RunWith(r.db.handler)

	var createdAt time.Time

	if err := queryBuilder.QueryRowContext(ctx).Scan(&createdAt); err != nil {
		return errors.Wrap(err, "error executing query")
	}

	key.CreatedAt = &createdAt

	return nil
}

// Delete leaves the key's rows in place on SQLite, where foreign keys are off and removing a large library in one transaction would hold the only write lock.
func (r *APIRepo) Delete(ctx context.Context, key string) error {
	tx, err := r.db.handler.BeginTx(ctx, nil)
	if err != nil {
		return errors.Wrap(err, "error starting transaction")
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !stderrors.Is(err, sql.ErrTxDone) {
			r.log.Error().Err(err).Msg("error rolling back transaction")
		}
	}()

	if r.db.Driver != "sqlite" {
		for _, table := range apiKeyDependentTables {
			query, args, err := r.db.squirrel.
				Delete(table).
				Where(sq.Eq{"user_api_key": key}).
				ToSql()
			if err != nil {
				return errors.Wrap(err, "error building query")
			}
			if _, err := tx.ExecContext(ctx, query, args...); err != nil {
				return errors.Wrap(err, "error deleting from %s", table)
			}
		}
	}

	query, args, err := r.db.squirrel.
		Delete("api_key").
		Where(sq.Eq{"key": key}).
		ToSql()
	if err != nil {
		return errors.Wrap(err, "error building query")
	}

	if _, err = tx.ExecContext(ctx, query, args...); err != nil {
		return errors.Wrap(err, "error executing query")
	}

	if err := tx.Commit(); err != nil {
		return errors.Wrap(err, "error committing transaction")
	}

	r.log.Debug().Msg("successfully deleted the api key")

	return nil
}

func (r *APIRepo) PurgeDeletedKeys(ctx context.Context) error {
	if r.db.Driver != "sqlite" {
		return nil
	}

	for _, table := range apiKeyDependentTables {
		keys, err := r.deletedKeysWithRows(ctx, table)
		if err != nil {
			return err
		}
		for _, key := range keys {
			if err := r.purgeRows(ctx, table, key); err != nil {
				return err
			}
		}
	}

	return nil
}

// deletedKeysWithRows skips the empty key: a client that authenticates with ?apikey= has its library stored under it.
func (r *APIRepo) deletedKeysWithRows(ctx context.Context, table string) ([]string, error) {
	rows, err := r.db.handler.QueryContext(ctx, "SELECT DISTINCT user_api_key FROM "+table+" WHERE user_api_key <> '' AND user_api_key NOT IN (SELECT key FROM api_key)")
	if err != nil {
		return nil, errors.Wrap(err, "error listing deleted keys in %s", table)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			r.log.Error().Err(err).Msg("error closing rows")
		}
	}()

	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, errors.Wrap(err, "error scanning row")
		}
		keys = append(keys, key)
	}

	if err := rows.Err(); err != nil {
		return nil, errors.Wrap(err, "error listing deleted keys in %s", table)
	}

	return keys, nil
}

func (r *APIRepo) purgeRows(ctx context.Context, table, key string) error {
	query := "DELETE FROM " + table + " WHERE rowid IN (SELECT rowid FROM " + table + " WHERE user_api_key = $1 LIMIT $2)"
	for {
		result, err := r.db.handler.ExecContext(ctx, query, key, purgeBatchRows)
		if err != nil {
			return errors.Wrap(err, "error purging %s", table)
		}
		purged, err := result.RowsAffected()
		if err != nil {
			return errors.Wrap(err, "error counting purged rows in %s", table)
		}
		if purged < purgeBatchRows {
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(purgeBatchPause):
		}
	}
}

const (
	purgeBatchRows = 2000

	// purgeBatchPause lets a sync waiting on SQLite's single write lock take it between two batches.
	purgeBatchPause = 50 * time.Millisecond
)

var apiKeyDependentTables = []string{"sync_item", "sync_state", "sync_data", "sync_data_history", "sync_device", "sync_status", "sync_log"}

func (r *APIRepo) GetKeys(ctx context.Context) ([]domain.APIKey, error) {
	queryBuilder := r.db.squirrel.
		Select(
			"name",
			"key",
			"scopes",
			"created_at",
		).
		From("api_key")

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "error building query")
	}

	rows, err := r.db.handler.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, errors.Wrap(err, "error executing query")
	}

	defer func(rows *sql.Rows) {
		err := rows.Close()
		if err != nil {
			r.db.log.Error().Msgf("error closing rows: %v", err)
		}
	}(rows)

	keys := make([]domain.APIKey, 0)
	for rows.Next() {
		var a domain.APIKey

		var name sql.NullString

		if err := rows.Scan(&name, &a.Key, pq.Array(&a.Scopes), &a.CreatedAt); err != nil {
			return nil, errors.Wrap(err, "error scanning row")

		}

		a.Name = name.String

		keys = append(keys, a)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.Wrap(err, "error reading rows")
	}

	return keys, nil
}
