package vaultcheck

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/fake"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunHealthyVault(t *testing.T) {
	checker, vaultID, _, _ := seedVault(t, true)
	results := checker.Run(context.Background(), vaultID)
	assert.False(t, Failed(results))
	assert.Equal(t, StatusOK, results[0].Status)
}

func TestRunMissingVault(t *testing.T) {
	checker, _, _, _ := seedVault(t, true)
	results := checker.Run(context.Background(), uuid.New())
	require.True(t, Failed(results))
	assert.Equal(t, "vault", results[0].Name)
	assert.Equal(t, StatusFail, results[0].Status)
}

func TestRunMissingBlob(t *testing.T) {
	checker, vaultID, blobs, snapshots := seedVault(t, true)
	listed, err := snapshots.ListByFilePath(context.Background(), vaultID, "notes/a.md")
	require.NoError(t, err)
	require.NotEmpty(t, listed)
	require.NoError(t, blobs.Delete(context.Background(), listed[0].EncryptedBlobKey))

	results := checker.Run(context.Background(), vaultID)
	require.True(t, Failed(results))
	var blobsResult Result
	for _, result := range results {
		if result.Name == "blobs" {
			blobsResult = result
		}
	}
	assert.Equal(t, StatusFail, blobsResult.Status)
	assert.Contains(t, blobsResult.Detail, "notes/a.md")
	assert.NotContains(t, blobsResult.Detail, listed[0].EncryptedBlobKey)
}

func TestRunMissingSnapshot(t *testing.T) {
	checker, vaultID, _, snapshots := seedVault(t, true)
	_, err := snapshots.DeleteByFilePath(context.Background(), vaultID, "notes/a.md")
	require.NoError(t, err)

	results := checker.Run(context.Background(), vaultID)
	require.True(t, Failed(results))
	var snap Result
	for _, result := range results {
		if result.Name == "snapshots" {
			snap = result
		}
	}
	assert.Equal(t, StatusFail, snap.Status)
	assert.Contains(t, snap.Detail, "notes/a.md")
}

func TestRunSnapshotAheadOfCurrent(t *testing.T) {
	vaults := fake.NewVaultRepository()
	latest := fake.NewFileLatestRepository()
	snapshots := fake.NewFileSnapshotRepository()
	blobs := fake.NewBlobStorage()
	vaultID := uuid.New()
	require.NoError(t, vaults.Create(context.Background(), &domain.Vault{ID: vaultID, Name: "Notes", CreatedAt: time.Now(), UpdatedAt: time.Now()}))
	require.NoError(t, latest.Upsert(context.Background(), &domain.FileLatest{
		VaultID: vaultID, FilePath: "notes/a.md", CurrentVersion: 1, LatestSnapshotVersion: 3, Checksum: "abc",
	}))
	checker := &Checker{Vaults: vaults, Latest: latest, Snapshots: snapshots, Blobs: blobs}
	results := checker.Run(context.Background(), vaultID)
	require.True(t, Failed(results))
}

func seedVault(t *testing.T, withBlob bool) (*Checker, uuid.UUID, *fake.BlobStorage, *fake.FileSnapshotRepository) {
	t.Helper()
	vaults := fake.NewVaultRepository()
	latest := fake.NewFileLatestRepository()
	snapshots := fake.NewFileSnapshotRepository()
	blobs := fake.NewBlobStorage()
	vaultID := uuid.New()
	userID := uuid.New()
	deviceID := uuid.New()
	now := time.Now()
	require.NoError(t, vaults.Create(context.Background(), &domain.Vault{ID: vaultID, Name: "Notes", OwnerID: userID, CreatedAt: now, UpdatedAt: now}))
	key := "vaults/" + vaultID.String() + "/notes/a.md/1"
	require.NoError(t, snapshots.Create(context.Background(), &domain.FileSnapshot{
		ID: uuid.New(), VaultID: vaultID, FilePath: "notes/a.md", Version: 1, EncryptedBlobKey: key, SizeBytes: 4, Checksum: "abcd", CreatedBy: userID, DeviceID: deviceID, CreatedAt: now,
	}))
	require.NoError(t, latest.Upsert(context.Background(), &domain.FileLatest{
		VaultID: vaultID, FilePath: "notes/a.md", CurrentVersion: 1, LatestSnapshotVersion: 1, Checksum: "abcd", LastModifiedBy: userID, LastDeviceID: deviceID, CreatedBy: userID, CreatedAt: now, UpdatedAt: now,
	}))
	if withBlob {
		_, err := blobs.Upload(context.Background(), key, bytes.NewReader([]byte("data")), 4, "application/octet-stream")
		require.NoError(t, err)
	}
	return &Checker{Vaults: vaults, Latest: latest, Snapshots: snapshots, Blobs: blobs}, vaultID, blobs, snapshots
}
