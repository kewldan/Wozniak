package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

const (
	connectTimeout   = 5 * time.Second
	statementTimeout = "10s"
	idleTxTimeout    = "30s"
	maxConns         = 10
)

// PoolConfig adds limits to a database URL. Values set in the URL win.
func PoolConfig(databaseURL string) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	// ParseConfig does not say whether its value came from the URL.
	if !strings.Contains(databaseURL, "pool_max_conns") {
		cfg.MaxConns = maxConns
	}
	limitConnect(cfg.ConnConfig)
	setDefault(cfg.ConnConfig.RuntimeParams, "statement_timeout", statementTimeout)
	setDefault(cfg.ConnConfig.RuntimeParams, "idle_in_transaction_session_timeout", idleTxTimeout)
	return cfg, nil
}

// MigrateURL applies migrations over a connection of its own, without the
// pool's statement timeout: building an index or an aggregate may take long.
func MigrateURL(ctx context.Context, databaseURL string) error {
	// The pool parser also accepts pool_* settings in the URL.
	pool, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return err
	}
	cfg := pool.ConnConfig
	limitConnect(cfg)
	cfg.RuntimeParams["statement_timeout"] = "0"
	db := stdlib.OpenDB(*cfg)
	err = Migrate(ctx, db)
	if closeErr := db.Close(); err == nil && closeErr != nil {
		return fmt.Errorf("close migration connection: %w", closeErr)
	}
	return err
}

func limitConnect(cfg *pgx.ConnConfig) {
	if cfg.ConnectTimeout == 0 {
		cfg.ConnectTimeout = connectTimeout
	}
}

func setDefault(params map[string]string, name, value string) {
	if _, set := params[name]; !set {
		params[name] = value
	}
}
