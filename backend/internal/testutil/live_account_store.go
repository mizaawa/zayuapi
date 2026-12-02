//go:build live

package testutil

import (
	"database/sql"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

// NewLiveAccountStore wires isolated SQL persistence and the production HTTP
// transport for credential-gated live tests. It never opens an on-disk DB.
func NewLiveAccountStore(t *testing.T) (service.AdminAccountRepository, service.HTTPUpstream, *dbent.Client, *sql.DB) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:live_provider_import?mode=memory&cache=shared&_pragma=foreign_keys(1)")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(entsql.OpenDB(dialect.SQLite, db))))
	t.Cleanup(func() { _ = client.Close() })
	// This side table is managed by SQL migrations, not Ent's schema builder.
	_, err = db.ExecContext(t.Context(), `CREATE TABLE scheduler_outbox (event_type TEXT, account_id INTEGER, group_id INTEGER, payload BLOB, dedup_key TEXT);
		CREATE UNIQUE INDEX scheduler_outbox_key ON scheduler_outbox(dedup_key) WHERE dedup_key IS NOT NULL`)
	require.NoError(t, err)

	return repository.NewAdminAccountRepository(client, db, nil), repository.NewHTTPUpstream(&config.Config{}), client, db
}
