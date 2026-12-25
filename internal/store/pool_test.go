package store_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kewldan/Wozniak/internal/store"
)

func TestPoolLimitsStatementsButNotMigrations(t *testing.T) {
	dsn := testDatabase(t)
	if err := store.MigrateURL(t.Context(), dsn+"&pool_max_conns=2"); err != nil {
		t.Fatal(err)
	}
	cfg, err := store.PoolConfig(dsn + "&statement_timeout=50")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(t.Context(), "SELECT pg_sleep(5)"); err == nil {
		t.Fatal("a slow statement was not canceled")
	}
}
