package team

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

const maxInviteVaults = 100

type InviteVaultInput struct {
	VaultID uuid.UUID
	Role    domain.VaultRole
}

func (s *Service) inviteVaults(ctx context.Context, input CreateInviteInput) ([]domain.TeamInviteVault, error) {
	if len(input.Vaults) == 0 {
		return nil, nil
	}
	if len(input.Vaults) > maxInviteVaults {
		return nil, domain.ErrInvalidInput
	}
	vaults, err := s.teamVaultsByID(ctx, input.TeamID)
	if err != nil {
		return nil, err
	}
	seen := make(map[uuid.UUID]bool, len(input.Vaults))
	out := make([]domain.TeamInviteVault, 0, len(input.Vaults))
	for _, item := range input.Vaults {
		if seen[item.VaultID] || !invitableRole(item.Role) {
			return nil, domain.ErrInvalidInput
		}
		seen[item.VaultID] = true
		vault, ok := vaults[item.VaultID]
		if !ok {
			return nil, domain.ErrNotFound
		}
		if !vault.AllowsEmail(input.InviteeEmail) {
			return nil, domain.ErrDomainNotAllowed
		}
		out = append(out, domain.TeamInviteVault{VaultID: vault.ID, Name: vault.Name, EncryptionMode: vault.EncryptionMode, Role: item.Role})
	}
	return out, nil
}

func (s *Service) openInviteVaults(ctx context.Context, invite *domain.TeamInvite, user *domain.User) ([]domain.TeamInviteVault, error) {
	granted, err := s.teams.ListInviteVaults(ctx, []uuid.UUID{invite.ID})
	if err != nil || len(granted[invite.ID]) == 0 {
		return nil, err
	}
	if err := s.RequireManager(ctx, invite.TeamID, invite.InviterID); err != nil {
		if errors.Is(err, domain.ErrInsufficientRole) {
			return nil, nil
		}
		return nil, err
	}
	vaults, err := s.teamVaultsByID(ctx, invite.TeamID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var opened []domain.TeamInviteVault
	for _, item := range granted[invite.ID] {
		vault, ok := vaults[item.VaultID]
		if !ok || !vault.AllowsEmail(user.Email) {
			continue
		}
		if len(vault.AllowedEmailDomains) > 0 && s.emailTrust == domain.EmailTrustVerified && user.EmailVerifiedAt == nil {
			return nil, domain.ErrEmailNotVerified
		}
		if _, err := s.members.GetByVaultAndUser(ctx, item.VaultID, user.ID); err == nil {
			continue
		} else if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
		if err := s.members.Add(ctx, &domain.VaultMember{VaultID: item.VaultID, UserID: user.ID, Role: item.Role, JoinedAt: now}); err != nil {
			return nil, err
		}
		opened = append(opened, item)
	}
	return opened, nil
}

func (s *Service) teamVaultsByID(ctx context.Context, teamID uuid.UUID) (map[uuid.UUID]*domain.Vault, error) {
	vaults, err := s.vaults.ListByTeam(ctx, teamID)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]*domain.Vault, len(vaults))
	for i := range vaults {
		byID[vaults[i].ID] = &vaults[i]
	}
	return byID, nil
}

func invitableRole(role domain.VaultRole) bool {
	return role == domain.VaultRoleAdmin || role == domain.VaultRoleEditor || role == domain.VaultRoleViewer
}

func sameInviteVaults(stored []domain.TeamInviteVault, requested []InviteVaultInput) bool {
	if len(stored) != len(requested) {
		return false
	}
	roles := make(map[uuid.UUID]domain.VaultRole, len(stored))
	for _, item := range stored {
		roles[item.VaultID] = item.Role
	}
	for _, item := range requested {
		if role, ok := roles[item.VaultID]; !ok || role != item.Role {
			return false
		}
		delete(roles, item.VaultID)
	}
	return true
}
