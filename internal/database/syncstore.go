package database

import (
	"context"
	"database/sql"
	stderrors "errors"
	"maps"
	"slices"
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
	refsSep         = "\x1f"
	sqlBatchSize    = 500
	maxLookupParams = 1000
	maxLookupKinds  = 200
	itemColumns     = "kind, key, parent_key, name, version, modified_at, deleted, refs, payload, seq, origin_device"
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

func (t *syncStoreTx) rowLockClause() string {
	if databaseDriver == "postgres" && !t.readOnly {
		return " FOR UPDATE"
	}
	return ""
}

func (t *syncStoreTx) loadState(ctx context.Context) error {
	query := `SELECT seq FROM sync_state WHERE user_api_key = $1` + t.rowLockClause()
	err := t.tx.QueryRowContext(ctx, query, t.apiKey).Scan(&t.seq)
	switch {
	case err == nil:
		t.exists = true
	case stderrors.Is(err, sql.ErrNoRows):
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

func (t *syncStoreTx) LiveItemRefsOfKind(ctx context.Context, kind merge.Kind) ([]domain.ItemRef, error) {
	return t.queryRefs(ctx, sq.Eq{"user_api_key": t.apiKey, "kind": string(kind), "deleted": false})
}

func (t *syncStoreTx) ChildRefsOf(ctx context.Context, mangaKeys []string) ([]domain.ItemRef, error) {
	return queryChildren(t.apiKey, mangaKeys, func(where sq.Sqlizer) ([]domain.ItemRef, error) {
		return t.queryRefs(ctx, where)
	})
}

func (t *syncStoreTx) queryRefs(ctx context.Context, where sq.Sqlizer) ([]domain.ItemRef, error) {
	rows, err := t.repo.db.squirrel.
		Select("kind", "key", "parent_key", "seq", "deleted").
		From("sync_item").
		Where(where).
		RunWith(t.tx).
		QueryContext(ctx)
	if err != nil {
		return nil, errors.Wrap(err, "error querying sync item refs")
	}
	defer rows.Close()

	var refs []domain.ItemRef
	for rows.Next() {
		var (
			ref  domain.ItemRef
			kind string
		)
		if err := rows.Scan(&kind, &ref.Key, &ref.ParentKey, &ref.Seq, &ref.Deleted); err != nil {
			return nil, errors.Wrap(err, "error scanning sync item ref")
		}
		ref.Kind = merge.Kind(kind)
		refs = append(refs, ref)
	}
	return refs, rows.Err()
}

func (t *syncStoreTx) ItemsOfKind(ctx context.Context, kind merge.Kind) ([]*merge.Item, error) {
	return t.queryItems(ctx, sq.Eq{"user_api_key": t.apiKey, "kind": string(kind)})
}

func (t *syncStoreTx) ItemsOfCustomKinds(ctx context.Context) ([]*merge.Item, error) {
	builtin := make([]string, len(merge.BuiltinKinds))
	for i, kind := range merge.BuiltinKinds {
		builtin[i] = string(kind)
	}
	return t.queryItems(ctx, sq.And{
		sq.Eq{"user_api_key": t.apiKey},
		sq.NotEq{"kind": builtin},
	})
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
	for _, batch := range batchKeys(keys) {
		groups := make(sq.Or, 0, len(batch))
		for _, group := range batch {
			groups = append(groups, sq.And{sq.Eq{"kind": string(group.kind)}, sq.Eq{"key": group.keys}})
		}
		found, err := t.queryItems(ctx, sq.And{sq.Eq{"user_api_key": t.apiKey}, groups})
		if err != nil {
			return nil, err
		}
		out = append(out, found...)
	}
	return out, nil
}

type kindKeys struct {
	kind merge.Kind
	keys []string
}

func batchKeys(keys map[merge.Kind][]string) [][]kindKeys {
	var batches [][]kindKeys
	var batch []kindKeys
	params := 0
	for _, kind := range slices.Sorted(maps.Keys(keys)) {
		for rest := keys[kind]; len(rest) > 0; {
			room := maxLookupParams - params - 1
			if room < 1 || len(batch) == maxLookupKinds {
				batches = append(batches, batch)
				batch, params = nil, 0
				continue
			}
			n := min(room, len(rest))
			batch = append(batch, kindKeys{kind: kind, keys: rest[:n]})
			params += 1 + n
			rest = rest[n:]
		}
	}
	if len(batch) > 0 {
		batches = append(batches, batch)
	}
	return batches
}

func (t *syncStoreTx) ChildrenOf(ctx context.Context, mangaKeys []string) ([]*merge.Item, error) {
	return queryChildren(t.apiKey, mangaKeys, func(where sq.Sqlizer) ([]*merge.Item, error) {
		return t.queryItems(ctx, where)
	})
}

func queryChildren[T any](apiKey string, mangaKeys []string, query func(where sq.Sqlizer) ([]T, error)) ([]T, error) {
	var out []T
	for start := 0; start < len(mangaKeys); start += sqlBatchSize {
		end := min(start+sqlBatchSize, len(mangaKeys))
		found, err := query(sq.And{
			sq.Eq{"user_api_key": apiKey, "kind": []string{string(merge.KindChapter), string(merge.KindHistory)}},
			sq.Eq{"parent_key": mangaKeys[start:end]},
		})
		if err != nil {
			return nil, err
		}
		out = append(out, found...)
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
			if err := t.ensureState(ctx); err != nil {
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
			if err := t.ensureState(ctx); err != nil {
				return 0, 0, err
			}
		}
		return t.seq, appliedTombstones, nil
	}

	if err := t.ensureState(ctx); err != nil {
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

// writeItems gives SQLite a prepared single-row statement because modernc binds thousands of parameters very slowly.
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

// uniqueItems exists because Postgres refuses to touch a row twice in one statement.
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

func (t *syncStoreTx) ensureState(ctx context.Context) error {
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

func (t *syncStoreTx) RawState(ctx context.Context) (*domain.RawState, error) {
	var (
		st   domain.RawState
		etag sql.NullString
		seq  sql.NullInt64
	)
	err := t.repo.db.squirrel.
		Select("raw_etag", "raw_seq", "raw_pending").
		From("sync_data").
		Where(sq.Eq{"user_api_key": t.apiKey}).
		RunWith(t.tx).
		QueryRowContext(ctx).
		Scan(&etag, &seq, &st.Pending)
	if err != nil {
		if stderrors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, errors.Wrap(err, "error reading raw state")
	}
	if !seq.Valid {
		return nil, nil
	}
	st.ETag = etag.String
	st.Seq = seq.Int64
	return &st, nil
}

func (t *syncStoreTx) RenderState(ctx context.Context) (*domain.RenderState, error) {
	var (
		st  domain.RenderState
		seq sql.NullInt64
	)
	err := t.repo.db.squirrel.
		Select("data_etag", "rendered_seq").
		From("sync_data").
		Where(sq.Eq{"user_api_key": t.apiKey}).
		RunWith(t.tx).
		QueryRowContext(ctx).
		Scan(&st.ETag, &seq)
	if err != nil {
		if stderrors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, errors.Wrap(err, "error reading render state")
	}
	if seq.Valid {
		st.RenderedSeq = &seq.Int64
	}
	return &st, nil
}

func (t *syncStoreTx) SetRawBlob(ctx context.Context, data []byte, etag string, seq int64, pending bool) error {
	if data == nil {
		data = []byte{}
	}
	now := time.Now().UTC()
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
		INSERT INTO sync_device (user_api_key, device_id, device_name, app_name, app_version, last_seen, last_cursor, protocol, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (user_api_key, device_id) DO UPDATE SET
			device_name = CASE WHEN EXCLUDED.device_name = '' THEN sync_device.device_name ELSE EXCLUDED.device_name END,
			app_name    = CASE WHEN EXCLUDED.app_name = '' THEN sync_device.app_name ELSE EXCLUDED.app_name END,
			app_version = CASE WHEN EXCLUDED.app_version = '' THEN sync_device.app_version ELSE EXCLUDED.app_version END,
			last_seen   = EXCLUDED.last_seen,
			last_cursor = EXCLUDED.last_cursor,
			protocol    = EXCLUDED.protocol`,
		t.apiKey, deviceKey, dc.Device.Name, dc.Device.AppName, dc.Device.AppVersion, now, dc.Cursor, dc.Protocol, now)
	if err != nil {
		return errors.Wrap(err, "error updating device cursor")
	}
	return nil
}
