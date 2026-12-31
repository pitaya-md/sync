package file_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/file"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashVaultStateEmpty(t *testing.T) {
	sum := sha256.Sum256([]byte("pitaya-vault-state-v1\n"))
	assert.Equal(t, hex.EncodeToString(sum[:]), file.HashVaultState(nil))
}

func TestHashVaultStateSortsByPath(t *testing.T) {
	a := domain.FileLatest{FilePath: "b.md", CurrentVersion: 1, Checksum: "bbb"}
	b := domain.FileLatest{FilePath: "a.md", CurrentVersion: 2, Checksum: "aaa", Deleted: true}
	assert.Equal(t, file.HashVaultState([]domain.FileLatest{a, b}), file.HashVaultState([]domain.FileLatest{b, a}))
}

func TestFileService_VaultState_Empty(t *testing.T) {
	deps := setupFileTest()
	vaultID := uuid.New()
	userID := uuid.New()
	addTestMember(t, deps, vaultID, userID, domain.VaultRoleOwner)

	state, err := deps.uc.VaultState(context.Background(), userID, vaultID)
	require.NoError(t, err)
	assert.Equal(t, vaultID, state.VaultID)
	assert.Equal(t, int64(0), state.LatestEventID)
	assert.Equal(t, 0, state.FileCount)
	assert.Equal(t, file.HashVaultState(nil), state.StateHash)
}

func TestFileService_VaultState_IncludesDeletedAndChanges(t *testing.T) {
	deps := setupFileTest()
	vaultID := uuid.New()
	userID := uuid.New()
	deviceID := uuid.New()
	addTestMember(t, deps, vaultID, userID, domain.VaultRoleOwner)

	uploadTestSnapshot(t, deps, userID, deviceID, vaultID, "notes/a.md", []byte("a"))
	uploadTestSnapshot(t, deps, userID, deviceID, vaultID, "notes/b.md", []byte("b"))

	before, err := deps.uc.VaultState(context.Background(), userID, vaultID)
	require.NoError(t, err)
	assert.Equal(t, 2, before.FileCount)
	assert.Greater(t, before.LatestEventID, int64(0))

	err = deps.uc.DeleteFile(context.Background(), file.DeleteFileInput{
		UserID: userID, DeviceID: deviceID, VaultID: vaultID, FilePath: "notes/b.md",
	})
	require.NoError(t, err)

	after, err := deps.uc.VaultState(context.Background(), userID, vaultID)
	require.NoError(t, err)
	assert.Equal(t, 2, after.FileCount)
	assert.NotEqual(t, before.StateHash, after.StateHash)
	assert.Greater(t, after.LatestEventID, before.LatestEventID)
}

func TestFileService_VaultState_RespectsScope(t *testing.T) {
	deps := setupFileTest()
	vaultID := uuid.New()
	ownerID := uuid.New()
	guestID := uuid.New()
	deviceID := uuid.New()
	addTestMember(t, deps, vaultID, ownerID, domain.VaultRoleOwner)
	addTestMember(t, deps, vaultID, guestID, domain.VaultRoleGuest)

	uploadTestSnapshot(t, deps, ownerID, deviceID, vaultID, "notes/a.md", []byte("a"))
	uploadTestSnapshot(t, deps, ownerID, deviceID, vaultID, "secret/b.md", []byte("b"))

	require.NoError(t, deps.members.PutRule(context.Background(), &domain.PathRule{
		VaultID:    vaultID,
		Path:       "notes/",
		Restricted: true,
		Entries: []domain.AccessEntry{{
			PrincipalType: domain.PrincipalUser,
			PrincipalID:   guestID,
			Level:         domain.AccessView,
		}},
	}))

	owner, err := deps.uc.VaultState(context.Background(), ownerID, vaultID)
	require.NoError(t, err)
	guest, err := deps.uc.VaultState(context.Background(), guestID, vaultID)
	require.NoError(t, err)

	assert.Equal(t, 2, owner.FileCount)
	assert.Equal(t, 1, guest.FileCount)
	assert.NotEqual(t, owner.StateHash, guest.StateHash)
	assert.Equal(t, owner.LatestEventID, guest.LatestEventID)

	listed, err := deps.latest.List(context.Background(), domain.FileListQuery{
		VaultID:        vaultID,
		IncludeDeleted: true,
		Scope:          domain.CompileScope(domain.VaultRoleGuest, []domain.RuleAccess{{Path: "notes/", Restricted: true, Entry: domain.AccessView}}),
	})
	require.NoError(t, err)
	assert.Equal(t, file.HashVaultState(listed), guest.StateHash)
}

func TestFileService_VaultState_Denied(t *testing.T) {
	deps := setupFileTest()
	vaultID := uuid.New()
	_, err := deps.uc.VaultState(context.Background(), uuid.New(), vaultID)
	assert.ErrorIs(t, err, domain.ErrVaultAccessDenied)
}
