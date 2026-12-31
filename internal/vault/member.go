package vault

import (
	"context"
	"errors"

	"github.com/pitaya-md/sync/internal/platform/authz"
	"github.com/pitaya-md/sync/internal/platform/bus"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type MemberService struct {
	members       VaultMemberRepository
	keys          VaultKeyRepository
	vaults        VaultRepository
	users         UserRepository
	access        AccessRepository
	tx            Transactor
	authz         *authz.Authorizer
	bus           bus.Bus
	teams         TeamDirectory
	guestsEnabled bool
	onMemberLost  func(ctx context.Context, vaultID, userID uuid.UUID) error
}

type MemberDeps struct {
	Members       VaultMemberRepository
	Keys          VaultKeyRepository
	Vaults        VaultRepository
	Users         UserRepository
	Access        AccessRepository
	Tx            Transactor
	Bus           bus.Bus
	Teams         TeamDirectory
	Authz         *authz.Authorizer
	GuestsEnabled bool
	OnMemberLost  func(ctx context.Context, vaultID, userID uuid.UUID) error
}

func NewMemberService(d MemberDeps) *MemberService {
	authorizer := d.Authz
	if authorizer == nil {
		authorizer = authz.New(d.Members)
	}
	return &MemberService{
		members:       d.Members,
		keys:          d.Keys,
		vaults:        d.Vaults,
		users:         d.Users,
		access:        d.Access,
		tx:            d.Tx,
		bus:           d.Bus,
		teams:         d.Teams,
		authz:         authorizer,
		guestsEnabled: d.GuestsEnabled,
		onMemberLost:  d.OnMemberLost,
	}
}

type MemberInfo struct {
	VaultID     uuid.UUID
	UserID      uuid.UUID
	Email       string
	DisplayName string
	AvatarURL   string
	PublicKey   []byte
	HasKey      bool
	Role        domain.VaultRole
	JoinedAt    string
}

func (s *MemberService) List(ctx context.Context, actorID uuid.UUID, vaultID uuid.UUID) ([]MemberInfo, error) {
	if _, err := s.authz.Require(ctx, vaultID, actorID, domain.PermMemberRead); err != nil {
		return nil, err
	}

	members, err := s.members.ListByVaultID(ctx, vaultID)
	if err != nil {
		return nil, err
	}

	ids := make([]uuid.UUID, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.UserID)
	}
	users, err := s.users.ListByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]*domain.User, len(users))
	for i := range users {
		byID[users[i].ID] = &users[i]
	}

	keys, err := s.keys.ListByVaultID(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	hasKey := make(map[uuid.UUID]bool, len(keys))
	for _, k := range keys {
		hasKey[k.UserID] = true
	}
	managed := false
	if s.vaults != nil {
		if vault, err := s.vaults.GetByID(ctx, vaultID); err == nil && vault.EncryptionMode == domain.EncryptionManaged {
			managed = true
		}
	}

	result := make([]MemberInfo, 0, len(members))
	for _, m := range members {
		user, ok := byID[m.UserID]
		if !ok {
			continue
		}
		result = append(result, MemberInfo{
			VaultID:     m.VaultID,
			UserID:      m.UserID,
			Email:       user.Email,
			DisplayName: user.DisplayName,
			AvatarURL:   user.AvatarURL(),
			PublicKey:   user.PublicKey,
			HasKey:      managed || hasKey[m.UserID],
			Role:        m.Role,
			JoinedAt:    m.JoinedAt.Format("2006-01-02T15:04:05Z"),
		})
	}

	return result, nil
}

type UpdateMemberRoleInput struct {
	ActorID uuid.UUID
	VaultID uuid.UUID
	UserID  uuid.UUID
	Role    domain.VaultRole
}

func (s *MemberService) UpdateRole(ctx context.Context, input UpdateMemberRoleInput) error {
	if !input.Role.Valid() || input.Role == domain.VaultRoleOwner {
		return domain.ErrInvalidInput
	}

	actor, err := s.authz.Require(ctx, input.VaultID, input.ActorID, domain.PermMemberManage)
	if err != nil {
		return err
	}

	target, err := s.members.GetByVaultAndUser(ctx, input.VaultID, input.UserID)
	if err != nil {
		return err
	}

	if !actor.Role.CanAssign(target.Role, input.Role) {
		return domain.ErrInsufficientRole
	}
	if input.Role == domain.VaultRoleGuest && target.Role != domain.VaultRoleGuest && !s.guestsEnabled {
		return domain.ErrFeatureDisabled
	}

	if err := runInTx(ctx, s.tx, func(ctx context.Context) error {
		if err := s.members.UpdateRole(ctx, input.VaultID, input.UserID, input.Role); err != nil {
			return err
		}
		if input.Role == domain.VaultRoleGuest && s.onMemberLost != nil {
			return s.onMemberLost(ctx, input.VaultID, input.UserID)
		}
		return nil
	}); err != nil {
		return err
	}

	s.accessChanged(ctx, input.VaultID, input.UserID)
	bus.PublishVaultEvent(ctx, s.bus, input.VaultID, bus.VaultEventMemberRoleChanged, map[string]any{
		"user_id": input.UserID.String(),
		"role":    string(input.Role),
	})
	s.notifyTeam(ctx, input.VaultID)
	return nil
}

type RemoveMemberInput struct {
	ActorID uuid.UUID
	VaultID uuid.UUID
	UserID  uuid.UUID
}

func (s *MemberService) Remove(ctx context.Context, input RemoveMemberInput) error {
	if input.ActorID == input.UserID {
		self, err := s.authz.Require(ctx, input.VaultID, input.ActorID, domain.PermFileRead)
		if err != nil {
			return err
		}
		if self.Role == domain.VaultRoleOwner {
			return domain.ErrInvalidInput
		}
		return s.remove(ctx, input.VaultID, input.UserID)
	}

	actor, err := s.authz.Require(ctx, input.VaultID, input.ActorID, domain.PermMemberManage)
	if err != nil {
		return err
	}

	target, err := s.members.GetByVaultAndUser(ctx, input.VaultID, input.UserID)
	if err != nil {
		return err
	}

	if !actor.Role.Outranks(target.Role) {
		return domain.ErrInsufficientRole
	}

	return s.remove(ctx, input.VaultID, input.UserID)
}

func (s *MemberService) remove(ctx context.Context, vaultID, userID uuid.UUID) error {
	if err := runInTx(ctx, s.tx, func(ctx context.Context) error {
		if s.access != nil {
			if err := s.access.RemovePrincipal(ctx, vaultID, domain.PrincipalUser, userID); err != nil {
				return err
			}
		}
		if err := s.members.Remove(ctx, vaultID, userID); err != nil {
			return err
		}
		if err := s.keys.Delete(ctx, vaultID, userID); err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if s.onMemberLost != nil {
			if err := s.onMemberLost(ctx, vaultID, userID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}

	s.accessChanged(ctx, vaultID, userID)
	bus.PublishVaultEvent(ctx, s.bus, vaultID, bus.VaultEventMemberRemoved, map[string]any{
		"user_id": userID.String(),
	})
	s.notifyTeam(ctx, vaultID)
	return nil
}

func (s *MemberService) accessChanged(ctx context.Context, vaultID, userID uuid.UUID) {
	ctx = context.WithoutCancel(ctx)
	s.authz.InvalidateVault(vaultID)
	bus.PublishAccessChanged(ctx, s.bus, vaultID, userID)
	bus.PublishVaultAccessChanged(ctx, s.bus, vaultID)
}
