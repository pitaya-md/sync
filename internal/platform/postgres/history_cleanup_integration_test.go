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

func TestHistoryPurgeRespectsTheDate(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	userID, vaultID := seedVault(t, pool)
	deviceID := seedDevice(t, pool, userID)
	latest, snapshots, deltas := postgres.NewFileLatestRepository(pool), postgres.NewFileSnapshotRepository(pool), postgres.NewFileDeltaRepository(pool)
	before := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	at := func(minutes int) time.Time { return before.Add(time.Duration(minutes) * time.Minute) }

	for _, file := range []struct {
		path      string
		deleted   bool
		updated   int
		snapshots []int
	}{
		{"live.md", false, 20, []int{-30, -20, 10, 20}},
		{"all-new.md", false, 20, []int{10, 20}},
		{"gone.md", true, -5, []int{-30, -20}},
		{"gone-later.md", true, 5, []int{-30, -20}},
	} {
		version := len(file.snapshots)
		require.NoError(t, latest.Upsert(ctx, &domain.FileLatest{
			VaultID: vaultID, FilePath: file.path, CurrentVersion: version + 1, LatestSnapshotVersion: version, Deleted: file.deleted,
			LastModifiedBy: userID, LastDeviceID: deviceID, CreatedBy: userID, CreatedAt: at(-60), UpdatedAt: at(file.updated),
		}))
		for i, minutes := range file.snapshots {
			require.NoError(t, snapshots.Create(ctx, &domain.FileSnapshot{
				ID: uuid.New(), VaultID: vaultID, FilePath: file.path, Version: i + 1, EncryptedBlobKey: uuid.NewString(),
				SizeBytes: 10, Checksum: "c", CreatedBy: userID, DeviceID: deviceID, CreatedAt: at(minutes),
			}))
		}
		require.NoError(t, deltas.Create(ctx, &domain.FileDelta{
			ID: uuid.New(), VaultID: vaultID, FilePath: file.path, BaseVersion: version, TargetVersion: version + 1,
			EncryptedDelta: []byte("abc"), SizeBytes: 3, CreatedBy: userID, DeviceID: deviceID, CreatedAt: at(file.updated),
		}))
	}

	collab := postgres.NewCollabDocumentRepository(pool)
	for path, minutes := range map[string]int{"live.md": -10, "gone.md": -4, "live-only.md": -4, "live-later.md": 5} {
		require.NoError(t, collab.BatchStoreUpdates(ctx, vaultID, path, [][]byte{[]byte("typed")}))
		_, err := pool.Exec(ctx, `UPDATE collab_documents SET updated_at = $3 WHERE vault_id = $1 AND file_path = $2`, vaultID, path, at(minutes))
		require.NoError(t, err)
		if path == "live-only.md" || path == "live-later.md" {
			require.NoError(t, latest.Upsert(ctx, &domain.FileLatest{
				VaultID: vaultID, FilePath: path, CurrentVersion: 2, LatestSnapshotVersion: 1, Deleted: true,
				LastModifiedBy: userID, LastDeviceID: deviceID, CreatedBy: userID, CreatedAt: at(-60), UpdatedAt: at(-5),
			}))
		}
	}

	usage, err := snapshots.HistoryUsage(ctx, vaultID, before)
	require.NoError(t, err)
	assert.Equal(t, domain.HistoryUsage{OldVersionCount: 1, OldVersionBytes: 10, DeletedFileCount: 2, DeletedFileBytes: 23}, *usage)

	require.NoError(t, postgres.NewTransactor(pool).RunInTx(ctx, func(ctx context.Context) error {
		paths, err := snapshots.LockPurgeablePaths(ctx, vaultID, before, 10)
		require.NoError(t, err)
		assert.Equal(t, []string{"gone.md", "live-only.md", "live.md"}, paths)
		purged, err := snapshots.PurgeHistory(ctx, vaultID, paths, before)
		require.NoError(t, err)
		assert.Len(t, purged.BlobKeys, 3)
		assert.NotContains(t, purged.BlobKeys, "")
		assert.Equal(t, int64(33), purged.FreedBytes)
		return nil
	}))

	for path, purged := range map[string][]int{"live.md": {1}, "all-new.md": nil, "gone.md": {2, 1}, "gone-later.md": nil} {
		entries, err := snapshots.ListByFilePath(ctx, vaultID, path)
		require.NoError(t, err)
		var got []int
		for _, entry := range entries {
			if entry.Purged() {
				got = append(got, entry.Version)
			}
		}
		assert.ElementsMatch(t, purged, got, path)
		left, err := deltas.ListByFilePath(ctx, vaultID, path, 0, 10)
		require.NoError(t, err)
		assert.Equal(t, path != "gone.md", len(left) == 1, path)
	}
	for path, kept := range map[string]bool{"live.md": true, "gone.md": false, "live-only.md": false, "live-later.md": true} {
		doc, updates, err := collab.LoadDocument(ctx, vaultID, path)
		require.NoError(t, err)
		assert.Equal(t, kept, doc != nil, path)
		assert.Equal(t, kept, len(updates) == 1, path)
	}
	tombstone, err := latest.Get(ctx, vaultID, "gone.md")
	require.NoError(t, err)
	assert.True(t, tombstone.Purged())
	assert.Equal(t, 3, tombstone.CurrentVersion)

	usage, err = snapshots.HistoryUsage(ctx, vaultID, before)
	require.NoError(t, err)
	assert.Equal(t, domain.HistoryUsage{}, *usage)
}
