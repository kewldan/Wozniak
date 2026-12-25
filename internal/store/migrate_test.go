package store_test

import (
	"database/sql"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/kewldan/Wozniak/internal/store"
)

func TestMigrationRoundTrip(t *testing.T) {
	db, err := sql.Open("pgx", testDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	ctx := t.Context()
	version := func() int64 {
		t.Helper()
		v, err := goose.GetDBVersionContext(ctx, db)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}

	if err := store.Migrate(ctx, db); err != nil {
		t.Fatalf("first up: %v", err)
	}
	latest := version()
	if latest == 0 {
		t.Fatal("first up applied no migrations")
	}
	if err := goose.DownToContext(ctx, db, ".", 0); err != nil {
		t.Fatalf("down to 0: %v", err)
	}
	if v := version(); v != 0 {
		t.Fatalf("after rollback: version %d, want 0", v)
	}
	if err := store.Migrate(ctx, db); err != nil {
		t.Fatalf("second up: %v", err)
	}
	if v := version(); v != latest {
		t.Fatalf("after second up: version %d, want %d", v, latest)
	}
}

// A NO TRANSACTION migration interrupted halfway runs again from its start.
func TestInterruptedAggregateMigrationsCanBeRepeated(t *testing.T) {
	db, err := sql.Open("pgx", testDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	ctx := t.Context()
	if err := store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	for _, version := range []int64{3, 8} {
		if err := goose.DownToContext(ctx, db, ".", version); err != nil {
			t.Fatal(err)
		}
		// Everything was created, but the version was not recorded.
		if _, err := db.ExecContext(ctx, "DELETE FROM goose_db_version WHERE version_id = $1", version); err != nil {
			t.Fatal(err)
		}
		if err := store.Migrate(ctx, db); err != nil {
			t.Fatalf("repeat version %d: %v", version, err)
		}
	}
}
