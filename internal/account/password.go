package account

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/secret"
)

func (s *Service) ChangePassword(ctx context.Context, input ChangePasswordInput) error {
	if len(input.NewPassword) < domain.MinPasswordLength {
		return domain.ErrInvalidInput
	}

	user, err := s.users.GetByID(ctx, input.UserID)
	if err != nil {
		return err
	}
	rewrapped := len(input.KDFSalt) > 0 || len(input.EncryptedPrivateKey) > 0
	hasIdentity := len(user.EncryptedPrivateKey) > 0
	if user.KDFVersion == domain.KDFVersionArgon2 {
		if len(input.KDFSalt) != domain.KDFSaltSize {
			return domain.ErrInvalidInput
		}
		if hasIdentity {
			if !domain.ValidWrappedKey(input.EncryptedPrivateKey) {
				return domain.ErrInvalidInput
			}
		} else if len(input.EncryptedPrivateKey) > 0 {
			return domain.ErrInvalidInput
		}
	} else if rewrapped {
		return domain.ErrInvalidInput
	}
	if err := s.checkPassword(user, input.CurrentPassword, input.ClientIP); err != nil {
		return err
	}

	hash, err := s.hasher.HashFor(user.KDFVersion, input.NewPassword)
	if err != nil {
		return err
	}
	checkedHash := user.PasswordHash

	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		user, err := s.users.Edit(ctx, input.UserID, func(user *domain.User) error {
			if user.PasswordHash != checkedHash {
				return domain.ErrInvalidCredentials
			}
			user.PasswordHash = hash
			if user.KDFVersion == domain.KDFVersionArgon2 {
				user.KDFSalt = input.KDFSalt
				if hasIdentity {
					user.EncryptedPrivateKey = input.EncryptedPrivateKey
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if err := s.refreshTokens.RevokeAllByUserExceptDevice(ctx, user.ID, input.DeviceID); err != nil {
			return err
		}
		if s.onPasswordSet != nil {
			if err := s.onPasswordSet(ctx, user.ID, input.PageSession); err != nil {
				return err
			}
		}
		s.revokeSessionsAfterCommit(ctx, user.ID, input.DeviceID)
		if err := s.tokens.DeleteByUserAndKind(ctx, user.ID, domain.UserTokenPasswordReset); err != nil {
			return err
		}
		if err := s.tokens.DeleteByUserAndKind(ctx, user.ID, domain.UserTokenPasswordResetCode); err != nil {
			return err
		}
		return s.enqueue(ctx, user.Email, domain.EmailTemplatePasswordChanged, user, nil)
	})
}

func (s *Service) VerifyPassword(ctx context.Context, userID uuid.UUID, password, clientIP string) (*domain.User, error) {
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	return user, s.checkPassword(user, password, clientIP)
}

func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	user, err := s.users.GetByEmail(ctx, domain.NormalizeEmail(email))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		return err
	}

	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		link, err := s.replaceResetLink(ctx, user.ID, "")
		if err != nil {
			return err
		}
		code, err := secret.NewCode()
		if err != nil {
			return err
		}
		normalized, _ := secret.NormalizeCode(code)
		if err := s.tokens.Create(ctx, &domain.UserToken{
			ID:        uuid.New(),
			UserID:    user.ID,
			Kind:      domain.UserTokenPasswordResetCode,
			TokenHash: secret.HashCode(s.resetCodeKey, user.ID.String(), normalized),
			ExpiresAt: time.Now().Add(passwordResetCodeTTL),
			CreatedAt: time.Now(),
		}); err != nil {
			return err
		}
		return s.enqueue(ctx, user.Email, domain.EmailTemplatePasswordReset, user, map[string]string{
			"Link": link,
			"Code": code,
		})
	})
}

func (s *Service) CreateResetLink(ctx context.Context, email string) (string, error) {
	user, err := s.users.GetByEmail(ctx, domain.NormalizeEmail(email))
	if err != nil {
		return "", err
	}
	var link string
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		link, err = s.replaceResetLink(ctx, user.ID, resetByOperator)
		return err
	})
	return link, err
}

func (s *Service) replaceResetLink(ctx context.Context, userID uuid.UUID, origin string) (string, error) {
	for _, kind := range []domain.UserTokenKind{domain.UserTokenPasswordReset, domain.UserTokenPasswordResetCode} {
		if err := s.tokens.DeleteByUserAndKind(ctx, userID, kind); err != nil {
			return "", err
		}
	}
	raw, err := s.issueToken(ctx, userID, domain.UserTokenPasswordReset, origin, passwordResetTTL)
	return s.link("/account/v1/password/reset", raw), err
}

type ResetCodeExchange struct {
	Token     string
	ExpiresIn int
}

func (s *Service) ExchangeResetCode(ctx context.Context, email, code string) (*ResetCodeExchange, error) {
	normalized, ok := secret.NormalizeCode(code)
	user, err := s.users.GetByEmail(ctx, domain.NormalizeEmail(email))
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	userID := uuid.Nil
	if user != nil {
		userID = user.ID
	}
	_ = secret.HashCode(s.resetCodeKey, userID.String(), normalized)
	if !ok || user == nil {
		return nil, domain.ErrResetCodeInvalid
	}

	var exchanged *ResetCodeExchange
	invalid := false
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		token, err := s.tokens.LockActiveByUser(ctx, user.ID, domain.UserTokenPasswordResetCode)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				invalid = true
				return nil
			}
			return err
		}
		if token.Attempts >= resetCodeAttempts || !secret.CodeMatches(s.resetCodeKey, user.ID.String(), normalized, token.TokenHash) {
			if token.Attempts < resetCodeAttempts {
				if err := s.tokens.IncrementAttempts(ctx, token.ID); err != nil {
					return err
				}
			}
			invalid = true
			return nil
		}
		if err := s.tokens.MarkUsed(ctx, token.ID); err != nil {
			return err
		}
		raw, err := s.issueToken(ctx, user.ID, domain.UserTokenPasswordReset, "", exchangedResetTTL)
		if err != nil {
			return err
		}
		exchanged = &ResetCodeExchange{Token: raw, ExpiresIn: int(exchangedResetTTL.Seconds())}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if invalid {
		return nil, domain.ErrResetCodeInvalid
	}
	return exchanged, nil
}

type ResetPreview struct {
	Email                     string
	HasIdentity               bool
	PublicKey                 []byte
	RecoveryWrappedPrivateKey []byte
}

func (s *Service) TokenUsable(ctx context.Context, kind domain.UserTokenKind, rawToken string) error {
	if rawToken == "" {
		return domain.ErrNotFound
	}
	_, err := s.tokens.Peek(ctx, kind, secret.Hash(rawToken))
	return err
}

func (s *Service) PrepareReset(ctx context.Context, rawToken string) (*ResetPreview, error) {
	if rawToken == "" {
		return nil, domain.ErrNotFound
	}
	token, err := s.tokens.Peek(ctx, domain.UserTokenPasswordReset, secret.Hash(rawToken))
	if err != nil {
		return nil, err
	}
	user, err := s.users.GetByID(ctx, token.UserID)
	if err != nil {
		return nil, err
	}
	preview := &ResetPreview{Email: user.Email, HasIdentity: len(user.PublicKey) > 0 || len(user.EncryptedPrivateKey) > 0}
	if user.KDFVersion == domain.KDFVersionArgon2 {
		preview.PublicKey = user.PublicKey
		preview.RecoveryWrappedPrivateKey = user.RecoveryWrappedPrivateKey
	}
	return preview, nil
}

func (s *Service) ResetPassword(ctx context.Context, input ResetPasswordInput) error {
	if len(input.Password) < domain.MinPasswordLength {
		return domain.ErrInvalidInput
	}
	saltOnly := input.Keys != nil && input.Keys.saltOnly()
	if input.Keys != nil && !saltOnly && !input.Keys.valid() {
		return domain.ErrInvalidInput
	}
	kdfVersion := domain.KDFVersionLegacy
	if input.Keys != nil {
		kdfVersion = domain.KDFVersionArgon2
	}
	hash, err := s.hasher.HashFor(kdfVersion, input.Password)
	if err != nil {
		return err
	}

	var userID uuid.UUID
	keyChanged := false
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		token, err := s.consume(ctx, domain.UserTokenPasswordReset, input.Token)
		if err != nil {
			return err
		}
		userID = token.UserID
		user, err := s.users.Edit(ctx, userID, func(user *domain.User) error {
			user.PasswordHash = hash
			if user.EmailVerifiedAt == nil && token.Payload != resetByOperator {
				now := time.Now()
				user.EmailVerifiedAt = &now
			}
			if saltOnly {
				if len(user.PublicKey) > 0 || len(user.EncryptedPrivateKey) > 0 {
					return domain.ErrInvalidInput
				}
				user.KDFVersion = domain.KDFVersionArgon2
				user.KDFSalt = input.Keys.KDFSalt
				return nil
			}
			if input.Keys != nil {
				keyChanged = !bytes.Equal(user.PublicKey, input.Keys.PublicKey)
				input.Keys.apply(user, keyChanged)
				return nil
			}
			keyChanged = true
			user.KDFVersion = domain.KDFVersionLegacy
			user.KDFSalt = nil
			user.PublicKey = nil
			user.EncryptedPrivateKey = nil
			user.RecoveryWrappedPrivateKey = nil
			return nil
		})
		if err != nil {
			return err
		}
		if keyChanged {
			if err := s.dropVaultKeys(ctx, user.ID); err != nil {
				return err
			}
		}
		if err := s.refreshTokens.RevokeAllByUserID(ctx, user.ID); err != nil {
			return err
		}
		if s.onPasswordSet != nil {
			if err := s.onPasswordSet(ctx, user.ID, ""); err != nil {
				return err
			}
		}
		s.revokeSessionsAfterCommit(ctx, user.ID, uuid.Nil)
		if err := s.tokens.DeleteByUserAndKind(ctx, user.ID, domain.UserTokenPasswordReset); err != nil {
			return err
		}
		if err := s.tokens.DeleteByUserAndKind(ctx, user.ID, domain.UserTokenPasswordResetCode); err != nil {
			return err
		}
		return s.enqueue(ctx, user.Email, domain.EmailTemplatePasswordChanged, user, nil)
	})
	if err != nil {
		return err
	}
	if keyChanged {
		s.publishKeyChanged(ctx, userID)
	}
	return nil
}
