package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pitaya-md/sync/internal/platform/postgres/db"
)

type store struct {
	pool *pgxpool.Pool
}

func (s store) q(ctx context.Context) *db.Queries {
	return db.New(connFromContext(ctx, s.pool))
}

func (s store) inTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey).(pgx.Tx); ok {
		return fn(ctx)
	}
	return NewTransactor(s.pool).RunInTx(ctx, fn)
}

func expectRows(rows int64, err error) error {
	if err != nil {
		return mapError(err)
	}
	if rows == 0 {
		return errNotFound
	}
	return nil
}

func optionalTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func timeOrZero(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}
