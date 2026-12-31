package account

import (
	"bytes"
	"context"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/bus"
)

type KeyMaterial struct {
	KDFSalt                   []byte
	PublicKey                 []byte
	EncryptedPrivateKey       []byte
	RecoveryWrappedPrivateKey []byte
}

type SetupKeysInput struct {
	UserID          uuid.UUID
	CurrentPassword string
	ClientIP        string
	Password        string
	OnlyIfMissing   bool
	Keys            KeyMaterial
}

func (s *Service) SetupKeys(ctx context.Context, input SetupKeysInput) (*domain.User, error) {
	if len(input.Password) < domain.MinPasswordLength || !input.Keys.valid() {
		return nil, domain.ErrInvalidInput
	}
	user, err := s.users.GetByID(ctx, input.UserID)
	if err != nil {
		return nil, err
	}
	if input.OnlyIfMissing && len(user.PublicKey) > 0 {
		return nil, domain.ErrKeysExist
	}
	if err := s.checkPassword(user, input.CurrentPassword, input.ClientIP); err != nil {
		return nil, err
	}
	hash, err := s.hasher.HashFor(domain.KDFVersionArgon2, input.Password)
	if err != nil {
		return nil, err
	}

	checkedHash := user.PasswordHash
	keyChanged := false
	if err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		user, err = s.users.Edit(ctx, input.UserID, func(user *domain.User) error {
			if input.OnlyIfMissing && len(user.PublicKey) > 0 {
				return domain.ErrKeysExist
			}
			if user.PasswordHash != checkedHash {
				return domain.ErrInvalidCredentials
			}
			keyChanged = !bytes.Equal(user.PublicKey, input.Keys.PublicKey)
			user.PasswordHash = hash
			input.Keys.apply(user, keyChanged)
			return nil
		})
		if err != nil {
			return err
		}
		if keyChanged {
			return s.dropVaultKeys(ctx, user.ID)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if keyChanged {
		s.publishKeyChanged(ctx, user.ID)
	}
	return user, nil
}

func (s *Service) SetRecoveryKey(ctx context.Context, userID uuid.UUID, wrapped []byte) (*domain.User, error) {
	if !domain.ValidWrappedKey(wrapped) {
		return nil, domain.ErrInvalidInput
	}
	return s.users.Edit(ctx, userID, func(user *domain.User) error {
		if user.KDFVersion != domain.KDFVersionArgon2 {
			return domain.ErrKeysNotSetUp
		}
		user.RecoveryWrappedPrivateKey = wrapped
		return nil
	})
}

type ReplaceRecoveryKeyInput struct {
	UserID          uuid.UUID
	CurrentPassword string
	ClientIP        string
	Wrapped         []byte
}

func (s *Service) ReplaceRecoveryKey(ctx context.Context, input ReplaceRecoveryKeyInput) (*domain.User, error) {
	if !domain.ValidWrappedKey(input.Wrapped) {
		return nil, domain.ErrInvalidInput
	}
	user, err := s.users.GetByID(ctx, input.UserID)
	if err != nil {
		return nil, err
	}
	if len(user.EncryptedPrivateKey) == 0 {
		return nil, domain.ErrKeysNotSetUp
	}
	if err := s.checkPassword(user, input.CurrentPassword, input.ClientIP); err != nil {
		return nil, err
	}
	checkedHash := user.PasswordHash
	return s.users.Edit(ctx, input.UserID, func(user *domain.User) error {
		if user.PasswordHash != checkedHash {
			return domain.ErrInvalidCredentials
		}
		user.RecoveryWrappedPrivateKey = input.Wrapped
		return nil
	})
}

func (s *Service) dropVaultKeys(ctx context.Context, userID uuid.UUID) error {
	if s.vaultKeys == nil {
		return nil
	}
	return s.vaultKeys.DeleteForUser(ctx, userID)
}

func (s *Service) publishKeyChanged(ctx context.Context, userID uuid.UUID) {
	if s.members == nil || s.bus == nil {
		return
	}
	memberships, err := s.members.ListByUserID(ctx, userID)
	if err != nil {
		return
	}
	for _, m := range memberships {
		bus.PublishVaultEvent(ctx, s.bus, m.VaultID, bus.VaultEventMemberKeyChanged, map[string]any{
			"user_id": userID.String(),
		})
	}
}

func (k *KeyMaterial) valid() bool {
	return len(k.KDFSalt) == domain.KDFSaltSize && len(k.PublicKey) == domain.X25519KeySize &&
		domain.ValidWrappedKey(k.EncryptedPrivateKey) &&
		(len(k.RecoveryWrappedPrivateKey) == 0 || domain.ValidWrappedKey(k.RecoveryWrappedPrivateKey))
}

func (k *KeyMaterial) saltOnly() bool {
	return len(k.KDFSalt) == domain.KDFSaltSize && len(k.PublicKey) == 0 &&
		len(k.EncryptedPrivateKey) == 0 && len(k.RecoveryWrappedPrivateKey) == 0
}

func (k *KeyMaterial) apply(user *domain.User, keyChanged bool) {
	user.KDFVersion = domain.KDFVersionArgon2
	user.KDFSalt = k.KDFSalt
	user.PublicKey = k.PublicKey
	user.EncryptedPrivateKey = k.EncryptedPrivateKey
	if len(k.RecoveryWrappedPrivateKey) > 0 {
		user.RecoveryWrappedPrivateKey = k.RecoveryWrappedPrivateKey
	} else if keyChanged {
		user.RecoveryWrappedPrivateKey = nil
	}
}
