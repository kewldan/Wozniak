package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kewldan/Wozniak/internal/config"
)

func SyncJobs(ctx context.Context, pool *pgxpool.Pool, specs []config.JobSpec) (int64, error) {
	if len(specs) == 0 {
		return 0, errors.New("jobs list is empty")
	}

	now := time.Now().UTC()

	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin jobs sync: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	queries := New(tx)
	keepIDs := make([]string, 0, len(specs))

	for _, spec := range specs {
		_, err := queries.UpsertJob(ctx, UpsertJobParams{
			ID:                   spec.ID,
			Name:                 spec.Name,
			StartIntervalSeconds: int32(spec.StartInterval / time.Second),
			MaxDurationSeconds:   int32(spec.MaxDuration / time.Second),
			StartGraceSeconds:    int32(spec.StartGrace / time.Second),
			FinishGraceSeconds:   int32(spec.FinishGrace / time.Second),
			MonitoringSince:      now,
		})
		if err != nil {
			return 0, fmt.Errorf("upsert job %q: %w", spec.ID, err)
		}

		keepIDs = append(keepIDs, spec.ID)
	}

	removed, err := queries.RemoveJobsExcept(ctx, RemoveJobsExceptParams{
		RemovedAt: &now,
		KeepIds:   keepIDs,
	})
	if err != nil {
		return 0, fmt.Errorf("remove jobs: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit jobs sync: %w", err)
	}

	return removed, nil
}

func SyncHosts(ctx context.Context, pool *pgxpool.Pool, specs []config.HostSpec) (int64, error) {
	now := time.Now().UTC()

	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin hosts sync: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	queries := New(tx)
	keepNames := make([]string, 0, len(specs))

	for _, spec := range specs {
		if err := queries.UpsertHost(ctx, UpsertHostParams{Name: spec.Name, Now: now}); err != nil {
			return 0, fmt.Errorf("upsert host %q: %w", spec.Name, err)
		}
		keepNames = append(keepNames, spec.Name)
	}

	removed, err := queries.RemoveHostsExcept(ctx, RemoveHostsExceptParams{
		RemovedAt: &now,
		KeepNames: keepNames,
	})
	if err != nil {
		return 0, fmt.Errorf("remove hosts: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit hosts sync: %w", err)
	}

	return removed, nil
}
