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

func TestVaultFileSummaryMatchesTheScopedCount(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	userID, vaultID := seedVault(t, pool)
	deviceID := seedDevice(t, pool, userID)
	latest := postgres.NewFileLatestRepository(pool)
	start := time.Now().UTC().Truncate(time.Second)
	var expected domain.VaultContents
	for i, file := range []domain.FileLatest{
		{FilePath: "a.md", SizeBytes: 5}, {FilePath: "b.MD", SizeBytes: 7}, {FilePath: "c.png", SizeBytes: 11},
		{FilePath: ".pitaya/inbox.md", SizeBytes: 13}, {FilePath: "gone.md", SizeBytes: 17, Deleted: true},
	} {
		file.VaultID, file.CurrentVersion, file.LatestSnapshotVersion = vaultID, 1, 1
		file.LastModifiedBy, file.LastDeviceID, file.CreatedBy = userID, deviceID, userID
		file.CreatedAt, file.UpdatedAt = start, start.Add(time.Duration(i)*time.Minute)
		require.NoError(t, latest.Upsert(ctx, &file))
		expected.Add(&file)
	}

	contents, err := latest.Summarize(ctx, []uuid.UUID{vaultID, uuid.New()})
	require.NoError(t, err)
	require.Len(t, contents, 1)
	got := contents[vaultID]
	assert.Equal(t, []int64{2, 4, 36}, []int64{got.NoteCount, got.FileCount, got.ContentBytes})
	assert.Equal(t, []int64{expected.NoteCount, expected.FileCount, expected.ContentBytes}, []int64{got.NoteCount, got.FileCount, got.ContentBytes})
	assert.WithinDuration(t, *expected.LastChangeAt, *got.LastChangeAt, time.Millisecond)

	keys := postgres.NewVaultKeyRepository(pool)
	keyed, err := keys.ListVaultsWithKeys(ctx, []uuid.UUID{vaultID})
	require.NoError(t, err)
	assert.Empty(t, keyed)
	require.NoError(t, keys.Upsert(ctx, &domain.VaultKey{VaultID: vaultID, UserID: userID, EncryptedKey: []byte("k"), CreatedAt: start, UpdatedAt: start}))
	keyed, err = keys.ListVaultsWithKeys(ctx, []uuid.UUID{vaultID})
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{vaultID}, keyed)
}

func TestScopedListWithoutLimitReturnsEveryReadableRow(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	userID, vaultID := seedVault(t, pool)
	deviceID := seedDevice(t, pool, userID)
	_, err := pool.Exec(ctx, `INSERT INTO file_latest (vault_id, file_path, current_version, latest_snapshot_version, last_modified_by, last_device_id, created_by)
		SELECT $1, folder || n || '.md', 1, 1, $2, $3, $2 FROM generate_series(1, 6001) n, unnest(ARRAY['open/', 'secret/']) folder`, vaultID, userID, deviceID)
	require.NoError(t, err)
	scope := domain.CompileScope(domain.VaultRoleViewer, []domain.RuleAccess{{Path: "secret/", Restricted: true}})
	files, err := postgres.NewFileLatestRepository(pool).List(ctx, domain.FileListQuery{VaultID: vaultID, IncludeDeleted: true, Scope: scope})
	require.NoError(t, err)
	assert.Len(t, files, 6001)
}
