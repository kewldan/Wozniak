package integration

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/store"
)

const (
	testURLEnv = "WOZNIAK_TEST_DATABASE_URL"
	devURLEnv  = "WOZNIAK_DATABASE_URL"
	testJobID  = "nightly-backup"
	testToken  = "integration-token-0123456789abcdef"
)

func testJobs() []config.JobSpec {
	return []config.JobSpec{{
		ID:            testJobID,
		Name:          "Nightly database backup",
		StartInterval: time.Hour,
		MaxDuration:   time.Minute,
		StartGrace:    time.Minute,
	}}
}

func openPool(t *testing.T, specs []config.JobSpec) *pgxpool.Pool {
	t.Helper()

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL(t))
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)

	db := stdlib.OpenDBFromPool(pool)
	err = store.Migrate(ctx, db)
	_ = db.Close()
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}

	if len(specs) > 0 {
		if _, err := store.SyncJobs(ctx, pool, specs); err != nil {
			t.Fatalf("sync jobs: %v", err)
		}
	}

	return pool
}

func databaseURL(t *testing.T) string {
	t.Helper()

	base := os.Getenv(testURLEnv)
	if base == "" {
		base = os.Getenv(devURLEnv)
	}
	if base == "" {
		t.Skip("neither WOZNIAK_TEST_DATABASE_URL nor WOZNIAK_DATABASE_URL is set")
	}

	ctx := context.Background()

	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect admin: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close(ctx) })

	name := fmt.Sprintf("wozniak_it_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
	})

	parsed, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parse database url: %v", err)
	}
	parsed.Path = "/" + name

	return parsed.String()
}

func count(t *testing.T, pool *pgxpool.Pool, query string) int {
	t.Helper()

	var total int
	if err := pool.QueryRow(context.Background(), query).Scan(&total); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}

	return total
}
