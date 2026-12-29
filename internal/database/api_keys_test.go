package database

import (
	"context"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

func TestAPIRepo_GetKeysReportsAListItCouldNotReadToTheEnd(t *testing.T) {
	db := newTestDB(t)
	mustExec(t, db, `DROP TABLE api_key`)
	mustExec(t, db, `CREATE TABLE api_key_source (n INTEGER, created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)`)
	mustExec(t, db, `INSERT INTO api_key_source (n) VALUES (1), (-9223372036854775808)`)
	mustExec(t, db, `CREATE VIEW api_key AS SELECT 'test' AS name, CAST(abs(n) AS TEXT) AS key, '{}' AS scopes, created_at FROM api_key_source`)
	repo := APIRepo{log: zerolog.Nop(), db: db}

	keys, err := repo.GetKeys(context.Background())

	if err == nil || !strings.Contains(err.Error(), "integer overflow") {
		t.Errorf("GetKeys() = %d keys, error %v; want the failed read of the second row reported", len(keys), err)
	}
}
