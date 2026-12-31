//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/postgres"
	"github.com/stretchr/testify/require"
)

func TestAuthCodesNeedTheCurrentPasswordAndExpire(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	userID, _ := seedVault(t, pool)
	user, err := postgres.NewUserRepository(pool).GetByID(ctx, userID)
	require.NoError(t, err)
	codes := postgres.NewAuthCodeRepository(pool)
	newCode := func() *domain.AuthCode {
		return &domain.AuthCode{ID: uuid.New(), UserID: userID, CodeHash: uuid.NewString(), CodeChallenge: "c", RedirectURI: domain.AppSignInRedirect}
	}

	require.ErrorIs(t, codes.Create(ctx, newCode(), user.PasswordHash+"old"), domain.ErrInvalidCredentials)

	code := newCode()
	require.NoError(t, codes.Create(ctx, code, user.PasswordHash))
	stored, err := codes.LockActive(ctx, code.CodeHash)
	require.NoError(t, err)
	require.Equal(t, userID, stored.UserID)

	_, err = pool.Exec(ctx, `UPDATE auth_codes SET expires_at = now() - interval '1 second' WHERE id = $1`, code.ID)
	require.NoError(t, err)
	_, err = codes.LockActive(ctx, code.CodeHash)
	require.ErrorIs(t, err, domain.ErrNotFound)
	deleted, err := codes.DeleteExpired(ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, deleted, int64(1))
}
