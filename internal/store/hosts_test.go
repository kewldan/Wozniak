package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/kewldan/Wozniak/internal/config"
	"github.com/kewldan/Wozniak/internal/store"
)

func TestHostsSyncAndChecks(t *testing.T) {
	pool := startServer(t, testDatabase(t), eventSpecs())
	queries := store.New(pool)
	ctx := context.Background()

	hosts := []config.HostSpec{{Name: "m3105", Address: "host.docker.internal:9105"}, {Name: "vm-02", Address: "vm-02:9105"}}
	if _, err := store.SyncHosts(ctx, pool, hosts); err != nil {
		t.Fatal(err)
	}
	rows, err := queries.ListHosts(ctx)
	if err != nil || len(rows) != 2 || rows[0].State != "unknown" || rows[0].LastCheckedAt != nil {
		t.Fatalf("hosts after sync = %+v, %v; want two unknown hosts", rows, err)
	}

	since := time.Now().UTC().Truncate(time.Microsecond)
	checked := since.Add(15 * time.Second)
	started := since.Add(-time.Hour)
	version := "v1.0.0"
	if err := queries.RecordHostCheck(ctx, store.RecordHostCheckParams{
		Name: "m3105", State: "online", StateSince: since, CheckedAt: &checked,
		SeenAt: &checked, AgentVersion: &version, AgentStartedAt: &started,
	}); err != nil {
		t.Fatal(err)
	}
	later := checked.Add(15 * time.Second)
	refused := "connection refused"
	if err := queries.RecordHostCheck(ctx, store.RecordHostCheckParams{
		Name: "m3105", State: "online", StateSince: since, CheckedAt: &later, LastError: &refused,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := queries.GetHost(ctx, "m3105")
	if err != nil {
		t.Fatal(err)
	}
	if !got.LastCheckedAt.Equal(later) || !got.LastSeenAt.Equal(checked) || *got.AgentVersion != version ||
		!got.AgentStartedAt.Equal(started) || *got.LastError != refused {
		t.Fatalf("host after a failed poll = %+v, want the last answer kept and the error noted", got)
	}

	if err := queries.RecordHostCheck(ctx, store.RecordHostCheckParams{Name: "m3105", State: "broken", StateSince: since, CheckedAt: &later}); err == nil {
		t.Fatal("RecordHostCheck accepted an unknown state")
	}

	removed, err := store.SyncHosts(ctx, pool, hosts[1:])
	if err != nil || removed != 1 {
		t.Fatalf("SyncHosts removed %d, %v; want 1", removed, err)
	}
	if _, err := queries.GetHost(ctx, "m3105"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("GetHost(removed) error = %v, want no rows", err)
	}

	if _, err := store.SyncHosts(ctx, pool, hosts); err != nil {
		t.Fatal(err)
	}
	back, err := queries.GetHost(ctx, "m3105")
	if err != nil || back.State != "unknown" || back.LastError != nil || !back.StateSince.After(since) || !back.LastSeenAt.Equal(checked) {
		t.Fatalf("host back after removal = %+v, %v; want unknown from now with its history", back, err)
	}

	if _, err := store.SyncHosts(ctx, pool, nil); err != nil {
		t.Fatal(err)
	}
	if rows, _ := queries.ListHosts(ctx); len(rows) != 0 {
		t.Fatalf("hosts after removing all = %+v", rows)
	}
}
