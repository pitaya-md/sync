package team

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/bus"
)

type VaultInfo struct {
	ID               uuid.UUID
	Name             string
	OwnerID          uuid.UUID
	EncryptionMode   domain.EncryptionMode
	Role             domain.VaultRole
	MemberCount      int
	HasKey           bool
	StorageUsedBytes int64
	Members          []VaultMemberInfo
}

type VaultMemberInfo struct {
	UserID      uuid.UUID
	Email       string
	DisplayName string
	AvatarURL   string
	Role        domain.VaultRole
	HasKey      bool
	JoinedAt    time.Time
}

func (s *Service) ListVaults(ctx context.Context, userID, teamID uuid.UUID, includeMembers bool) ([]VaultInfo, error) {
	member, err := s.requireMember(ctx, teamID, userID)
	if err != nil {
		return nil, err
	}
	if includeMembers && !member.Role.CanManage() {
		return nil, domain.ErrInsufficientRole
	}
	vaults, err := s.vaults.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, err
	}
	access, err := s.vaults.ListTeamMembers(ctx, teamID)
	if err != nil {
		return nil, err
	}
	byVault := make(map[uuid.UUID][]domain.VaultMemberAccess, len(vaults))
	for _, item := range access {
		byVault[item.VaultID] = append(byVault[item.VaultID], item)
	}
	users := map[uuid.UUID]domain.User{}
	if includeMembers {
		if users, err = s.usersOf(ctx, access); err != nil {
			return nil, err
		}
	}
	out := make([]VaultInfo, 0, len(vaults))
	for i := range vaults {
		vault := &vaults[i]
		info := VaultInfo{
			ID: vault.ID, Name: vault.Name, OwnerID: vault.OwnerID, EncryptionMode: vault.EncryptionMode,
			MemberCount: len(byVault[vault.ID]), StorageUsedBytes: vault.StorageUsedBytes,
		}
		for _, item := range byVault[vault.ID] {
			if item.UserID == userID {
				info.Role, info.HasKey = item.Role, item.HasKey
			}
			if includeMembers {
				user := users[item.UserID]
				info.Members = append(info.Members, VaultMemberInfo{
					UserID: item.UserID, Email: user.Email, DisplayName: user.DisplayName, AvatarURL: user.AvatarURL(),
					Role: item.Role, HasKey: item.HasKey, JoinedAt: item.JoinedAt,
				})
			}
		}
		if info.Role != "" || member.Role.CanManage() {
			out = append(out, info)
		}
	}
	return out, nil
}

func (s *Service) usersOf(ctx context.Context, access []domain.VaultMemberAccess) (map[uuid.UUID]domain.User, error) {
	byID := make(map[uuid.UUID]domain.User)
	ids := make([]uuid.UUID, 0, len(access))
	for _, item := range access {
		if _, seen := byID[item.UserID]; !seen {
			byID[item.UserID] = domain.User{}
			ids = append(ids, item.UserID)
		}
	}
	users, err := s.users.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, user := range users {
		byID[user.ID] = user
	}
	return byID, nil
}

type VaultMemberRef struct {
	ActorID uuid.UUID
	TeamID  uuid.UUID
	VaultID uuid.UUID
	UserID  uuid.UUID
}

func (s *Service) UpdateVaultMemberRole(ctx context.Context, ref VaultMemberRef, role domain.VaultRole) error {
	if !role.Valid() || role == domain.VaultRoleOwner {
		return domain.ErrInvalidInput
	}
	vault, member, err := s.manageableVaultMember(ctx, ref)
	if err != nil {
		return err
	}
	if member.Role == role {
		return nil
	}
	if role == domain.VaultRoleGuest && (!s.guestsEnabled || !vault.AllowGuests) {
		return domain.ErrFeatureDisabled
	}
	if err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.members.UpdateRole(ctx, ref.VaultID, ref.UserID, role); err != nil {
			return err
		}
		if role == domain.VaultRoleGuest && s.onMemberLost != nil {
			return s.onMemberLost(ctx, ref.VaultID, ref.UserID)
		}
		return nil
	}); err != nil {
		return err
	}
	s.publishVaultAccess(ctx, ref.VaultID, ref.UserID, bus.VaultEventMemberRoleChanged, map[string]any{
		"user_id": ref.UserID.String(),
		"role":    string(role),
	})
	s.Changed(ctx, ref.TeamID)
	return nil
}

func (s *Service) RemoveVaultMember(ctx context.Context, ref VaultMemberRef) error {
	vault, _, err := s.manageableVaultMember(ctx, ref)
	if err != nil {
		return err
	}
	team, err := s.teams.GetByID(ctx, ref.TeamID)
	if err != nil {
		return err
	}
	if err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		return s.dropVaultMember(ctx, team, vault, ref.UserID)
	}); err != nil {
		return err
	}
	s.publishVaultLoss(ctx, ref.VaultID, ref.UserID)
	s.Changed(ctx, ref.TeamID)
	return nil
}

func (s *Service) manageableVaultMember(ctx context.Context, ref VaultMemberRef) (*domain.Vault, *domain.VaultMember, error) {
	actor, err := s.requireMember(ctx, ref.TeamID, ref.ActorID)
	if err != nil {
		return nil, nil, err
	}
	if !actor.Role.CanManage() {
		return nil, nil, domain.ErrInsufficientRole
	}
	vault, err := s.teamVault(ctx, ref.TeamID, ref.VaultID)
	if err != nil {
		return nil, nil, err
	}
	member, err := s.members.GetByVaultAndUser(ctx, ref.VaultID, ref.UserID)
	if err != nil {
		return nil, nil, err
	}
	if member.Role == domain.VaultRoleOwner {
		return nil, nil, domain.ErrInsufficientRole
	}
	if actor.Role == domain.TeamRoleOwner || ref.ActorID == ref.UserID {
		return vault, member, nil
	}
	target, err := s.teams.GetMember(ctx, ref.TeamID, ref.UserID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, nil, err
	}
	if target != nil && target.Role.CanManage() {
		return nil, nil, domain.ErrInsufficientRole
	}
	return vault, member, nil
}

func (s *Service) teamVault(ctx context.Context, teamID, vaultID uuid.UUID) (*domain.Vault, error) {
	vault, err := s.vaults.GetByID(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	if vault.TeamID == nil || *vault.TeamID != teamID {
		return nil, domain.ErrNotFound
	}
	return vault, nil
}
