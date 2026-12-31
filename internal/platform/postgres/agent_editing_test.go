//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPruningKeepsTheLastVersionOfAPerson(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	userID, vaultID := seedVault(t, pool)
	person := seedDevice(t, pool, userID)
	agent := &domain.Device{ID: uuid.New(), UserID: userID, DeviceName: "a", DeviceType: "agent", DeviceToken: uuid.NewString(), LastSeenAt: time.Now(), CreatedAt: time.Now(), IsAgent: true}
	require.NoError(t, postgres.NewDeviceRepository(pool).Create(ctx, agent))
	snapshots := postgres.NewFileSnapshotRepository(pool)
	for version := 1; version <= 8; version++ {
		device := agent.ID
		if version <= 2 {
			device = person
		}
		require.NoError(t, snapshots.Create(ctx, &domain.FileSnapshot{
			ID: uuid.New(), VaultID: vaultID, FilePath: "a.md", Version: version, EncryptedBlobKey: uuid.NewString(),
			SizeBytes: 1, Checksum: "c", CreatedBy: userID, DeviceID: device, CreatedAt: time.Now(),
		}))
	}

	_, err := snapshots.DeleteOlderVersions(ctx, vaultID, "a.md", 3)
	require.NoError(t, err)

	rows, err := pool.Query(ctx, `SELECT version FROM file_snapshots WHERE vault_id = $1 ORDER BY version`, vaultID)
	require.NoError(t, err)
	defer rows.Close()
	var versions []int
	for rows.Next() {
		var version int
		require.NoError(t, rows.Scan(&version))
		versions = append(versions, version)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []int{2, 6, 7, 8}, versions)
}

func TestCaseVariantsOfNotesAndFolders(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	userID, vaultID := seedVault(t, pool)
	device := seedDevice(t, pool, userID)
	latest := postgres.NewFileLatestRepository(pool)
	require.NoError(t, latest.Upsert(ctx, &domain.FileLatest{
		VaultID: vaultID, FilePath: "Ação/Nota.md", CurrentVersion: 1, LatestSnapshotVersion: 1, Checksum: "c", SizeBytes: 1,
		ContentType: "text/markdown", LastModifiedBy: userID, LastDeviceID: device, CreatedBy: userID, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}))
	for path, want := range map[string]bool{
		"Ação/nota.md": true, "ação/outra.md": true, "Ação/outra.md": false, "Ação/Nota.md": false, "Outra/Nota.md": false,
	} {
		exists, err := latest.CaseVariantExists(ctx, vaultID, path, "")
		require.NoError(t, err)
		assert.Equal(t, want, exists, path)
	}
	exists, err := latest.CaseVariantExists(ctx, vaultID, "Ação/nota.md", "Ação/Nota.md")
	require.NoError(t, err)
	assert.False(t, exists)
}

func TestAgentAccessChangesAreStored(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	userID, vaultID := seedVault(t, pool)
	devices := postgres.NewDeviceRepository(pool)
	id := uuid.New()
	require.NoError(t, devices.Create(ctx, &domain.Device{ID: id, UserID: userID, DeviceName: "a", DeviceType: "agent", DeviceToken: uuid.NewString(), LastSeenAt: time.Now(), CreatedAt: time.Now(), IsAgent: true}))
	repo := postgres.NewAgentAccessRepository(pool)
	access := &domain.AgentAccess{
		ID: id, VaultID: vaultID, CreatedBy: userID, Name: "a", Mode: domain.AgentModeRead, Folders: []string{"Aulas/"}, MemoryFolder: "Memory/",
		AuthHash: make([]byte, 32), PublicKey: make([]byte, 32), EncryptedVaultKey: []byte("k"), CreatedAt: time.Now(),
	}
	require.NoError(t, repo.Create(ctx, access))

	now := time.Now().UTC().Truncate(time.Second)
	access.Name, access.Mode, access.AllFolders, access.Folders, access.ChangedAt = "b", domain.AgentModeEdit, true, []string{}, &now
	require.NoError(t, repo.Update(ctx, access))

	stored, err := repo.GetForUpdate(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, domain.AgentModeEdit, stored.Mode)
	assert.True(t, stored.AllFolders)
	assert.Empty(t, stored.Folders)
	require.NotNil(t, stored.ChangedAt)
	assert.True(t, now.Equal(*stored.ChangedAt))
	device, err := devices.GetByID(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "b", device.DeviceName)
}
