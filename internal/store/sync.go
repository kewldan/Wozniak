package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kewldan/Wozniak/internal/config"
)

func SyncJobs(ctx context.Context, pool *pgxpool.Pool, specs []config.JobSpec) error {
	if len(specs) == 0 {
		return nil
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin jobs sync: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	queries := New(tx)
	names := make([]string, 0, len(specs))

	for _, spec := range specs {
		if err := queries.UpsertJob(ctx, UpsertJobParams{
			Name:           spec.Name,
			Schedule:       spec.Schedule,
			TimeoutSeconds: int32(spec.Timeout / time.Second),
		}); err != nil {
			return fmt.Errorf("upsert job %q: %w", spec.Name, err)
		}
		names = append(names, spec.Name)
	}

	if err := queries.DeactivateJobsNotIn(ctx, names); err != nil {
		return fmt.Errorf("deactivate jobs removed from configuration: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit jobs sync: %w", err)
	}

	return nil
}