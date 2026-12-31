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

func TestAgentAccessCreateWithEmptyFolders(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	userID, vaultID := seedVault(t, pool)
	deviceID := uuid.New()
	require.NoError(t, postgres.NewDeviceRepository(pool).Create(ctx, &domain.Device{
		ID: deviceID, UserID: userID, DeviceName: "agent", DeviceType: "agent", DeviceToken: uuid.NewString(),
		LastSeenAt: time.Now(), CreatedAt: time.Now(), IsAgent: true,
	}))
	require.NoError(t, postgres.NewAgentAccessRepository(pool).Create(ctx, &domain.AgentAccess{
		ID: deviceID, VaultID: vaultID, CreatedBy: userID, Name: "agent", Folders: []string{}, Mode: domain.AgentModeRead, MemoryFolder: "Memory/",
		AuthHash: make([]byte, 32), PublicKey: make([]byte, 32), EncryptedVaultKey: []byte("sealed"), CreatedAt: time.Now(),
	}))
}

func TestAgentAccessCascadesWithVaultAndUser(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	userID, vaultID := seedVault(t, pool)
	deviceID := uuid.New()
	require.NoError(t, postgres.NewDeviceRepository(pool).Create(ctx, &domain.Device{
		ID: deviceID, UserID: userID, DeviceName: "agent", DeviceType: "agent", DeviceToken: uuid.NewString(),
		LastSeenAt: time.Now(), CreatedAt: time.Now(), IsAgent: true,
	}))
	require.NoError(t, postgres.NewAgentAccessRepository(pool).Create(ctx, &domain.AgentAccess{
		ID: deviceID, VaultID: vaultID, CreatedBy: userID, Name: "agent", Folders: []string{"Aulas/"}, Mode: domain.AgentModeRead, MemoryFolder: "Memory/",
		AuthHash: make([]byte, 32), PublicKey: make([]byte, 32), EncryptedVaultKey: []byte("sealed"), CreatedAt: time.Now(),
	}))

	_, err := pool.Exec(ctx, `DELETE FROM vaults WHERE id = $1`, vaultID)
	require.NoError(t, err)
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM agent_accesses WHERE id = $1`, deviceID).Scan(&n))
	require.Zero(t, n)

	userID, vaultID = seedVault(t, pool)
	deviceID = uuid.New()
	require.NoError(t, postgres.NewDeviceRepository(pool).Create(ctx, &domain.Device{
		ID: deviceID, UserID: userID, DeviceName: "agent", DeviceType: "agent", DeviceToken: uuid.NewString(),
		LastSeenAt: time.Now(), CreatedAt: time.Now(), IsAgent: true,
	}))
	require.NoError(t, postgres.NewAgentAccessRepository(pool).Create(ctx, &domain.AgentAccess{
		ID: deviceID, VaultID: vaultID, CreatedBy: userID, Name: "agent", Folders: []string{}, Mode: domain.AgentModeRead, MemoryFolder: "Memory/",
		AuthHash: make([]byte, 32), PublicKey: make([]byte, 32), EncryptedVaultKey: []byte("sealed"), CreatedAt: time.Now(),
	}))
	_, err = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM agent_accesses WHERE id = $1`, deviceID).Scan(&n))
	require.Zero(t, n)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM devices WHERE id = $1`, deviceID).Scan(&n))
	require.Zero(t, n)
}
