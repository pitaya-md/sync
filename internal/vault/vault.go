package vault

import (
	"context"
	"errors"
	"github.com/pitaya-md/sync/internal/platform/bus"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/authz"
)

const (
	CreationEveryone = "everyone"
	CreationAdmins   = "admins"
)

type Service struct {
	bus             bus.Bus
	vaults          VaultRepository
	members         VaultMemberRepository
	keys            VaultKeyRepository
	files           FileRepository
	users           UserRepository
	snapshots       FileSnapshotRepository
	shares          ShareBlobLister
	blobQueue       BlobQueue
	tx              Transactor
	authz           *authz.Authorizer
	creationPolicy  string
	quotaManaged    bool
	defaultQuota    int64
	maxOwnedVaults  int
	ownedVaultLimit func(ctx context.Context, userID uuid.UUID) (int, error)
	teams           TeamDirectory
	vaultKey        []byte
}

type Deps struct {
	Vaults          VaultRepository
	Members         VaultMemberRepository
	Keys            VaultKeyRepository
	Files           FileRepository
	Invites         VaultInviteRepository
	Users           UserRepository
	Snapshots       FileSnapshotRepository
	Shares          ShareBlobLister
	BlobQueue       BlobQueue
	Tx              Transactor
	Authz           *authz.Authorizer
	CreationPolicy  string
	QuotaManaged    bool
	DefaultQuota    int64
	MaxOwnedVaults  int
	OwnedVaultLimit func(ctx context.Context, userID uuid.UUID) (int, error)
	Bus             bus.Bus
	Teams           TeamDirectory
	VaultKey        []byte
}

func NewService(d Deps) *Service {
	authorizer := d.Authz
	if authorizer == nil {
		authorizer = authz.New(d.Members)
	}
	policy := d.CreationPolicy
	if policy == "" {
		policy = CreationEveryone
	}
	return &Service{
		vaults:          d.Vaults,
		members:         d.Members,
		keys:            d.Keys,
		files:           d.Files,
		users:           d.Users,
		snapshots:       d.Snapshots,
		shares:          d.Shares,
		blobQueue:       d.BlobQueue,
		tx:              d.Tx,
		authz:           authorizer,
		creationPolicy:  policy,
		quotaManaged:    d.QuotaManaged,
		defaultQuota:    d.DefaultQuota,
		maxOwnedVaults:  d.MaxOwnedVaults,
		ownedVaultLimit: d.OwnedVaultLimit,
		bus:             d.Bus,
		teams:           d.Teams,
		vaultKey:        d.VaultKey,
	}
}

type CreateVaultInput struct {
	ID                uuid.UUID
	Name              string
	Description       string
	Icon              string
	UserID            uuid.UUID
	TeamID            uuid.UUID
	EncryptionMode    domain.EncryptionMode
	EncryptedVaultKey []byte
}

type VaultInfo struct {
	ID                  uuid.UUID
	Name                string
	Description         string
	Icon                string
	OwnerID             uuid.UUID
	TeamID              *uuid.UUID
	EncryptionMode      domain.EncryptionMode
	Role                domain.VaultRole
	MemberCount         int
	HasKey              bool
	AllowedEmailDomains []string
	AllowGuests         bool
	AllowPublicLinks    bool
	StorageUsedBytes    int64
	StorageQuotaBytes   *int64
	CreatedAt           time.Time
	UpdatedAt           time.Time
	Summary             *Summary
}

func loadVaultInfo(ctx context.Context, vaults VaultRepository, vaultID, userID uuid.UUID) (*VaultInfo, error) {
	summary, err := vaults.GetSummaryForUser(ctx, vaultID, userID)
	if err != nil {
		return nil, err
	}
	info := toVaultInfo(&summary.Vault, summary.Role)
	info.MemberCount = summary.MemberCount
	info.HasKey = summary.HasKey
	return info, nil
}

func toVaultInfo(v *domain.Vault, role domain.VaultRole) *VaultInfo {
	return &VaultInfo{
		ID:                  v.ID,
		Name:                v.Name,
		Description:         v.Description,
		Icon:                v.Icon,
		OwnerID:             v.OwnerID,
		TeamID:              v.TeamID,
		EncryptionMode:      v.EncryptionMode,
		Role:                role,
		AllowedEmailDomains: v.AllowedEmailDomains,
		AllowGuests:         v.AllowGuests,
		AllowPublicLinks:    v.AllowPublicLinks,
		StorageUsedBytes:    v.StorageUsedBytes,
		StorageQuotaBytes:   v.StorageQuotaBytes,
		CreatedAt:           v.CreatedAt,
		UpdatedAt:           v.UpdatedAt,
	}
}

func (s *Service) Create(ctx context.Context, input CreateVaultInput) (*VaultInfo, error) {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		return nil, domain.ErrInvalidInput
	}
	if !input.EncryptionMode.Valid() {
		return nil, domain.ErrInvalidInput
	}
	if input.EncryptionMode == domain.EncryptionManaged && len(input.EncryptedVaultKey) > 0 {
		return nil, domain.ErrInvalidInput
	}
	if err := s.checkCreationPolicy(ctx, input.UserID); err != nil {
		return nil, err
	}
	if err := s.checkOwnedVaultLimit(ctx, input.UserID, input.ID); err != nil {
		return nil, err
	}
	if input.TeamID != uuid.Nil {
		if s.teams == nil {
			return nil, domain.ErrInvalidInput
		}
		if err := s.teams.RequireManager(ctx, input.TeamID, input.UserID); err != nil {
			return nil, err
		}
	}

	now := time.Now()
	vault := &domain.Vault{
		ID:               input.ID,
		Name:             input.Name,
		Description:      input.Description,
		Icon:             input.Icon,
		OwnerID:          input.UserID,
		EncryptionMode:   input.EncryptionMode,
		AllowGuests:      true,
		AllowPublicLinks: true,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if input.TeamID != uuid.Nil {
		teamID := input.TeamID
		vault.TeamID = &teamID
	}
	if input.EncryptionMode == domain.EncryptionManaged {
		plain, err := NewManagedKey()
		if err != nil {
			return nil, err
		}
		sealed, err := SealManagedKey(s.vaultKey, plain)
		if err != nil {
			return nil, err
		}
		vault.ManagedKey = sealed
	}
	if vault.ID == uuid.Nil {
		vault.ID = uuid.New()
	}
	if s.defaultQuota > 0 {
		quota := s.defaultQuota
		vault.StorageQuotaBytes = &quota
	}

	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if txErr := s.vaults.Create(ctx, vault); txErr != nil {
			return txErr
		}
		if txErr := s.members.Add(ctx, &domain.VaultMember{
			VaultID:  vault.ID,
			UserID:   input.UserID,
			Role:     domain.VaultRoleOwner,
			JoinedAt: now,
		}); txErr != nil {
			return txErr
		}
		if input.EncryptionMode == domain.EncryptionManaged || len(input.EncryptedVaultKey) == 0 {
			return nil
		}
		return s.keys.Upsert(ctx, &domain.VaultKey{
			VaultID:      vault.ID,
			UserID:       input.UserID,
			EncryptedKey: input.EncryptedVaultKey,
			CreatedAt:    now,
			UpdatedAt:    now,
		})
	})
	if errors.Is(err, domain.ErrAlreadyExists) && input.ID != uuid.Nil {
		existing, getErr := s.vaults.GetByID(ctx, input.ID)
		if getErr != nil {
			return nil, getErr
		}
		if existing.OwnerID != input.UserID {
			return nil, domain.ErrAlreadyExists
		}
		return loadVaultInfo(ctx, s.vaults, input.ID, input.UserID)
	}
	if err != nil {
		return nil, err
	}

	notifyTeam(ctx, s.teams, vault.TeamID)
	info := toVaultInfo(vault, domain.VaultRoleOwner)
	info.MemberCount = 1
	info.HasKey = input.EncryptionMode == domain.EncryptionManaged || len(input.EncryptedVaultKey) > 0
	return info, nil
}

func (s *Service) checkOwnedVaultLimit(ctx context.Context, userID uuid.UUID, requestedID uuid.UUID) error {
	limit := s.maxOwnedVaults
	if s.ownedVaultLimit != nil {
		var err error
		limit, err = s.ownedVaultLimit(ctx, userID)
		if err != nil {
			return err
		}
	}
	if limit <= 0 {
		return nil
	}
	summaries, err := s.vaults.ListSummariesForUser(ctx, userID)
	if err != nil {
		return err
	}
	owned := 0
	for i := range summaries {
		if requestedID != uuid.Nil && summaries[i].Vault.ID == requestedID {
			return nil
		}
		if summaries[i].Role == domain.VaultRoleOwner {
			owned++
		}
	}
	if owned >= limit {
		return domain.ErrLimitReached
	}
	return nil
}

func (s *Service) checkCreationPolicy(ctx context.Context, userID uuid.UUID) error {
	if s.creationPolicy != CreationAdmins || s.users == nil {
		return nil
	}
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if !user.IsInstanceAdmin {
		return domain.ErrInsufficientRole
	}
	return nil
}

func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]VaultInfo, error) {
	summaries, err := s.vaults.ListSummariesForUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	result := make([]VaultInfo, 0, len(summaries))
	for i := range summaries {
		info := toVaultInfo(&summaries[i].Vault, summaries[i].Role)
		info.MemberCount = summaries[i].MemberCount
		info.HasKey = summaries[i].HasKey
		result = append(result, *info)
	}
	return result, nil
}

func (s *Service) Get(ctx context.Context, userID uuid.UUID, vaultID uuid.UUID) (*VaultInfo, error) {
	if _, err := s.authz.Require(ctx, vaultID, userID, domain.PermFileRead); err != nil {
		return nil, err
	}
	return loadVaultInfo(ctx, s.vaults, vaultID, userID)
}

type UpdateVaultInput struct {
	UserID              uuid.UUID
	VaultID             uuid.UUID
	Name                string
	Description         *string
	Icon                *string
	AllowedEmailDomains *[]string
	AllowGuests         *bool
	AllowPublicLinks    *bool
	StorageQuotaBytes   **int64
}

func (s *Service) Update(ctx context.Context, input UpdateVaultInput) (*VaultInfo, error) {
	_, err := s.authz.Require(ctx, input.VaultID, input.UserID, domain.PermVaultUpdate)
	if err != nil {
		return nil, err
	}

	if input.StorageQuotaBytes != nil {
		if !s.quotaManaged {
			return nil, domain.ErrInvalidInput
		}
		if err := s.requireInstanceAdmin(ctx, input.UserID); err != nil {
			return nil, err
		}
	}

	guestsChanged := false
	var teamID *uuid.UUID
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		vault, err := s.vaults.GetForUpdate(ctx, input.VaultID)
		if err != nil {
			return err
		}
		teamID = vault.TeamID
		guestsChanged, err = applyVaultUpdate(vault, input)
		if err != nil {
			return err
		}
		return s.vaults.Update(ctx, vault)
	})
	if err != nil {
		return nil, err
	}
	if guestsChanged {
		s.authz.InvalidateVault(input.VaultID)
		bus.PublishVaultAccessChanged(ctx, s.bus, input.VaultID)
	}
	notifyTeam(ctx, s.teams, teamID)
	return loadVaultInfo(ctx, s.vaults, input.VaultID, input.UserID)
}

func applyVaultUpdate(vault *domain.Vault, input UpdateVaultInput) (bool, error) {
	if name := strings.TrimSpace(input.Name); name != "" {
		vault.Name = name
	}
	if input.Description != nil {
		vault.Description = *input.Description
	}
	if input.Icon != nil {
		vault.Icon = *input.Icon
	}
	if input.AllowedEmailDomains != nil {
		domains, ok := normalizeDomains(*input.AllowedEmailDomains)
		if !ok {
			return false, domain.ErrInvalidInput
		}
		vault.AllowedEmailDomains = domains
	}
	guestsChanged := false
	if input.AllowGuests != nil {
		guestsChanged = vault.AllowGuests != *input.AllowGuests
		vault.AllowGuests = *input.AllowGuests
	}
	if input.AllowPublicLinks != nil {
		vault.AllowPublicLinks = *input.AllowPublicLinks
	}
	if input.StorageQuotaBytes != nil {
		vault.StorageQuotaBytes = *input.StorageQuotaBytes
	}
	vault.UpdatedAt = time.Now()
	return guestsChanged, nil
}

func (s *Service) requireInstanceAdmin(ctx context.Context, userID uuid.UUID) error {
	if s.users == nil {
		return domain.ErrInsufficientRole
	}
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if !user.IsInstanceAdmin {
		return domain.ErrInsufficientRole
	}
	return nil
}

func normalizeDomains(domains []string) ([]string, bool) {
	result := make([]string, 0, len(domains))
	seen := make(map[string]bool, len(domains))
	for _, d := range domains {
		d = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(d), "@")))
		if d == "" {
			continue
		}
		if strings.ContainsAny(d, " @/") || !strings.Contains(d, ".") {
			return nil, false
		}
		if !seen[d] {
			seen[d] = true
			result = append(result, d)
		}
	}
	return result, true
}

func (s *Service) Delete(ctx context.Context, userID uuid.UUID, vaultID uuid.UUID) error {
	if _, err := s.authz.Require(ctx, vaultID, userID, domain.PermVaultDelete); err != nil {
		return err
	}

	vault, err := s.vaults.GetByID(ctx, vaultID)
	if err != nil {
		return err
	}
	members, err := s.members.ListByVaultID(ctx, vaultID)
	if err != nil {
		return err
	}

	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if s.snapshots != nil && s.blobQueue != nil {
			keys, err := s.snapshots.ListBlobKeysByVault(ctx, vaultID)
			if err != nil {
				return err
			}
			if s.shares != nil {
				shareKeys, err := s.shares.ListBlobsByVault(ctx, vaultID)
				if err != nil {
					return err
				}
				keys = append(keys, shareKeys...)
			}
			if err := s.blobQueue.EnqueueDeletion(ctx, keys...); err != nil {
				return err
			}
		}
		return s.vaults.Delete(ctx, vaultID)
	})
	if err != nil {
		return err
	}

	s.authz.InvalidateVault(vaultID)
	publishCtx := context.WithoutCancel(ctx)
	for i := range members {
		bus.PublishAccessChanged(publishCtx, s.bus, vaultID, members[i].UserID)
	}
	bus.PublishVaultAccessChanged(publishCtx, s.bus, vaultID)
	notifyTeam(publishCtx, s.teams, vault.TeamID)
	return nil
}
