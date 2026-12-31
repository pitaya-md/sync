//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/postgres"
	"github.com/stretchr/testify/require"
)

func TestRegistrationCodesKeepTheirLimits(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	codes := postgres.NewRegistrationCodeRepository(pool)
	email := uuid.NewString()
	back := func(age string) {
		_, err := pool.Exec(ctx, `UPDATE registration_codes SET next_send_at = next_send_at - $2::interval,
			window_started_at = window_started_at - $2::interval, expires_at = expires_at - $2::interval WHERE email_hash = $1`, email, age)
		require.NoError(t, err)
	}
	reserve := func(code string) bool {
		reserved, err := codes.Reserve(ctx, email, code)
		require.NoError(t, err)
		return reserved
	}

	require.True(t, reserve("code-1"))
	require.False(t, reserve("code-2"))
	require.NoError(t, codes.CountAttempt(ctx, email))
	stored, err := codes.LockActive(ctx, email)
	require.NoError(t, err)
	require.Equal(t, &domain.RegistrationCode{CodeHash: "code-1", Attempts: 1}, stored)

	require.NoError(t, codes.Release(ctx, email, "code-1"))
	for range domain.RegistrationCodeMaxSends {
		require.True(t, reserve("code-3"))
		back("1 minute")
	}
	require.False(t, reserve("code-4"))
	limit, err := codes.Limit(ctx, email)
	require.NoError(t, err)
	require.True(t, limit.SendsSpent())
	require.InDelta(t, (55 * time.Minute).Seconds(), limit.Window.Seconds(), 30)
	stored, err = codes.LockActive(ctx, email)
	require.NoError(t, err)
	require.Equal(t, &domain.RegistrationCode{CodeHash: "code-3"}, stored)

	back("55 minutes")
	_, err = codes.LockActive(ctx, email)
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.True(t, reserve("code-5"))
	require.ErrorIs(t, codes.Spend(ctx, email, "code-3"), domain.ErrEmailCodeInvalid)
	require.NoError(t, codes.Spend(ctx, email, "code-5"))

	require.True(t, reserve("code-6"))
	back("1 hour")
	deleted, err := codes.DeleteExpired(ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, deleted, int64(1))
	_, err = codes.Limit(ctx, email)
	require.ErrorIs(t, err, domain.ErrNotFound)
}
