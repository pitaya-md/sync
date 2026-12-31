package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/postgres/db"
)

type TeamRepository struct{ store }

func NewTeamRepository(pool *pgxpool.Pool) *TeamRepository {
	return &TeamRepository{store{pool}}
}

func toTeam(t db.Team) domain.Team {
	return domain.Team{ID: t.ID, Name: t.Name, OwnerID: t.OwnerID, ImageKey: t.ImageKey, ImageBytes: t.ImageBytes, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt}
}

func toTeamMember(m db.TeamMember) domain.TeamMember {
	return domain.TeamMember{TeamID: m.TeamID, UserID: m.UserID, Role: m.Role, CreatedAt: m.CreatedAt}
}

func toTeamInvite(i db.TeamInvite) domain.TeamInvite {
	invite := domain.TeamInvite{
		ID: i.ID, TeamID: i.TeamID, InviterID: i.InviterID, InviteeEmail: i.InviteeEmail,
		Role: i.Role, Accepted: i.Accepted, ExpiresAt: i.ExpiresAt, CreatedAt: i.CreatedAt,
	}
	if i.TokenHash != nil {
		invite.TokenHash = *i.TokenHash
	}
	return invite
}

func (r *TeamRepository) Create(ctx context.Context, team *domain.Team) error {
	return mapError(r.q(ctx).CreateTeam(ctx, db.CreateTeamParams{
		ID: team.ID, Name: team.Name, OwnerID: team.OwnerID, ImageKey: team.ImageKey, ImageBytes: team.ImageBytes, CreatedAt: team.CreatedAt, UpdatedAt: team.UpdatedAt,
	}))
}

func (r *TeamRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Team, error) {
	t, err := r.q(ctx).GetTeam(ctx, id)
	if err != nil {
		return nil, mapError(err)
	}
	team := toTeam(t)
	return &team, nil
}

func (r *TeamRepository) GetForUpdate(ctx context.Context, id uuid.UUID) (*domain.Team, error) {
	t, err := r.q(ctx).LockTeam(ctx, id)
	if err != nil {
		return nil, mapError(err)
	}
	team := toTeam(t)
	return &team, nil
}

func (r *TeamRepository) TransferOwner(ctx context.Context, teamID, ownerID uuid.UUID) error {
	return expectRows(r.q(ctx).TransferTeamOwner(ctx, db.TransferTeamOwnerParams{ID: teamID, OwnerID: ownerID}))
}

func (r *TeamRepository) Update(ctx context.Context, team *domain.Team) error {
	return expectRows(r.q(ctx).UpdateTeam(ctx, db.UpdateTeamParams{ID: team.ID, Name: team.Name}))
}

func (r *TeamRepository) UpdateImage(ctx context.Context, teamID uuid.UUID, imageKey string, imageBytes int64) error {
	return expectRows(r.q(ctx).UpdateTeamImage(ctx, db.UpdateTeamImageParams{ID: teamID, ImageKey: imageKey, ImageBytes: imageBytes}))
}

func (r *TeamRepository) SumOwnedImageBytes(ctx context.Context, ownerID uuid.UUID) (int64, error) {
	total, err := r.q(ctx).SumOwnedTeamImageBytes(ctx, ownerID)
	return total, mapError(err)
}

func (r *TeamRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return expectRows(r.q(ctx).DeleteTeam(ctx, id))
}

func (r *TeamRepository) ListForUser(ctx context.Context, userID uuid.UUID) ([]domain.Team, []domain.TeamRole, error) {
	rows, err := r.q(ctx).ListTeamsForUser(ctx, userID)
	if err != nil {
		return nil, nil, mapError(err)
	}
	teams := make([]domain.Team, len(rows))
	roles := make([]domain.TeamRole, len(rows))
	for i, row := range rows {
		teams[i] = domain.Team{ID: row.ID, Name: row.Name, OwnerID: row.OwnerID, ImageKey: row.ImageKey, ImageBytes: row.ImageBytes, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
		roles[i] = row.Role
	}
	return teams, roles, nil
}

func (r *TeamRepository) AddMember(ctx context.Context, member *domain.TeamMember) error {
	return expectRows(r.q(ctx).AddTeamMember(ctx, db.AddTeamMemberParams{
		TeamID: member.TeamID, UserID: member.UserID, Role: member.Role, CreatedAt: member.CreatedAt,
	}))
}

func (r *TeamRepository) GetMember(ctx context.Context, teamID, userID uuid.UUID) (*domain.TeamMember, error) {
	m, err := r.q(ctx).GetTeamMember(ctx, db.GetTeamMemberParams{TeamID: teamID, UserID: userID})
	if err != nil {
		return nil, mapError(err)
	}
	member := toTeamMember(m)
	return &member, nil
}

func (r *TeamRepository) ListMembers(ctx context.Context, teamID uuid.UUID) ([]domain.TeamMember, error) {
	rows, err := r.q(ctx).ListTeamMembers(ctx, teamID)
	if err != nil {
		return nil, mapError(err)
	}
	members := make([]domain.TeamMember, len(rows))
	for i, m := range rows {
		members[i] = toTeamMember(m)
	}
	return members, nil
}

func (r *TeamRepository) UpdateMemberRole(ctx context.Context, teamID, userID uuid.UUID, role domain.TeamRole) error {
	return expectRows(r.q(ctx).UpdateTeamMemberRole(ctx, db.UpdateTeamMemberRoleParams{TeamID: teamID, UserID: userID, Role: role}))
}

func (r *TeamRepository) RemoveMember(ctx context.Context, teamID, userID uuid.UUID) error {
	return expectRows(r.q(ctx).RemoveTeamMember(ctx, db.RemoveTeamMemberParams{TeamID: teamID, UserID: userID}))
}

func (r *TeamRepository) CreateInvite(ctx context.Context, invite *domain.TeamInvite) error {
	if err := r.q(ctx).DeleteExpiredPendingTeamInvite(ctx, db.DeleteExpiredPendingTeamInviteParams{TeamID: invite.TeamID, Email: invite.InviteeEmail}); err != nil {
		return mapError(err)
	}
	n, err := r.q(ctx).CreateTeamInvite(ctx, db.CreateTeamInviteParams{
		ID: invite.ID, TeamID: invite.TeamID, InviterID: invite.InviterID, InviteeEmail: invite.InviteeEmail,
		Role: invite.Role, TokenHash: invite.TokenHash, ExpiresAt: invite.ExpiresAt, CreatedAt: invite.CreatedAt,
	})
	if err != nil {
		return mapError(err)
	}
	if n == 0 {
		return domain.ErrAlreadyExists
	}
	if len(invite.Vaults) == 0 {
		return nil
	}
	vaultIDs := make([]uuid.UUID, len(invite.Vaults))
	roles := make([]string, len(invite.Vaults))
	for i, vault := range invite.Vaults {
		vaultIDs[i] = vault.VaultID
		roles[i] = string(vault.Role)
	}
	return mapError(r.q(ctx).AddTeamInviteVaults(ctx, db.AddTeamInviteVaultsParams{InviteID: invite.ID, VaultIds: vaultIDs, Roles: roles}))
}

func (r *TeamRepository) ListInviteVaults(ctx context.Context, inviteIDs []uuid.UUID) (map[uuid.UUID][]domain.TeamInviteVault, error) {
	out := make(map[uuid.UUID][]domain.TeamInviteVault, len(inviteIDs))
	if len(inviteIDs) == 0 {
		return out, nil
	}
	rows, err := r.q(ctx).ListTeamInviteVaults(ctx, inviteIDs)
	if err != nil {
		return nil, mapError(err)
	}
	for _, row := range rows {
		out[row.InviteID] = append(out[row.InviteID], domain.TeamInviteVault{
			VaultID: row.VaultID, Name: row.Name, EncryptionMode: domain.EncryptionMode(row.EncryptionMode), Role: row.Role,
		})
	}
	return out, nil
}

func (r *TeamRepository) GetInvite(ctx context.Context, id uuid.UUID) (*domain.TeamInvite, error) {
	i, err := r.q(ctx).GetTeamInvite(ctx, id)
	if err != nil {
		return nil, mapError(err)
	}
	invite := toTeamInvite(i)
	return &invite, nil
}

func (r *TeamRepository) GetInviteByTokenHash(ctx context.Context, tokenHash string) (*domain.TeamInvite, error) {
	i, err := r.q(ctx).GetTeamInviteByTokenHash(ctx, &tokenHash)
	if err != nil {
		return nil, mapError(err)
	}
	invite := toTeamInvite(i)
	return &invite, nil
}

func (r *TeamRepository) RotateInviteToken(ctx context.Context, id uuid.UUID, tokenHash string) error {
	return expectRows(r.q(ctx).RotateTeamInviteToken(ctx, db.RotateTeamInviteTokenParams{ID: id, TokenHash: &tokenHash}))
}

func (r *TeamRepository) ListPendingInvites(ctx context.Context, teamID uuid.UUID) ([]domain.TeamInvite, error) {
	rows, err := r.q(ctx).ListPendingTeamInvitesByTeam(ctx, teamID)
	if err != nil {
		return nil, mapError(err)
	}
	invites := make([]domain.TeamInvite, len(rows))
	for i, row := range rows {
		invites[i] = toTeamInvite(row)
	}
	return invites, nil
}

func (r *TeamRepository) ListPendingInvitesForEmail(ctx context.Context, email string) ([]domain.TeamInviteDetails, error) {
	rows, err := r.q(ctx).ListPendingTeamInvitesForEmail(ctx, email)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]domain.TeamInviteDetails, len(rows))
	for i, row := range rows {
		invite := domain.TeamInvite{
			ID: row.ID, TeamID: row.TeamID, InviterID: row.InviterID, InviteeEmail: row.InviteeEmail,
			Role: row.Role, Accepted: row.Accepted, ExpiresAt: row.ExpiresAt, CreatedAt: row.CreatedAt,
		}
		if row.TokenHash != nil {
			invite.TokenHash = *row.TokenHash
		}
		out[i] = domain.TeamInviteDetails{TeamInvite: invite, TeamName: row.TeamName, InviterName: row.InviterName, InviterEmail: row.InviterEmail}
	}
	return out, nil
}

func (r *TeamRepository) PendingInviteExists(ctx context.Context, teamID uuid.UUID, email string) (bool, error) {
	exists, err := r.q(ctx).PendingTeamInviteExists(ctx, db.PendingTeamInviteExistsParams{TeamID: teamID, Email: email})
	return exists, mapError(err)
}

func (r *TeamRepository) AcceptInvite(ctx context.Context, id uuid.UUID) error {
	return expectRows(r.q(ctx).AcceptTeamInvite(ctx, id))
}

func (r *TeamRepository) DeleteInvite(ctx context.Context, id uuid.UUID) error {
	return expectRows(r.q(ctx).DeleteTeamInvite(ctx, id))
}

func (r *TeamRepository) DeleteExpiredInvites(ctx context.Context) (int64, error) {
	n, err := r.q(ctx).DeleteExpiredTeamInvites(ctx)
	return n, mapError(err)
}
