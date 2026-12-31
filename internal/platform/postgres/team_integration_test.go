//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedTeam(t *testing.T, pool *pgxpool.Pool, ownerID uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	now := time.Now()
	teams := postgres.NewTeamRepository(pool)
	team := &domain.Team{ID: uuid.New(), Name: "Studio", OwnerID: ownerID, CreatedAt: now, UpdatedAt: now}
	require.NoError(t, teams.Create(ctx, team))
	require.NoError(t, teams.AddMember(ctx, &domain.TeamMember{TeamID: team.ID, UserID: ownerID, Role: domain.TeamRoleOwner, CreatedAt: now}))
	return team.ID
}

func newTeamInvite(teamID, inviterID uuid.UUID, email string, expiresAt time.Time) *domain.TeamInvite {
	return &domain.TeamInvite{
		ID: uuid.New(), TeamID: teamID, InviterID: inviterID, InviteeEmail: email, Role: domain.TeamRoleMember,
		TokenHash: uuid.NewString(), ExpiresAt: expiresAt, CreatedAt: time.Now(),
	}
}

func TestExpiredTeamInviteDoesNotBlockANewOne(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	ownerID, _ := seedVault(t, pool)
	teamID := seedTeam(t, pool, ownerID)
	teams := postgres.NewTeamRepository(pool)
	email := uuid.NewString() + "@example.com"

	expired := newTeamInvite(teamID, ownerID, email, time.Now().Add(-time.Hour))
	require.NoError(t, teams.CreateInvite(ctx, expired))
	fresh := newTeamInvite(teamID, ownerID, email, time.Now().Add(time.Hour))
	require.NoError(t, teams.CreateInvite(ctx, fresh))
	_, err := teams.GetInvite(ctx, expired.ID)
	assert.ErrorIs(t, err, domain.ErrNotFound)

	other := newTeamInvite(teamID, ownerID, uuid.NewString()+"@example.com", time.Now().Add(-time.Hour))
	require.NoError(t, teams.CreateInvite(ctx, other))
	deleted, err := teams.DeleteExpiredInvites(ctx)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, deleted, int64(1))
	_, err = teams.GetInvite(ctx, fresh.ID)
	assert.NoError(t, err)
}

func TestTeamInviteVaultsFollowTheTeam(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	ownerID, vaultID := seedVault(t, pool)
	_, foreignID := seedVault(t, pool)
	teamID := seedTeam(t, pool, ownerID)
	_, err := pool.Exec(ctx, "UPDATE vaults SET team_id = $1 WHERE id = $2", teamID, vaultID)
	require.NoError(t, err)
	teams := postgres.NewTeamRepository(pool)

	invite := newTeamInvite(teamID, ownerID, uuid.NewString()+"@example.com", time.Now().Add(time.Hour))
	invite.Vaults = []domain.TeamInviteVault{{VaultID: vaultID, Role: domain.VaultRoleEditor}, {VaultID: foreignID, Role: domain.VaultRoleViewer}}
	require.NoError(t, teams.CreateInvite(ctx, invite))
	vaults, err := teams.ListInviteVaults(ctx, []uuid.UUID{invite.ID})
	require.NoError(t, err)
	require.Len(t, vaults[invite.ID], 1)
	assert.Equal(t, vaultID, vaults[invite.ID][0].VaultID)
	assert.Equal(t, domain.VaultRoleEditor, vaults[invite.ID][0].Role)

	require.NoError(t, postgres.NewVaultMemberRepository(pool).Add(ctx, &domain.VaultMember{VaultID: vaultID, UserID: ownerID, Role: domain.VaultRoleOwner, JoinedAt: time.Now()}))
	members, err := postgres.NewVaultRepository(pool).ListTeamMembers(ctx, teamID)
	require.NoError(t, err)
	require.Len(t, members, 1)
	for _, member := range members {
		assert.Equal(t, vaultID, member.VaultID)
		assert.False(t, member.HasKey)
	}

	require.NoError(t, teams.DeleteInvite(ctx, invite.ID))
}
