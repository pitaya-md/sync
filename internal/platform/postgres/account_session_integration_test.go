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

func TestAccountSessionsFollowThePasswordAndTheDevice(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	userID, _ := seedVault(t, pool)
	sessions := postgres.NewAccountSessionRepository(pool)
	tokens := postgres.NewRefreshTokenRepository(pool)
	devices := postgres.NewDeviceRepository(pool)
	now := time.Now()
	device := &domain.Device{ID: uuid.New(), UserID: userID, DeviceName: "Laptop", DeviceType: "linux", LastSeenAt: now, CreatedAt: now}
	require.NoError(t, devices.Create(ctx, device))
	newLink := func() domain.AccountPageLink {
		return domain.AccountPageLink{CodeHash: uuid.NewString(), UserID: userID, DeviceID: device.ID}
	}

	require.ErrorIs(t, sessions.CreateLink(ctx, newLink()), domain.ErrTokenRevoked)
	require.NoError(t, tokens.Create(ctx, &domain.RefreshToken{
		ID: uuid.New(), UserID: userID, DeviceID: device.ID, TokenHash: uuid.NewString(), FamilyID: uuid.New(), ExpiresAt: now.Add(time.Hour), CreatedAt: now,
	}))
	link := newLink()
	require.NoError(t, sessions.CreateLink(ctx, link))
	stored, err := sessions.LockLink(ctx, link.CodeHash)
	require.NoError(t, err)
	require.Equal(t, link, *stored)
	require.NoError(t, sessions.DeleteLink(ctx, link.CodeHash))
	_, err = sessions.LockLink(ctx, link.CodeHash)
	require.ErrorIs(t, err, domain.ErrNotFound)

	fromApp, typed := uuid.NewString(), uuid.NewString()
	require.NoError(t, sessions.CreateForDevice(ctx, domain.NewAccountSession{TokenHash: fromApp, UserID: userID, DeviceID: device.ID}))
	require.ErrorIs(t, sessions.CreateWithPassword(ctx, domain.NewAccountSession{TokenHash: typed, UserID: userID}, "sha256$old"), domain.ErrInvalidCredentials)
	require.NoError(t, sessions.CreateWithPassword(ctx, domain.NewAccountSession{TokenHash: typed, UserID: userID, Browser: "Firefox, Linux", Remembered: true}, "sha256$x"))
	session, err := sessions.Get(ctx, fromApp)
	require.NoError(t, err)
	require.Equal(t, device.ID, session.DeviceID)
	session, err = sessions.Get(ctx, typed)
	require.NoError(t, err)
	require.False(t, session.FromApp())
	require.True(t, session.Remembered())
	open, err := sessions.List(ctx, userID)
	require.NoError(t, err)
	require.Len(t, open, 2)
	require.Contains(t, open, *session)
	require.ErrorIs(t, sessions.DeleteByID(ctx, uuid.New(), session.ID), domain.ErrNotFound)

	dropped := uuid.NewString()
	require.NoError(t, sessions.CreateForDevice(ctx, domain.NewAccountSession{TokenHash: dropped, UserID: userID, DeviceID: device.ID}))
	require.NoError(t, sessions.DeleteByUserExcept(ctx, userID, fromApp))
	_, err = sessions.Get(ctx, dropped)
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = sessions.Get(ctx, fromApp)
	require.NoError(t, err)
	require.NoError(t, sessions.CreateWithPassword(ctx, domain.NewAccountSession{TokenHash: typed, UserID: userID, Browser: "Firefox, Linux", Remembered: true}, "sha256$x"))

	require.NoError(t, devices.Revoke(ctx, device.ID))
	_, err = sessions.Get(ctx, fromApp)
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.NoError(t, sessions.DeleteByDevice(ctx, userID, device.ID))
	_, err = sessions.Get(ctx, typed)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `UPDATE account_sessions SET expires_at = now() - interval '1 second' WHERE token_hash = $1`, typed)
	require.NoError(t, err)
	_, err = sessions.Get(ctx, typed)
	require.ErrorIs(t, err, domain.ErrNotFound)
	deleted, err := sessions.DeleteExpired(ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, deleted, int64(1))
}
