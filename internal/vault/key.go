package vault

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/pitaya-md/sync/internal/platform/authz"
	"github.com/pitaya-md/sync/internal/platform/bus"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

const x25519PublicKeySize = 32

type KeyService struct {
	keys     VaultKeyRepository
	members  VaultMemberRepository
	vaults   VaultRepository
	users    UserRepository
	authz    *authz.Authorizer
	bus      bus.Bus
	vaultKey []byte
}

type KeyDeps struct {
	Keys     VaultKeyRepository
	Members  VaultMemberRepository
	Vaults   VaultRepository
	Users    UserRepository
	Bus      bus.Bus
	Authz    *authz.Authorizer
	VaultKey []byte
}

func NewKeyService(d KeyDeps) *KeyService {
	authorizer := d.Authz
	if authorizer == nil {
		authorizer = authz.New(d.Members)
	}
	return &KeyService{
		keys:     d.Keys,
		members:  d.Members,
		vaults:   d.Vaults,
		users:    d.Users,
		bus:      d.Bus,
		authz:    authorizer,
		vaultKey: d.VaultKey,
	}
}

func (s *KeyService) vaultMode(ctx context.Context, vaultID uuid.UUID) (*domain.Vault, error) {
	if s.vaults == nil {
		return &domain.Vault{ID: vaultID, EncryptionMode: domain.EncryptionE2E}, nil
	}
	return s.vaults.GetByID(ctx, vaultID)
}

func (s *KeyService) rejectManaged(ctx context.Context, vaultID uuid.UUID) error {
	vault, err := s.vaultMode(ctx, vaultID)
	if err != nil {
		return err
	}
	if vault.EncryptionMode == domain.EncryptionManaged {
		return domain.ErrInvalidInput
	}
	return nil
}

func (s *KeyService) OpenManaged(ctx context.Context, vaultID uuid.UUID) ([]byte, error) {
	vault, err := s.vaultMode(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	if vault.EncryptionMode != domain.EncryptionManaged {
		return nil, domain.ErrInvalidInput
	}
	return OpenManagedKey(s.vaultKey, vault.ManagedKey)
}

type VaultKeyInfo struct {
	VaultID      uuid.UUID
	UserID       uuid.UUID
	EncryptedKey []byte
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type UpsertVaultKeyInput struct {
	ActorID      uuid.UUID
	VaultID      uuid.UUID
	EncryptedKey []byte
}

func (s *KeyService) Upsert(ctx context.Context, input UpsertVaultKeyInput) (*VaultKeyInfo, error) {
	if len(input.EncryptedKey) == 0 {
		return nil, domain.ErrInvalidInput
	}

	if _, err := s.authz.Require(ctx, input.VaultID, input.ActorID, domain.PermFileRead); err != nil {
		return nil, err
	}
	if err := s.rejectManaged(ctx, input.VaultID); err != nil {
		return nil, err
	}

	return s.store(ctx, input.VaultID, input.ActorID, input.EncryptedKey)
}

type GrantVaultKeyInput struct {
	ActorID      uuid.UUID
	VaultID      uuid.UUID
	UserID       uuid.UUID
	EncryptedKey []byte
}

func (s *KeyService) Grant(ctx context.Context, input GrantVaultKeyInput) (*VaultKeyInfo, error) {
	if len(input.EncryptedKey) == 0 {
		return nil, domain.ErrInvalidInput
	}

	actor, err := s.authz.Require(ctx, input.VaultID, input.ActorID, domain.PermKeyGrant)
	if err != nil {
		return nil, err
	}
	if err := s.rejectManaged(ctx, input.VaultID); err != nil {
		return nil, err
	}

	target, err := s.members.GetByVaultAndUser(ctx, input.VaultID, input.UserID)
	if err != nil {
		return nil, err
	}

	if _, err := s.keys.GetByVaultAndUser(ctx, input.VaultID, input.UserID); err == nil {
		if input.UserID == input.ActorID || !actor.Role.Outranks(target.Role) {
			return nil, domain.ErrKeyExists
		}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	info, err := s.store(ctx, input.VaultID, input.UserID, input.EncryptedKey)
	if err != nil {
		return nil, err
	}

	bus.PublishVaultEvent(ctx, s.bus, input.VaultID, bus.VaultEventKeyGranted, map[string]any{
		"user_id": input.UserID.String(),
	})
	return info, nil
}

func (s *KeyService) store(ctx context.Context, vaultID, userID uuid.UUID, encryptedKey []byte) (*VaultKeyInfo, error) {
	now := time.Now()
	key := &domain.VaultKey{
		VaultID:      vaultID,
		UserID:       userID,
		EncryptedKey: encryptedKey,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.keys.Upsert(ctx, key); err != nil {
		return nil, err
	}

	return toVaultKeyInfo(key), nil
}

func (s *KeyService) Get(ctx context.Context, actorID uuid.UUID, vaultID uuid.UUID) (*VaultKeyInfo, error) {
	if _, err := s.authz.Require(ctx, vaultID, actorID, domain.PermFileRead); err != nil {
		return nil, err
	}

	vault, err := s.vaultMode(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	if vault.EncryptionMode == domain.EncryptionManaged {
		plain, err := OpenManagedKey(s.vaultKey, vault.ManagedKey)
		if err != nil {
			return nil, err
		}
		now := vault.UpdatedAt
		return &VaultKeyInfo{VaultID: vaultID, UserID: actorID, EncryptedKey: plain, CreatedAt: vault.CreatedAt, UpdatedAt: now}, nil
	}

	key, err := s.keys.GetByVaultAndUser(ctx, vaultID, actorID)
	if err != nil {
		return nil, err
	}

	return toVaultKeyInfo(key), nil
}

func (s *KeyService) ListByVault(ctx context.Context, actorID uuid.UUID, vaultID uuid.UUID) ([]VaultKeyInfo, error) {
	if _, err := s.authz.Require(ctx, vaultID, actorID, domain.PermKeyGrant); err != nil {
		return nil, err
	}

	keys, err := s.keys.ListByVaultID(ctx, vaultID)
	if err != nil {
		return nil, err
	}

	result := make([]VaultKeyInfo, 0, len(keys))
	for i := range keys {
		result = append(result, *toVaultKeyInfo(&keys[i]))
	}
	return result, nil
}

type PendingKeyMember struct {
	UserID      uuid.UUID
	Role        domain.VaultRole
	PublicKey   []byte
	DisplayName string
	Email       string
	AvatarURL   string
}

func (s *KeyService) ListPending(ctx context.Context, actorID uuid.UUID, vaultID uuid.UUID) ([]PendingKeyMember, error) {
	if _, err := s.authz.Require(ctx, vaultID, actorID, domain.PermKeyGrant); err != nil {
		return nil, err
	}
	if err := s.rejectManaged(ctx, vaultID); err != nil {
		return nil, err
	}

	members, err := s.members.ListByVaultID(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	keys, err := s.keys.ListByVaultID(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	hasKey := make(map[uuid.UUID]bool, len(keys))
	for _, k := range keys {
		hasKey[k.UserID] = true
	}

	var missing []uuid.UUID
	roles := make(map[uuid.UUID]domain.VaultRole)
	for _, m := range members {
		if !hasKey[m.UserID] {
			missing = append(missing, m.UserID)
			roles[m.UserID] = m.Role
		}
	}
	if len(missing) == 0 || s.users == nil {
		return []PendingKeyMember{}, nil
	}

	users, err := s.users.ListByIDs(ctx, missing)
	if err != nil {
		return nil, err
	}
	result := make([]PendingKeyMember, 0, len(users))
	for _, u := range users {
		if len(u.PublicKey) == 0 {
			continue
		}
		result = append(result, PendingKeyMember{
			UserID: u.ID, Role: roles[u.ID], PublicKey: u.PublicKey,
			DisplayName: u.DisplayName, Email: u.Email, AvatarURL: u.AvatarURL(),
		})
	}
	return result, nil
}

func (s *KeyService) SetPublicKey(ctx context.Context, userID uuid.UUID, publicKey []byte) error {
	if len(publicKey) != x25519PublicKeySize || s.users == nil {
		return domain.ErrInvalidInput
	}
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if len(user.PublicKey) == 0 {
		return s.users.UpdatePublicKey(ctx, userID, publicKey)
	}
	if user.KDFVersion == domain.KDFVersionArgon2 {
		if bytes.Equal(user.PublicKey, publicKey) {
			return nil
		}
		return domain.ErrAlreadyExists
	}
	return s.users.UpdatePublicKey(ctx, userID, publicKey)
}

func (s *KeyService) GetPublicKey(ctx context.Context, userID uuid.UUID) ([]byte, error) {
	if s.users == nil {
		return nil, domain.ErrNotFound
	}
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(user.PublicKey) == 0 {
		return nil, domain.ErrNotFound
	}
	return user.PublicKey, nil
}

func toVaultKeyInfo(key *domain.VaultKey) *VaultKeyInfo {
	return &VaultKeyInfo{
		VaultID:      key.VaultID,
		UserID:       key.UserID,
		EncryptedKey: key.EncryptedKey,
		CreatedAt:    key.CreatedAt,
		UpdatedAt:    key.UpdatedAt,
	}
}
