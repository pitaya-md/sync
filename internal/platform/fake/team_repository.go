package fake

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type TeamRepository struct {
	mu      sync.RWMutex
	teams   map[uuid.UUID]*domain.Team
	members map[string]*domain.TeamMember
	invites map[uuid.UUID]*domain.TeamInvite
	vaults  *VaultRepository
	users   *UserRepository
}

func NewTeamRepository() *TeamRepository {
	return &TeamRepository{
		teams:   make(map[uuid.UUID]*domain.Team),
		members: make(map[string]*domain.TeamMember),
		invites: make(map[uuid.UUID]*domain.TeamInvite),
	}
}

func (r *TeamRepository) ResolveDetailsWith(vaults *VaultRepository, users *UserRepository) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.vaults = vaults
	r.users = users
}

func teamMemberKey(teamID, userID uuid.UUID) string {
	return teamID.String() + ":" + userID.String()
}

func (r *TeamRepository) Create(_ context.Context, team *domain.Team) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.teams[team.ID]; exists {
		return domain.ErrAlreadyExists
	}
	stored := *team
	r.teams[team.ID] = &stored
	return nil
}

func (r *TeamRepository) GetByID(_ context.Context, id uuid.UUID) (*domain.Team, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	team, ok := r.teams[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	result := *team
	return &result, nil
}

func (r *TeamRepository) GetForUpdate(ctx context.Context, id uuid.UUID) (*domain.Team, error) {
	return r.GetByID(ctx, id)
}

func (r *TeamRepository) TransferOwner(_ context.Context, teamID, ownerID uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	team, ok := r.teams[teamID]
	if !ok {
		return domain.ErrNotFound
	}
	team.OwnerID = ownerID
	return nil
}

func (r *TeamRepository) Update(_ context.Context, team *domain.Team) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.teams[team.ID]; !ok {
		return domain.ErrNotFound
	}
	stored := *team
	r.teams[team.ID] = &stored
	return nil
}

func (r *TeamRepository) UpdateImage(_ context.Context, teamID uuid.UUID, imageKey string, imageBytes int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	team, ok := r.teams[teamID]
	if !ok {
		return domain.ErrNotFound
	}
	team.ImageKey = imageKey
	team.ImageBytes = imageBytes
	return nil
}

func (r *TeamRepository) SumOwnedImageBytes(_ context.Context, ownerID uuid.UUID) (int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var total int64
	for _, team := range r.teams {
		if team.OwnerID == ownerID {
			total += team.ImageBytes
		}
	}
	return total, nil
}

func (r *TeamRepository) Delete(_ context.Context, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.teams[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.teams, id)
	for key, member := range r.members {
		if member.TeamID == id {
			delete(r.members, key)
		}
	}
	for inviteID, invite := range r.invites {
		if invite.TeamID == id {
			delete(r.invites, inviteID)
		}
	}
	if r.vaults != nil {
		r.vaults.detachTeam(id)
	}
	return nil
}

func (r *VaultRepository) detachTeam(teamID uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, vault := range r.vaults {
		if vault.TeamID != nil && *vault.TeamID == teamID {
			vault.TeamID = nil
		}
	}
}

func (r *TeamRepository) ListForUser(_ context.Context, userID uuid.UUID) ([]domain.Team, []domain.TeamRole, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var teams []domain.Team
	var roles []domain.TeamRole
	for _, member := range r.members {
		if member.UserID != userID {
			continue
		}
		team, ok := r.teams[member.TeamID]
		if !ok {
			continue
		}
		teams = append(teams, *team)
		roles = append(roles, member.Role)
	}
	return teams, roles, nil
}

func (r *TeamRepository) AddMember(_ context.Context, member *domain.TeamMember) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := teamMemberKey(member.TeamID, member.UserID)
	if _, exists := r.members[key]; exists {
		return domain.ErrAlreadyExists
	}
	stored := *member
	r.members[key] = &stored
	return nil
}

func (r *TeamRepository) GetMember(_ context.Context, teamID, userID uuid.UUID) (*domain.TeamMember, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	member, ok := r.members[teamMemberKey(teamID, userID)]
	if !ok {
		return nil, domain.ErrNotFound
	}
	result := *member
	return &result, nil
}

func (r *TeamRepository) ListMembers(_ context.Context, teamID uuid.UUID) ([]domain.TeamMember, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var result []domain.TeamMember
	for _, member := range r.members {
		if member.TeamID == teamID {
			result = append(result, *member)
		}
	}
	return result, nil
}

func (r *TeamRepository) UpdateMemberRole(_ context.Context, teamID, userID uuid.UUID, role domain.TeamRole) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	member, ok := r.members[teamMemberKey(teamID, userID)]
	if !ok {
		return domain.ErrNotFound
	}
	member.Role = role
	return nil
}

func (r *TeamRepository) RemoveMember(_ context.Context, teamID, userID uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := teamMemberKey(teamID, userID)
	if _, ok := r.members[key]; !ok {
		return domain.ErrNotFound
	}
	delete(r.members, key)
	return nil
}

func (r *TeamRepository) CreateInvite(_ context.Context, invite *domain.TeamInvite) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.invites[invite.ID]; exists {
		return domain.ErrAlreadyExists
	}
	stored := *invite
	stored.Vaults = slices.Clone(invite.Vaults)
	r.invites[invite.ID] = &stored
	return nil
}

func (r *TeamRepository) ListInviteVaults(ctx context.Context, inviteIDs []uuid.UUID) (map[uuid.UUID][]domain.TeamInviteVault, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[uuid.UUID][]domain.TeamInviteVault, len(inviteIDs))
	for _, id := range inviteIDs {
		invite, ok := r.invites[id]
		if !ok || r.vaults == nil {
			continue
		}
		for _, item := range invite.Vaults {
			vault, err := r.vaults.GetByID(ctx, item.VaultID)
			if err != nil || vault.TeamID == nil || *vault.TeamID != invite.TeamID {
				continue
			}
			out[id] = append(out[id], domain.TeamInviteVault{
				VaultID: vault.ID, Name: vault.Name, EncryptionMode: vault.EncryptionMode, Role: item.Role,
			})
		}
		slices.SortFunc(out[id], func(a, b domain.TeamInviteVault) int { return strings.Compare(a.Name, b.Name) })
	}
	return out, nil
}

func (r *TeamRepository) GetInvite(_ context.Context, id uuid.UUID) (*domain.TeamInvite, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	invite, ok := r.invites[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	result := *invite
	return &result, nil
}

func (r *TeamRepository) GetInviteByTokenHash(_ context.Context, tokenHash string) (*domain.TeamInvite, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, invite := range r.invites {
		if invite.TokenHash == tokenHash {
			result := *invite
			return &result, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *TeamRepository) RotateInviteToken(_ context.Context, id uuid.UUID, tokenHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	invite, ok := r.invites[id]
	if !ok || invite.Accepted {
		return domain.ErrNotFound
	}
	invite.TokenHash = tokenHash
	return nil
}

func (r *TeamRepository) ListPendingInvites(_ context.Context, teamID uuid.UUID) ([]domain.TeamInvite, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var result []domain.TeamInvite
	now := time.Now()
	for _, invite := range r.invites {
		if invite.TeamID == teamID && !invite.Accepted && now.Before(invite.ExpiresAt) {
			result = append(result, *invite)
		}
	}
	return result, nil
}

func (r *TeamRepository) ListPendingInvitesForEmail(_ context.Context, email string) ([]domain.TeamInviteDetails, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var result []domain.TeamInviteDetails
	now := time.Now()
	for _, invite := range r.invites {
		if invite.Accepted || !now.Before(invite.ExpiresAt) || !strings.EqualFold(invite.InviteeEmail, email) {
			continue
		}
		details := domain.TeamInviteDetails{TeamInvite: *invite}
		if team, ok := r.teams[invite.TeamID]; ok {
			details.TeamName = team.Name
		}
		if r.users != nil {
			if user, err := r.users.GetByID(context.Background(), invite.InviterID); err == nil {
				details.InviterName = user.DisplayName
				details.InviterEmail = user.Email
			}
		}
		result = append(result, details)
	}
	return result, nil
}

func (r *TeamRepository) PendingInviteExists(_ context.Context, teamID uuid.UUID, email string) (bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	now := time.Now()
	for _, invite := range r.invites {
		if invite.TeamID == teamID && !invite.Accepted && now.Before(invite.ExpiresAt) && strings.EqualFold(invite.InviteeEmail, email) {
			return true, nil
		}
	}
	return false, nil
}

func (r *TeamRepository) AcceptInvite(_ context.Context, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	invite, ok := r.invites[id]
	if !ok || invite.Accepted {
		return domain.ErrNotFound
	}
	invite.Accepted = true
	return nil
}

func (r *TeamRepository) DeleteInvite(_ context.Context, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.invites[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.invites, id)
	return nil
}

func (r *TeamRepository) DeleteExpiredInvites(_ context.Context) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var deleted int64
	now := time.Now()
	for id, invite := range r.invites {
		if !invite.Accepted && now.After(invite.ExpiresAt) {
			delete(r.invites, id)
			deleted++
		}
	}
	return deleted, nil
}
