//go:build integration

package postgres_test

import (
	"context"
	"sync"
	"testing"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/postgres"
	"github.com/stretchr/testify/require"
)

func TestUserEditsWaitForEachOther(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	userID, _ := seedVault(t, pool)
	users := postgres.NewUserRepository(pool)
	before, err := users.GetByID(ctx, userID)
	require.NoError(t, err)

	const edits = 8
	var wg sync.WaitGroup
	errs := make([]error, edits)
	for i := range edits {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = users.Edit(ctx, userID, func(user *domain.User) error {
				user.DisplayName += "+"
				return nil
			})
		}()
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}

	after, err := users.GetByID(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, before.DisplayName+"++++++++", after.DisplayName)
	require.Equal(t, before.PasswordHash, after.PasswordHash)

	_, err = users.Edit(ctx, userID, func(user *domain.User) error {
		user.PasswordHash = "refused"
		return domain.ErrInvalidCredentials
	})
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
	after, err = users.GetByID(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, before.PasswordHash, after.PasswordHash)
}
