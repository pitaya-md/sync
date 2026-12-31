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

func TestChangedFilesAreThoseTheAgentTouched(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	userID, vaultID := seedVault(t, pool)
	person, agent := uuid.New(), uuid.New()
	for id, isAgent := range map[uuid.UUID]bool{person: false, agent: true} {
		require.NoError(t, postgres.NewDeviceRepository(pool).Create(ctx, &domain.Device{
			ID: id, UserID: userID, DeviceName: "device", DeviceType: "test", DeviceToken: uuid.NewString(),
			LastSeenAt: time.Now(), CreatedAt: time.Now(), IsAgent: isAgent,
		}))
	}
	latest, snapshots := postgres.NewFileLatestRepository(pool), postgres.NewFileSnapshotRepository(pool)
	save := func(path string, writer, last uuid.UUID, deleted bool) {
		require.NoError(t, latest.Upsert(ctx, &domain.FileLatest{
			VaultID: vaultID, FilePath: path, CurrentVersion: 2, LatestSnapshotVersion: 1, Deleted: deleted,
			LastModifiedBy: userID, LastDeviceID: last, CreatedBy: userID, CreatedAt: time.Now(), UpdatedAt: time.Now(),
		}))
		require.NoError(t, snapshots.Create(ctx, &domain.FileSnapshot{
			ID: uuid.New(), VaultID: vaultID, FilePath: path, Version: 1, EncryptedBlobKey: "key",
			CreatedBy: userID, DeviceID: writer, CreatedAt: time.Now(),
		}))
	}
	save(".pitaya/comments/written.md.json", agent, agent, false)
	save("deleted.md", person, agent, true)
	save("moved.md", person, agent, false)
	save("other.md", person, person, false)
	save("written.md", agent, person, false)
	for _, kind := range []domain.EventType{domain.EventFileRenamed, domain.EventFileUpdated, domain.EventFileDeleted} {
		require.NoError(t, postgres.NewSyncEventRepository(pool).Create(ctx, &domain.SyncEvent{
			VaultID: vaultID, EventType: kind, FilePath: "moved.md", Version: 2, ActorID: userID, DeviceID: agent,
			Metadata: map[string]any{"old_path": "old.md"}, CreatedAt: time.Now(),
		}))
	}

	changes := postgres.NewAgentChangeRepository(pool)
	files, err := changes.ListChangedFiles(ctx, vaultID, agent, "", 10)
	require.NoError(t, err)
	paths := make([]string, len(files))
	for i, file := range files {
		paths[i] = file.FilePath
	}
	require.Equal(t, []string{"deleted.md", "moved.md", "written.md"}, paths)
	files, err = changes.ListChangedFiles(ctx, vaultID, agent, "deleted.md", 1)
	require.NoError(t, err)
	require.Equal(t, "moved.md", files[0].FilePath)

	versions, err := changes.ListVersions(ctx, vaultID, paths)
	require.NoError(t, err)
	require.Len(t, versions, 3)
	renames, err := changes.ListRenames(ctx, vaultID)
	require.NoError(t, err)
	require.Len(t, renames, 1)
	require.Equal(t, "old.md", renames[0].Metadata["old_path"])
	lives, err := changes.ListLifeEvents(ctx, vaultID, paths)
	require.NoError(t, err)
	require.Len(t, lives, 1)
}
