package database

import (
	"context"
	"database/sql"
	"testing"

	sq "github.com/Masterminds/squirrel"
	"github.com/rs/zerolog"
)

func TestSQLiteWritersQueueForThirtySeconds(t *testing.T) {
	db := newTestDB(t)

	var busyTimeoutMs int64
	if err := db.handler.QueryRow(`PRAGMA busy_timeout`).Scan(&busyTimeoutMs); err != nil {
		t.Fatal(err)
	}

	if want := int64(30_000); busyTimeoutMs != want {
		t.Errorf("busy_timeout = %d ms, want %d ms", busyTimeoutMs, want)
	}
}

func TestSQLiteEveryPooledConnectionGetsTheTunedPragmas(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	first, err := db.handler.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := db.handler.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	tests := []struct {
		pragma string
		want   int64
	}{
		{pragma: "synchronous", want: 1},
		{pragma: "cache_size", want: -8192},
		{pragma: "temp_store", want: 0},
		{pragma: "journal_size_limit", want: 67108864},
	}
	for _, tt := range tests {
		for name, conn := range map[string]*sql.Conn{"first": first, "second": second} {
			t.Run(tt.pragma+"/"+name, func(t *testing.T) {
				var got int64
				if err := conn.QueryRowContext(ctx, "PRAGMA "+tt.pragma).Scan(&got); err != nil {
					t.Fatal(err)
				}
				if got != tt.want {
					t.Errorf("PRAGMA %s = %d, want %d", tt.pragma, got, tt.want)
				}
			})
		}
	}
}

func TestSQLiteUsesFullSynchronousWhenWALIsRefused(t *testing.T) {
	databaseDriver = "sqlite"
	db := &DB{
		squirrel: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
		log:      zerolog.Nop(),
		Driver:   "sqlite",
		DSN:      ":memory:",
	}
	db.ctx, db.cancel = context.WithCancel(context.Background())
	if err := db.openSQLite(); err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	var journalMode string
	if err := db.handler.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		t.Fatal(err)
	}
	var synchronous int64
	if err := db.handler.QueryRow(`PRAGMA synchronous`).Scan(&synchronous); err != nil {
		t.Fatal(err)
	}

	if journalMode == "wal" {
		t.Fatalf("journal_mode = wal, want a database that refuses WAL")
	}
	if want := int64(2); synchronous != want {
		t.Errorf("PRAGMA synchronous = %d without WAL, want %d (FULL)", synchronous, want)
	}
}

func TestToNullString(t *testing.T) {
	tests := []struct {
		name      string
		in        string
		want      string
		wantValid bool
	}{
		{name: "empty is null", in: "", want: "", wantValid: false},
		{name: "value is valid", in: "syncyomi", want: "syncyomi", wantValid: true},
		{name: "whitespace is valid", in: " ", want: " ", wantValid: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toNullString(tt.in)
			if got.String != tt.want || got.Valid != tt.wantValid {
				t.Errorf("toNullString(%q) = {String: %q, Valid: %v}, want {String: %q, Valid: %v}",
					tt.in, got.String, got.Valid, tt.want, tt.wantValid)
			}
		})
	}
}

func TestToNullInt32(t *testing.T) {
	tests := []struct {
		name      string
		in        int32
		wantValid bool
	}{
		{name: "zero is null", in: 0, wantValid: false},
		{name: "positive is valid", in: 42, wantValid: true},
		{name: "negative is valid", in: -1, wantValid: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toNullInt32(tt.in)
			if got.Int32 != tt.in || got.Valid != tt.wantValid {
				t.Errorf("toNullInt32(%d) = {Int32: %d, Valid: %v}, want {Int32: %d, Valid: %v}",
					tt.in, got.Int32, got.Valid, tt.in, tt.wantValid)
			}
		})
	}
}

func TestToNullInt64(t *testing.T) {
	tests := []struct {
		name      string
		in        int64
		wantValid bool
	}{
		{name: "zero is null", in: 0, wantValid: false},
		{name: "positive is valid", in: 9000000000, wantValid: true},
		{name: "negative is valid", in: -1, wantValid: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toNullInt64(tt.in)
			if got.Int64 != tt.in || got.Valid != tt.wantValid {
				t.Errorf("toNullInt64(%d) = {Int64: %d, Valid: %v}, want {Int64: %d, Valid: %v}",
					tt.in, got.Int64, got.Valid, tt.in, tt.wantValid)
			}
		})
	}
}

func TestToNullFloat64(t *testing.T) {
	tests := []struct {
		name      string
		in        float64
		wantValid bool
	}{
		{name: "zero is null", in: 0, wantValid: false},
		{name: "positive is valid", in: 1.5, wantValid: true},
		{name: "negative is valid", in: -1.5, wantValid: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := toNullFloat64(tt.in)
			if got.Float64 != tt.in || got.Valid != tt.wantValid {
				t.Errorf("toNullFloat64(%v) = {Float64: %v, Valid: %v}, want {Float64: %v, Valid: %v}",
					tt.in, got.Float64, got.Valid, tt.in, tt.wantValid)
			}
		})
	}
}

func TestDataSourceName(t *testing.T) {
	tests := []struct {
		name       string
		configPath string
		dbName     string
		want       string
	}{
		{
			name:       "default",
			configPath: "",
			dbName:     "syncyomi.db",
			want:       "syncyomi.db",
		},
		{
			name:       "path_1",
			configPath: "/config",
			dbName:     "syncyomi.db",
			want:       "/config/syncyomi.db",
		},
		{
			name:       "path_2",
			configPath: "/config/",
			dbName:     "syncyomi.db",
			want:       "/config/syncyomi.db",
		},
		{
			name:       "path_3",
			configPath: "/config//",
			dbName:     "syncyomi.db",
			want:       "/config/syncyomi.db",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := dataSourceName(tt.configPath, tt.dbName)
			if got != tt.want {
				t.Errorf("dataSourceName() = %q, want %q", got, tt.want)
			}
		})
	}
}
