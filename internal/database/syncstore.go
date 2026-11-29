package database

import (
	"context"
	"database/sql"
	stderrors "errors"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/SyncYomi/SyncYomi/internal/logger"
	"github.com/SyncYomi/SyncYomi/internal/merge"
	"github.com/SyncYomi/SyncYomi/pkg/errors"
	"github.com/rs/zerolog"
)

const (
	refsSep      = "\x1f"
	sqlBatchSize = 500
	itemColumns  = "kind, key, parent_key, name, version, modified_at, deleted, refs, payload, seq, origin_device"
)

func NewSyncStore(log logger.Logger, db *DB, historyLimit int) domain.SyncStore {
	return &SyncStoreRepo{
		log:     log.With().Str("repo", "syncstore").Logger(),
		db:      db,
		history: SyncRepo{log: log.With().Str("repo", "sync").Logger(), db: db, historyLimit: historyLimit},
	}
}

type SyncStoreRepo struct {
	log     zerolog.Logger
	db      *DB
	history SyncRepo
}

// Tx runs fn in one transaction holding the key's sync_state row. On Postgres the row is
// locked with FOR UPDATE so a second instance queues; SQLite serialises writers itself.
func (r *SyncStoreRepo) Tx(ctx context.Context, apiKey string, fn func(tx domain.SyncStoreTx) error) error {
	tx, err := r.db.handler.BeginTx(ctx, nil)
	if err != nil {
		return errors.Wrap(err, "error starting transaction")
	}
	defer func() {
		if err := tx.Rollback(); err != nil && !stderrors.Is(err, sql.ErrTxDone) {
			r.log.Error().Err(err).Msg("error rolling back transaction")
		}
	}()

	st := &syncStoreTx{repo: r, tx: tx, apiKey: apiKey}
	if err := st.loadState(ctx); err != nil {
		return err
	}
	if err := fn(st); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return errors.Wrap(err, "error committing transaction")
	}
	return nil
}

func (r *SyncStoreRepo) ReadTx(ctx context.Context, apiKey string, fn func(tx domain.SyncStoreReader) error) error {
	tx, err := r.db.handler.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return errors.Wrap(err, "error starting read transaction")
	}
	defer func() { _ = tx.Rollback() }()

	st := &syncStoreTx{repo: r, tx: tx, apiKey: apiKey, readOnly: true}
	if err := st.loadState(ctx); err != nil {
		return err
	}
	return fn(st)
}

type syncStoreTx struct {
	repo     *SyncStoreRepo
	tx       *sql.Tx
	apiKey   string
	seq      int64
	exists   bool
	readOnly bool
}

func (t *syncStoreTx) Seq() int64   { return t.seq }
func (t *syncStoreTx) Exists() bool { return t.exists }

func (t *syncStoreTx) loadState(ctx context.Context) error {
	query := `SELECT seq FROM sync_state WHERE user_api_key = $1`
	if databaseDriver == "postgres" && !t.readOnly {
		query += " FOR UPDATE"
	}
	err := t.tx.QueryRowContext(ctx, query, t.apiKey).Scan(&t.seq)
	switch {
	case err == nil:
		t.exists = true
	case stderrors.Is(err, sql.ErrNoRows):
		// created lazily by the first Apply
	default:
		return errors.Wrap(err, "error loading sync state")
	}
	return nil
}

func (t *syncStoreTx) GetItems(ctx context.Context, kind merge.Kind, keys []string) (map[string]*merge.Item, error) {
	out := make(map[string]*merge.Item, len(keys))
	for start := 0; start < len(keys); start += sqlBatchSize {
		end := min(start+sqlBatchSize, len(keys))
		items, err := t.queryItems(ctx, sq.And{
			sq.Eq{"user_api_key": t.apiKey, "kind": string(kind)},
			sq.Eq{"key": keys[start:end]},
		})
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			out[it.Key] = it
		}
	}
	return out, nil
}

func (t *syncStoreTx) Categories(ctx context.Context) ([]*merge.Item, error) {
	return t.ItemsOfKind(ctx, merge.KindCategory)
}

func (t *syncStoreTx) CountOfKind(ctx context.Context, kind merge.Kind) (int, error) {
	var n int
	err := t.repo.db.squirrel.
		Select("COUNT(*)").
		From("sync_item").
		Where(sq.Eq{"user_api_key": t.apiKey, "kind": string(kind)}).
		RunWith(t.tx).
		QueryRowContext(ctx).
		Scan(&n)
	if err != nil {
		return 0, errors.Wrap(err, "error counting sync items")
	}
	return n, nil
}

func (t *syncStoreTx) ItemsOfKind(ctx context.Context, kind merge.Kind) ([]*merge.Item, error) {
	return t.queryItems(ctx, sq.Eq{"user_api_key": t.apiKey, "kind": string(kind)})
}

func (t *syncStoreTx) AllItems(ctx context.Context) ([]*merge.Item, error) {
	return t.queryItems(ctx, sq.Eq{"user_api_key": t.apiKey})
}

func (t *syncStoreTx) ItemsSince(ctx context.Context, seq int64) ([]*merge.Item, error) {
	return t.queryItems(ctx, sq.And{
		sq.Eq{"user_api_key": t.apiKey},
		sq.Or{sq.Gt{"seq": seq}, sq.Eq{"kind": string(merge.KindCategory)}},
	})
}

func (t *syncStoreTx) ItemsByKeys(ctx context.Context, keys map[merge.Kind][]string) ([]*merge.Item, error) {
	var out []*merge.Item
	for kind, ks := range keys {
		found, err := t.GetItems(ctx, kind, ks)
		if err != nil {
			return nil, err
		}
		for _, it := range found {
			out = append(out, it)
		}
	}
	return out, nil
}

func (t *syncStoreTx) ChildrenOf(ctx context.Context, mangaKeys []string) ([]*merge.Item, error) {
	var out []*merge.Item
	for start := 0; start < len(mangaKeys); start += sqlBatchSize {
		end := min(start+sqlBatchSize, len(mangaKeys))
		items, err := t.queryItems(ctx, sq.And{
			sq.Eq{"user_api_key": t.apiKey, "kind": []string{string(merge.KindChapter), string(merge.KindHistory)}},
			sq.Eq{"parent_key": mangaKeys[start:end]},
		})
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
	}
	return out, nil
}

func (t *syncStoreTx) queryItems(ctx context.Context, where sq.Sqlizer) ([]*merge.Item, error) {
	rows, err := t.repo.db.squirrel.
		Select(strings.Split(itemColumns, ", ")...).
		From("sync_item").
		Where(where).
		RunWith(t.tx).
		QueryContext(ctx)
	if err != nil {
		return nil, errors.Wrap(err, "error querying sync items")
	}
	defer rows.Close()

	var items []*merge.Item
	for rows.Next() {
		var (
			it   merge.Item
			kind string
			refs string
		)
		if err := rows.Scan(&kind, &it.Key, &it.ParentKey, &it.Name, &it.Version, &it.ModifiedAt, &it.Deleted, &refs, &it.Payload, &it.Seq, &it.OriginDevice); err != nil {
			return nil, errors.Wrap(err, "error scanning sync item")
		}
		it.Kind = merge.Kind(kind)
		if refs != "" {
			it.Refs = strings.Split(refs, refsSep)
		}
		items = append(items, &it)
	}
	return items, rows.Err()
}

func (t *syncStoreTx) Apply(ctx context.Context, res *merge.Result, device string) (int64, int, error) {
	if len(res.Writes) == 0 && len(res.Tombstones) == 0 {
		if !t.exists {
			if err := t.ensureStateForWrite(ctx); err != nil {
				return 0, 0, err
			}
		}
		return t.seq, 0, nil
	}

	newSeq := t.seq + 1
	if err := t.writeItems(ctx, res.Writes, newSeq, device); err != nil {
		return 0, 0, err
	}

	now := time.Now().UTC().Unix()
	applied := len(res.Writes) > 0
	appliedTombstones := 0
	for _, tb := range res.Tombstones {
		at := tombstoneTime(tb, now)
		q := t.repo.db.squirrel.
			Update("sync_item").
			Set("deleted", true).
			Set("modified_at", at).
			Set("seq", newSeq).
			Set("origin_device", device).
			Where(sq.Eq{"user_api_key": t.apiKey, "kind": string(tb.Kind), "key": tb.Key})
		if tb.At != 0 {
			q = q.Where(sq.LtOrEq{"modified_at": at})
		}
		result, err := q.RunWith(t.tx).ExecContext(ctx)
		if err != nil {
			return 0, 0, errors.Wrap(err, "error tombstoning item")
		}
		n, err := result.RowsAffected()
		if err != nil {
			return 0, 0, errors.Wrap(err, "error counting tombstoned items")
		}
		if n > 0 {
			applied = true
			appliedTombstones++
		}
	}

	if !applied {
		if !t.exists {
			if err := t.ensureStateForWrite(ctx); err != nil {
				return 0, 0, err
			}
		}
		return t.seq, appliedTombstones, nil
	}

	if err := t.ensureStateForWrite(ctx); err != nil {
		return 0, 0, err
	}
	_, err := t.repo.db.squirrel.
		Update("sync_state").
		Set("seq", newSeq).
		Set("updated_at", time.Now().UTC()).
		Where(sq.Eq{"user_api_key": t.apiKey}).
		RunWith(t.tx).
		ExecContext(ctx)
	if err != nil {
		return 0, 0, errors.Wrap(err, "error updating sync state")
	}
	t.seq = newSeq
	return newSeq, appliedTombstones, nil
}

func tombstoneTime(tb merge.Tombstone, now int64) int64 {
	if tb.At == 0 {
		return now
	}
	return min(tb.At, now)
}

const upsertItemSuffix = `ON CONFLICT (user_api_key, kind, key) DO UPDATE SET
	parent_key = EXCLUDED.parent_key, name = EXCLUDED.name, version = EXCLUDED.version,
	modified_at = EXCLUDED.modified_at, deleted = EXCLUDED.deleted, refs = EXCLUDED.refs,
	payload = EXCLUDED.payload, seq = EXCLUDED.seq, origin_device = EXCLUDED.origin_device`

// writeItems upserts rows. modernc sqlite binds thousands of parameters very slowly, so it
// gets a prepared single-row statement; Postgres is round-trip bound and gets multi-row batches.
func (t *syncStoreTx) writeItems(ctx context.Context, items []*merge.Item, seq int64, device string) error {
	if len(items) == 0 {
		return nil
	}
	if databaseDriver != "postgres" {
		stmt, err := t.tx.PrepareContext(ctx, `INSERT INTO sync_item (user_api_key, kind, key, parent_key, name, version, modified_at, deleted, refs, payload, seq, origin_device)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) `+upsertItemSuffix)
		if err != nil {
			return errors.Wrap(err, "error preparing sync item upsert")
		}
		defer stmt.Close()
		for _, it := range items {
			if _, err := stmt.ExecContext(ctx, t.apiKey, string(it.Kind), it.Key, it.ParentKey, it.Name, it.Version, it.ModifiedAt, false, strings.Join(it.Refs, refsSep), it.Payload, seq, device); err != nil {
				return errors.Wrap(err, "error writing sync item")
			}
		}
		return nil
	}

	// Postgres refuses to touch a row twice in one statement
	items = uniqueItems(items)
	const batch = 100
	for start := 0; start < len(items); start += batch {
		end := min(start+batch, len(items))
		ins := t.repo.db.squirrel.
			Insert("sync_item").
			Columns("user_api_key", "kind", "key", "parent_key", "name", "version", "modified_at", "deleted", "refs", "payload", "seq", "origin_device")
		for _, it := range items[start:end] {
			ins = ins.Values(t.apiKey, string(it.Kind), it.Key, it.ParentKey, it.Name, it.Version, it.ModifiedAt, false, strings.Join(it.Refs, refsSep), it.Payload, seq, device)
		}
		if _, err := ins.Suffix(upsertItemSuffix).RunWith(t.tx).ExecContext(ctx); err != nil {
			return errors.Wrap(err, "error writing sync items")
		}
	}
	return nil
}

func uniqueItems(items []*merge.Item) []*merge.Item {
	type id struct {
		kind merge.Kind
		key  string
	}
	seen := make(map[id]int, len(items))
	out := make([]*merge.Item, 0, len(items))
	for _, it := range items {
		k := id{it.Kind, it.Key}
		if i, ok := seen[k]; ok {
			out[i] = it
			continue
		}
		seen[k] = len(out)
		out = append(out, it)
	}
	return out
}

// EnsureState creates the key's sync_state row when it does not exist yet, so that a
// transaction that only reads the state before it writes still holds the row Postgres locks
// with FOR UPDATE. Without it a key whose store was never written has no row to lock, and a
// check-and-clear inside the transaction is only serialised in-process.
//
// It exists only for that lock: it leaves Exists reporting an unwritten store. Apply is the
// write path and creates the row through ensureStateForWrite, which does mark the store
// written; the two are deliberately named apart because their Exists() effects are opposite.
func (t *syncStoreTx) EnsureState(ctx context.Context) error {
	if t.exists || t.readOnly {
		return nil
	}
	seqBefore := t.seq
	now := time.Now().UTC()
	_, err := t.repo.db.squirrel.
		Insert("sync_state").
		Columns("user_api_key", "seq", "created_at", "updated_at").
		Values(t.apiKey, t.seq, now, now).
		Suffix("ON CONFLICT (user_api_key) DO NOTHING").
		RunWith(t.tx).
		ExecContext(ctx)
	if err != nil {
		return errors.Wrap(err, "error creating sync state")
	}
	// re-read: an insert that lost the race to another instance never locked its row. The row
	// existing is still not the same as the store having been written — only a seq above ours
	// means another writer got there first.
	if err := t.loadState(ctx); err != nil {
		return err
	}
	t.exists = t.seq > seqBefore
	return nil
}

// ensureStateForWrite creates the key's sync_state row for Apply, the write path: afterwards
// Exists reports a written store even when the merge had nothing to write, because the
// caller's seq becomes the store's seq. It is not EnsureState (which creates the same row and
// leaves Exists false), and it is unexported so it cannot be mistaken for it at a call site.
func (t *syncStoreTx) ensureStateForWrite(ctx context.Context) error {
	if t.exists {
		return nil
	}
	now := time.Now().UTC()
	_, err := t.repo.db.squirrel.
		Insert("sync_state").
		Columns("user_api_key", "seq", "created_at", "updated_at").
		Values(t.apiKey, t.seq, now, now).
		Suffix("ON CONFLICT (user_api_key) DO NOTHING").
		RunWith(t.tx).
		ExecContext(ctx)
	if err != nil {
		return errors.Wrap(err, "error creating sync state")
	}
	t.exists = true
	return nil
}

func (t *syncStoreTx) RenderCache(ctx context.Context) (*domain.RenderCache, error) {
	var (
		rc  domain.RenderCache
		seq sql.NullInt64
	)
	err := t.repo.db.squirrel.
		Select("data", "data_etag", "rendered_seq").
		From("sync_data").
		Where(sq.Eq{"user_api_key": t.apiKey}).
		RunWith(t.tx).
		QueryRowContext(ctx).
		Scan(&rc.Data, &rc.ETag, &seq)
	if err != nil {
		if stderrors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, errors.Wrap(err, "error reading render cache")
	}
	if seq.Valid {
		rc.RenderedSeq = &seq.Int64
	}
	return &rc, nil
}

func (t *syncStoreTx) SetRenderCache(ctx context.Context, data []byte, etag string, seq int64) error {
	now := time.Now().UTC()
	_, err := t.repo.db.squirrel.
		Insert("sync_data").
		Columns("user_api_key", "created_at", "updated_at", "data", "data_etag", "rendered_seq").
		Values(t.apiKey, now, now, data, etag, seq).
		Suffix("ON CONFLICT (user_api_key) DO UPDATE SET data = EXCLUDED.data, data_etag = EXCLUDED.data_etag, updated_at = EXCLUDED.updated_at, rendered_seq = EXCLUDED.rendered_seq").
		RunWith(t.tx).
		ExecContext(ctx)
	if err != nil {
		return errors.Wrap(err, "error writing render cache")
	}
	return t.repo.history.recordHistory(ctx, t.tx, t.apiKey, etag, data)
}

func (t *syncStoreTx) MarkRendered(ctx context.Context, seq int64) error {
	_, err := t.repo.db.squirrel.
		Update("sync_data").
		Set("rendered_seq", seq).
		Where(sq.Eq{"user_api_key": t.apiKey}).
		RunWith(t.tx).
		ExecContext(ctx)
	if err != nil {
		return errors.Wrap(err, "error marking render cache")
	}
	return nil
}

func (t *syncStoreTx) RawBlob(ctx context.Context) (*domain.RawBlob, error) {
	var (
		rb   domain.RawBlob
		etag sql.NullString
		seq  sql.NullInt64
	)
	err := t.repo.db.squirrel.
		Select("raw_data", "raw_etag", "raw_seq", "raw_pending").
		From("sync_data").
		Where(sq.Eq{"user_api_key": t.apiKey}).
		RunWith(t.tx).
		QueryRowContext(ctx).
		Scan(&rb.Data, &etag, &seq, &rb.Pending)
	if err != nil {
		if stderrors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, errors.Wrap(err, "error reading raw blob")
	}
	if !seq.Valid {
		return nil, nil
	}
	rb.ETag = etag.String
	rb.Seq = seq.Int64
	return &rb, nil
}

func (t *syncStoreTx) SetRawBlob(ctx context.Context, data []byte, etag string, seq int64, pending bool) error {
	if data == nil {
		data = []byte{} // a zero-byte upload is valid; nil violates NOT NULL columns
	}
	now := time.Now().UTC()
	// the INSERT arm needs a value for the NOT NULL render columns; never touch them on conflict
	_, err := t.repo.db.squirrel.
		Insert("sync_data").
		Columns("user_api_key", "created_at", "updated_at", "data", "data_etag", "raw_data", "raw_etag", "raw_seq", "raw_pending").
		Values(t.apiKey, now, now, []byte{}, "", data, etag, seq, pending).
		Suffix("ON CONFLICT (user_api_key) DO UPDATE SET raw_data = EXCLUDED.raw_data, raw_etag = EXCLUDED.raw_etag, raw_seq = EXCLUDED.raw_seq, raw_pending = EXCLUDED.raw_pending, updated_at = EXCLUDED.updated_at").
		RunWith(t.tx).
		ExecContext(ctx)
	if err != nil {
		return errors.Wrap(err, "error writing raw blob")
	}
	return t.repo.history.recordHistory(ctx, t.tx, t.apiKey, etag, data)
}

func (t *syncStoreTx) MarkRawCurrent(ctx context.Context, seq int64) error {
	_, err := t.repo.db.squirrel.
		Update("sync_data").
		Set("raw_seq", seq).
		Set("raw_pending", false).
		Where(sq.Eq{"user_api_key": t.apiKey}).
		RunWith(t.tx).
		ExecContext(ctx)
	if err != nil {
		return errors.Wrap(err, "error marking raw blob")
	}
	return nil
}

func (t *syncStoreTx) Clear(ctx context.Context) error {
	_, err := t.repo.db.squirrel.
		Delete("sync_item").
		Where(sq.Eq{"user_api_key": t.apiKey}).
		RunWith(t.tx).
		ExecContext(ctx)
	if err != nil {
		return errors.Wrap(err, "error clearing sync items")
	}
	return nil
}

func (t *syncStoreTx) SetDeviceCursor(ctx context.Context, dc domain.DeviceCursor) error {
	deviceKey := dc.Device.Key()
	if deviceKey == "" {
		return nil
	}
	now := time.Now().UTC()
	_, err := t.tx.ExecContext(ctx, `
		INSERT INTO sync_device (user_api_key, device_id, device_name, last_seen, last_cursor, protocol, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (user_api_key, device_id) DO UPDATE SET
			device_name = CASE WHEN EXCLUDED.device_name = '' THEN sync_device.device_name ELSE EXCLUDED.device_name END,
			last_seen   = EXCLUDED.last_seen,
			last_cursor = EXCLUDED.last_cursor,
			protocol    = EXCLUDED.protocol`,
		t.apiKey, deviceKey, dc.Device.Name, now, dc.Cursor, dc.Protocol, now)
	if err != nil {
		return errors.Wrap(err, "error updating device cursor")
	}
	return nil
}
