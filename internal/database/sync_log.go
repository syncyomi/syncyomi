package database

import (
	"context"
	"database/sql"
	"encoding/json"
	stderrors "errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/pkg/errors"
)

const noSyncChanges = "{}"

func encodeSyncChanges(changes domain.SyncChanges) (string, error) {
	if changes == (domain.SyncChanges{}) {
		return noSyncChanges, nil
	}
	encoded, err := json.Marshal(changes)
	return string(encoded), err
}

func (r SyncRepo) InsertSyncLog(ctx context.Context, apiKey string, entry domain.SyncLogEntry) error {
	changes, err := encodeSyncChanges(entry.Changes)
	if err != nil {
		return errors.Wrap(err, "error encoding sync changes")
	}

	tx, err := r.db.handler.BeginTx(ctx, nil)
	if err != nil {
		return errors.Wrap(err, "error starting transaction")
	}
	defer r.rollback(tx)

	_, err = tx.ExecContext(ctx, `
		INSERT INTO sync_log (user_api_key, device_id, device_name, protocol, kind, status, message, started_at, finished_at, duration_ms, uploaded_items, sent_items, bytes_received, changes)
		SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
		WHERE EXISTS (SELECT 1 FROM api_key WHERE key = $1)`,
		apiKey, entry.DeviceID, entry.DeviceName, entry.Protocol, string(entry.Kind), string(entry.Status), entry.Message, entry.StartedAt.UTC(), entry.FinishedAt.UTC(), entry.DurationMS, entry.UploadedItems, entry.SentItems, entry.BytesReceived, changes)
	if err != nil {
		return errors.Wrap(err, "error recording sync log")
	}

	_, err = tx.ExecContext(ctx, `
		DELETE FROM sync_log
		WHERE user_api_key = $1 AND id NOT IN (
			SELECT id FROM sync_log WHERE user_api_key = $1 ORDER BY id DESC LIMIT $2
		)`, apiKey, domain.SyncLogLimit)
	if err != nil {
		return errors.Wrap(err, "error pruning sync log")
	}

	if err := tx.Commit(); err != nil {
		return errors.Wrap(err, "error committing transaction")
	}
	return nil
}

func syncLogFilterClause(filter domain.SyncLogFilter) sq.Sqlizer {
	switch filter {
	case domain.SyncLogFilterChanges:
		return sq.NotEq{"l.changes": noSyncChanges}
	case domain.SyncLogFilterFailed:
		return sq.Eq{"l.status": []string{string(domain.SyncLogStatusFailed), string(domain.SyncLogStatusError)}}
	default:
		return nil
	}
}

func (r SyncRepo) ListSyncLog(ctx context.Context, apiKey string, query domain.SyncLogQuery) (*domain.SyncLogPage, error) {
	var known int
	err := r.db.squirrel.Select("1").From("api_key").Where(sq.Eq{"key": apiKey}).RunWith(r.db.handler).QueryRowContext(ctx).Scan(&known)
	if stderrors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, errors.Wrap(err, "error executing query")
	}

	q := r.db.squirrel.
		Select(
			"l.id", "l.device_id", "COALESCE(NULLIF(d.display_name, ''), l.device_name)", "l.protocol", "l.kind", "l.status", "l.message",
			"l.started_at", "l.finished_at", "l.duration_ms", "l.uploaded_items", "l.sent_items", "l.bytes_received", "l.changes",
		).
		From("sync_log l").
		LeftJoin("sync_device d ON d.user_api_key = l.user_api_key AND d.device_id = l.device_id").
		Where(sq.Eq{"l.user_api_key": apiKey}).
		OrderBy("l.id DESC").
		Limit(uint64(query.Limit) + 1)
	if query.Before > 0 {
		q = q.Where(sq.Lt{"l.id": query.Before})
	}
	if clause := syncLogFilterClause(query.Filter); clause != nil {
		q = q.Where(clause)
	}

	rows, err := q.RunWith(r.db.handler).QueryContext(ctx)
	if err != nil {
		return nil, errors.Wrap(err, "error executing query")
	}
	defer rows.Close()

	page := &domain.SyncLogPage{Entries: make([]domain.SyncLogEntry, 0, query.Limit)}
	for rows.Next() {
		var (
			e       domain.SyncLogEntry
			changes string
		)
		if err := rows.Scan(&e.ID, &e.DeviceID, &e.DeviceName, &e.Protocol, &e.Kind, &e.Status, &e.Message, &e.StartedAt, &e.FinishedAt, &e.DurationMS, &e.UploadedItems, &e.SentItems, &e.BytesReceived, &changes); err != nil {
			return nil, errors.Wrap(err, "error scanning row")
		}
		if err := json.Unmarshal([]byte(changes), &e.Changes); err != nil {
			return nil, errors.Wrap(err, "error decoding sync changes")
		}
		page.Entries = append(page.Entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.Wrap(err, "error reading rows")
	}

	if len(page.Entries) > query.Limit {
		page.Entries = page.Entries[:query.Limit]
		next := page.Entries[query.Limit-1].ID
		page.NextBefore = &next
	}
	return page, nil
}
