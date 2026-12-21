package store_test

import (
	"context"
	"database/sql"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/kewldan/Wozniak/db/migrations"
)

func TestMigrationsUpDownUp(t *testing.T) {
	dsn := testDatabase(t)
	ctx := context.Background()

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatalf("set dialect: %v", err)
	}

	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("up: %v", err)
	}

	if err := goose.DownToContext(ctx, db, ".", 0); err != nil {
		t.Fatalf("down to 0: %v", err)
	}

	version, err := goose.GetDBVersionContext(ctx, db)
	if err != nil {
		t.Fatalf("get version after down: %v", err)
	}
	if version != 0 {
		t.Errorf("version after down = %d, want 0", version)
	}

	var left int
	err = db.QueryRowContext(ctx, `
		SELECT count(*)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public'
		  AND c.relname IN (
		    'jobs', 'runs', 'events', 'run_resources', 'run_samples',
		    'hosts', 'host_samples', 'job_notification_state', 'telegram_outbox',
		    'run_samples_hourly', 'run_samples_daily',
		    'host_samples_hourly', 'host_samples_daily'
		  )`).Scan(&left)
	if err != nil {
		t.Fatalf("check schema after down: %v", err)
	}
	if left != 0 {
		t.Errorf("schema objects left after down to 0: %d", left)
	}

	if err := goose.UpContext(ctx, db, "."); err != nil {
		t.Fatalf("up after down: %v", err)
	}

	var jobs sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('jobs')::text").Scan(&jobs); err != nil {
		t.Fatalf("check jobs table: %v", err)
	}
	if !jobs.Valid {
		t.Error("jobs table is missing after the second up")
	}
}