package database

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/SyncYomi/SyncYomi/internal/domain"
	"github.com/rs/zerolog"
)

func text(s string) *string { return &s }

func insertTestUsers(t *testing.T, db *DB) (first, second int) {
	t.Helper()
	repo := &UserRepo{log: zerolog.Nop(), db: db}
	mustExec(t, db, `INSERT INTO users (username, password) VALUES ('first', 'h1'), ('second', 'h2')`)
	for name, id := range map[string]*int{"first": &first, "second": &second} {
		u, err := repo.FindByUsername(context.Background(), name)
		if err != nil || u == nil {
			t.Fatalf("FindByUsername(%q) = %+v, %v", name, u, err)
		}
		*id = u.ID
	}
	return first, second
}

func TestUserRepo_Appearance(t *testing.T) {
	ctx := context.Background()

	forEachDriver(t, func(t *testing.T, db *DB) {
		repo := &UserRepo{log: zerolog.Nop(), db: db}
		first, second := insertTestUsers(t, db)

		t.Run("a user who never saved anything reads empty strings", func(t *testing.T) {
			got, err := repo.FindAppearance(ctx, first)

			if err != nil {
				t.Fatalf("FindAppearance() error = %v", err)
			}
			if want := (domain.Appearance{}); got != want {
				t.Errorf("FindAppearance() = %+v, want %+v", got, want)
			}
		})

		t.Run("saves the theme alone and keeps the mode", func(t *testing.T) {
			if _, err := repo.UpdateAppearance(ctx, first, domain.AppearanceUpdate{Mode: text("dark")}); err != nil {
				t.Fatalf("UpdateAppearance(mode) error = %v", err)
			}

			saved, err := repo.UpdateAppearance(ctx, first, domain.AppearanceUpdate{ColorTheme: text("sakura")})

			want := domain.Appearance{ColorTheme: "sakura", Mode: "dark"}
			if err != nil || saved != want {
				t.Fatalf("UpdateAppearance(theme) = %+v, %v, want %+v", saved, err, want)
			}
			if got, err := repo.FindAppearance(ctx, first); err != nil || got != want {
				t.Errorf("FindAppearance() = %+v, %v, want %+v", got, err, want)
			}
		})

		t.Run("saves the mode alone and keeps the theme", func(t *testing.T) {
			saved, err := repo.UpdateAppearance(ctx, first, domain.AppearanceUpdate{Mode: text("light")})

			want := domain.Appearance{ColorTheme: "sakura", Mode: "light"}
			if err != nil || saved != want {
				t.Fatalf("UpdateAppearance(mode) = %+v, %v, want %+v", saved, err, want)
			}
		})

		t.Run("saves both fields together", func(t *testing.T) {
			saved, err := repo.UpdateAppearance(ctx, first, domain.AppearanceUpdate{ColorTheme: text("nord"), Mode: text("system")})

			want := domain.Appearance{ColorTheme: "nord", Mode: "system"}
			if err != nil || saved != want {
				t.Fatalf("UpdateAppearance(both) = %+v, %v, want %+v", saved, err, want)
			}
			if got, err := repo.FindAppearance(ctx, first); err != nil || got != want {
				t.Errorf("FindAppearance() = %+v, %v, want %+v", got, err, want)
			}
		})

		t.Run("leaves other users alone", func(t *testing.T) {
			got, err := repo.FindAppearance(ctx, second)

			if err != nil || got != (domain.Appearance{}) {
				t.Errorf("FindAppearance(second) = %+v, %v, want empty", got, err)
			}
		})

		t.Run("reports an unknown user", func(t *testing.T) {
			if _, err := repo.FindAppearance(ctx, 9999); !errors.Is(err, domain.ErrUserNotFound) {
				t.Errorf("FindAppearance() error = %v, want ErrUserNotFound", err)
			}
			if _, err := repo.UpdateAppearance(ctx, 9999, domain.AppearanceUpdate{Mode: text("dark")}); !errors.Is(err, domain.ErrUserNotFound) {
				t.Errorf("UpdateAppearance() error = %v, want ErrUserNotFound", err)
			}
		})

		t.Run("refuses an empty update without touching the row", func(t *testing.T) {
			if _, err := repo.UpdateAppearance(ctx, first, domain.AppearanceUpdate{}); err == nil {
				t.Error("UpdateAppearance() error = nil, want an error")
			}
			if got, _ := repo.FindAppearance(ctx, first); got != (domain.Appearance{ColorTheme: "nord", Mode: "system"}) {
				t.Errorf("FindAppearance() = %+v, want the earlier values", got)
			}
		})
	})
}

func dropAppearanceColumns(t *testing.T, db *DB) {
	t.Helper()
	mustExec(t, db, `ALTER TABLE users DROP COLUMN color_theme`)
	mustExec(t, db, `ALTER TABLE users DROP COLUMN appearance_mode`)
}

func assertAppearanceMigrated(t *testing.T, db *DB) {
	t.Helper()
	ctx := context.Background()
	repo := &UserRepo{log: zerolog.Nop(), db: db}
	user, err := repo.FindByUsername(ctx, "old")
	if err != nil || user == nil || user.Password != "h" {
		t.Fatalf("FindByUsername() = %+v, %v, want the user from before the upgrade", user, err)
	}
	if got, err := repo.FindAppearance(ctx, user.ID); err != nil || got != (domain.Appearance{}) {
		t.Fatalf("FindAppearance() = %+v, %v, want empty strings for the old user", got, err)
	}
	want := domain.Appearance{ColorTheme: "sakura", Mode: "dark"}
	saved, err := repo.UpdateAppearance(ctx, user.ID, domain.AppearanceUpdate{ColorTheme: text("sakura"), Mode: text("dark")})
	if err != nil || saved != want {
		t.Errorf("UpdateAppearance() = %+v, %v, want %+v", saved, err, want)
	}
}

func TestSQLiteMigrationAddsAppearanceKeepingUsers(t *testing.T) {
	db := newTestDB(t)
	dropAppearanceColumns(t, db)
	mustExec(t, db, `INSERT INTO users (username, password) VALUES ('old', 'h')`)
	mustExec(t, db, fmt.Sprintf("PRAGMA user_version = %d", len(sqliteMigrations)-1))

	if err := db.migrateSQLite(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	assertAppearanceMigrated(t, db)
}

func TestPostgresMigrationAddsAppearanceKeepingUsers(t *testing.T) {
	db := newTestPostgresDB(t)
	dropAppearanceColumns(t, db)
	mustExec(t, db, `INSERT INTO users (username, password) VALUES ('old', 'h')`)
	mustExec(t, db, fmt.Sprintf("UPDATE schema_migrations SET version = %d", len(postgresMigrations)-1))

	if err := db.migratePostgres(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	assertAppearanceMigrated(t, db)
}

func TestSQLiteMigratedUsersTableMatchesTheFreshSchema(t *testing.T) {
	fresh := sqliteColumns(t, newTestDB(t), "users")
	migrated := newTestDB(t)
	dropAppearanceColumns(t, migrated)
	mustExec(t, migrated, fmt.Sprintf("PRAGMA user_version = %d", len(sqliteMigrations)-1))

	if err := migrated.migrateSQLite(); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	got := sqliteColumns(t, migrated, "users")
	if len(fresh) == 0 || fmt.Sprint(got) != fmt.Sprint(fresh) {
		t.Errorf("migrated columns:\n got %v\nwant %v", got, fresh)
	}
}
