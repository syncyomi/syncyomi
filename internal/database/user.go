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
)

type UserRepo struct {
	log zerolog.Logger
	db  *DB
}

func NewUserRepo(log logger.Logger, db *DB) domain.UserRepo {
	return &UserRepo{
		log: log.With().Str("repo", "user").Logger(),
		db:  db,
	}
}

func (r *UserRepo) GetUserCount(ctx context.Context) (int, error) {
	queryBuilder := r.db.squirrel.Select("count(*)").From("users")

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return 0, errors.Wrap(err, "error building query")
	}

	row := r.db.handler.QueryRowContext(ctx, query, args...)
	if err := row.Err(); err != nil {
		return 0, errors.Wrap(err, "error executing query")
	}

	result := 0
	if err := row.Scan(&result); err != nil {
		return 0, errors.Wrap(err, "error scanning row")
	}

	return result, nil
}

func (r *UserRepo) FindByUsername(ctx context.Context, username string) (*domain.User, error) {
	queryBuilder := r.db.squirrel.
		Select("id", "username", "password", "password_stamp").
		From("users").
		Where(sq.Eq{"username": username})

	return r.findOne(ctx, queryBuilder)
}

func (r *UserRepo) findOne(ctx context.Context, queryBuilder sq.SelectBuilder) (*domain.User, error) {
	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return nil, errors.Wrap(err, "error building query")
	}

	var user domain.User

	row := r.db.handler.QueryRowContext(ctx, query, args...)
	if err := row.Scan(&user.ID, &user.Username, &user.Password, &user.Stamp); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		return nil, errors.Wrap(err, "error scanning row")
	}

	return &user, nil
}

// Postgres at its default READ COMMITTED lets two concurrent conditional inserts both find the users table empty.
var firstUserTxOptions = &sql.TxOptions{Isolation: sql.LevelSerializable}

func (r *UserRepo) StoreFirst(ctx context.Context, user domain.User) error {
	firstUser := sq.
		Select().
		Column(sq.Expr("?, ?, ?", user.Username, user.Password, user.Stamp)).
		Where("NOT EXISTS (SELECT 1 FROM users)")

	query, args, err := r.db.squirrel.
		Insert("users").
		Columns("username", "password", "password_stamp").
		Select(firstUser).
		ToSql()
	if err != nil {
		return errors.Wrap(err, "error building query")
	}

	tx, err := r.db.handler.BeginTx(ctx, firstUserTxOptions)
	if err != nil {
		return errors.Wrap(err, "error starting transaction")
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, query, args...)
	if lostFirstUserRace(err) {
		return domain.ErrUserExists
	}
	if err != nil {
		return errors.Wrap(err, "error executing query")
	}

	stored, err := result.RowsAffected()
	if err != nil {
		return errors.Wrap(err, "error reading affected rows")
	}
	if stored == 0 {
		return domain.ErrUserExists
	}

	err = tx.Commit()
	if lostFirstUserRace(err) {
		return domain.ErrUserExists
	}
	if err != nil {
		return errors.Wrap(err, "error committing transaction")
	}

	return nil
}

func (r *UserRepo) FindFirst(ctx context.Context) (*domain.User, error) {
	queryBuilder := r.db.squirrel.
		Select("id", "username", "password", "password_stamp").
		From("users").
		OrderBy("id ASC").
		Limit(1)

	return r.findOne(ctx, queryBuilder)
}

func (r *UserRepo) UpdatePassword(ctx context.Context, id int, hash, stamp string) error {
	queryBuilder := r.db.squirrel.
		Update("users").
		Set("password", hash).
		Set("password_stamp", stamp).
		Where(sq.Eq{"id": id})

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return errors.Wrap(err, "error building query")
	}

	result, err := r.db.handler.ExecContext(ctx, query, args...)
	if err != nil {
		return errors.Wrap(err, "error executing query")
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return errors.Wrap(err, "error reading affected rows")
	}
	if affected == 0 {
		return errors.New("no user with id %d", id)
	}

	return nil
}

func (r *UserRepo) RehashPassword(ctx context.Context, id int, oldHash, newHash string) (bool, error) {
	legacyStamp := domain.User{Password: oldHash}.LegacyPasswordStamp()

	queryBuilder := r.db.squirrel.
		Update("users").
		Set("password", newHash).
		Set("password_stamp", sq.Expr("CASE WHEN password_stamp = '' THEN ? ELSE password_stamp END", legacyStamp)).
		Where(sq.Eq{"id": id, "password": oldHash})

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return false, errors.Wrap(err, "error building query")
	}

	result, err := r.db.handler.ExecContext(ctx, query, args...)
	if err != nil {
		return false, errors.Wrap(err, "error executing query")
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return false, errors.Wrap(err, "error reading affected rows")
	}

	return affected > 0, nil
}

const postgresSerializationFailure = "40001"

func lostFirstUserRace(err error) bool {
	var pqErr *pq.Error
	return stderrors.As(err, &pqErr) && pqErr.Code == postgresSerializationFailure
}

func (r *UserRepo) FindAppearance(ctx context.Context, id int) (domain.Appearance, error) {
	query, args, err := r.db.squirrel.
		Select("color_theme", "appearance_mode").
		From("users").
		Where(sq.Eq{"id": id}).
		ToSql()
	if err != nil {
		return domain.Appearance{}, errors.Wrap(err, "error building query")
	}

	return scanAppearance(r.db.handler.QueryRowContext(ctx, query, args...))
}

func (r *UserRepo) UpdateAppearance(ctx context.Context, id int, update domain.AppearanceUpdate) (domain.Appearance, error) {
	if err := update.Validate(); err != nil {
		return domain.Appearance{}, err
	}

	queryBuilder := r.db.squirrel.
		Update("users").
		Where(sq.Eq{"id": id}).
		Suffix("RETURNING color_theme, appearance_mode")
	if update.ColorTheme != nil {
		queryBuilder = queryBuilder.Set("color_theme", *update.ColorTheme)
	}
	if update.Mode != nil {
		queryBuilder = queryBuilder.Set("appearance_mode", *update.Mode)
	}

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return domain.Appearance{}, errors.Wrap(err, "error building query")
	}

	return scanAppearance(r.db.handler.QueryRowContext(ctx, query, args...))
}

func scanAppearance(row *sql.Row) (domain.Appearance, error) {
	var appearance domain.Appearance
	if err := row.Scan(&appearance.ColorTheme, &appearance.Mode); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Appearance{}, domain.ErrUserNotFound
		}

		return domain.Appearance{}, errors.Wrap(err, "error scanning row")
	}

	return appearance, nil
}
