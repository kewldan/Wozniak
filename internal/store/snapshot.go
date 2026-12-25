package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// snapshot runs read with every query seeing the same database state. Inside
// an existing transaction it uses that transaction.
func (q *Queries) snapshot(ctx context.Context, read func(*Queries) error) error {
	db, ok := q.db.(interface {
		BeginTx(ctx context.Context, options pgx.TxOptions) (pgx.Tx, error)
	})
	if !ok {
		return read(q)
	}
	tx, err := db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return fmt.Errorf("begin snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := read(New(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
