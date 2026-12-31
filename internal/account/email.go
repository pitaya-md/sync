package account

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type RequestEmailChangeInput struct {
	UserID   uuid.UUID
	Password string
	ClientIP string
	NewEmail string
}

func (s *Service) RequestEmailChange(ctx context.Context, input RequestEmailChangeInput) (bool, error) {
	newEmail := domain.NormalizeEmail(input.NewEmail)
	if !domain.ValidEmail(newEmail) {
		return false, domain.ErrInvalidInput
	}

	user, err := s.users.GetByID(ctx, input.UserID)
	if err != nil {
		return false, err
	}
	if err := s.checkPassword(user, input.Password, input.ClientIP); err != nil {
		return false, err
	}
	if newEmail == domain.NormalizeEmail(user.Email) {
		return false, domain.ErrInvalidInput
	}
	if err := s.ensureEmailAvailable(ctx, newEmail); err != nil {
		return false, err
	}

	if !s.verification {
		checkedHash := user.PasswordHash
		return true, s.tx.RunInTx(ctx, func(ctx context.Context) error {
			var oldEmail string
			user, err := s.users.Edit(ctx, input.UserID, func(user *domain.User) error {
				if user.PasswordHash != checkedHash {
					return domain.ErrInvalidCredentials
				}
				oldEmail = user.Email
				user.Email = newEmail
				user.EmailVerifiedAt = nil
				return nil
			})
			if err != nil {
				return err
			}
			return s.enqueue(ctx, oldEmail, domain.EmailTemplateEmailChanged, user, map[string]string{
				"NewEmail": newEmail,
			})
		})
	}

	return false, s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.tokens.DeleteByUserAndKind(ctx, user.ID, domain.UserTokenEmailChange); err != nil {
			return err
		}
		raw, err := s.issueToken(ctx, user.ID, domain.UserTokenEmailChange, newEmail, emailTokenTTL)
		if err != nil {
			return err
		}
		if err := s.enqueue(ctx, newEmail, domain.EmailTemplateEmailChange, user, map[string]string{
			"NewEmail": newEmail,
			"Link":     s.link("/account/v1/email/confirm-change", raw),
		}); err != nil {
			return err
		}
		return s.enqueue(ctx, user.Email, domain.EmailTemplateEmailChanged, user, map[string]string{
			"NewEmail": newEmail,
		})
	})
}

func (s *Service) ConfirmEmailChange(ctx context.Context, rawToken string) (*domain.User, error) {
	var user *domain.User
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		token, err := s.consume(ctx, domain.UserTokenEmailChange, rawToken)
		if err != nil {
			return err
		}
		if err := s.ensureEmailAvailable(ctx, token.Payload); err != nil {
			return err
		}
		user, err = s.users.Edit(ctx, token.UserID, func(user *domain.User) error {
			now := time.Now()
			user.Email = token.Payload
			user.EmailVerifiedAt = &now
			return nil
		})
		return err
	})
	return user, err
}

func (s *Service) SendEmailVerification(ctx context.Context, userID uuid.UUID) error {
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.EmailVerifiedAt != nil {
		return nil
	}

	return s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.tokens.DeleteByUserAndKind(ctx, user.ID, domain.UserTokenEmailVerify); err != nil {
			return err
		}
		raw, err := s.issueToken(ctx, user.ID, domain.UserTokenEmailVerify, domain.NormalizeEmail(user.Email), emailTokenTTL)
		if err != nil {
			return err
		}
		return s.enqueue(ctx, user.Email, domain.EmailTemplateVerifyEmail, user, map[string]string{
			"Link": s.link("/account/v1/email/verify", raw),
		})
	})
}

func (s *Service) VerifyEmail(ctx context.Context, rawToken string) (*domain.User, error) {
	var user *domain.User
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		token, err := s.consume(ctx, domain.UserTokenEmailVerify, rawToken)
		if err != nil {
			return err
		}
		user, err = s.users.Edit(ctx, token.UserID, func(user *domain.User) error {
			if domain.NormalizeEmail(user.Email) != token.Payload {
				return domain.ErrNotFound
			}
			now := time.Now()
			user.EmailVerifiedAt = &now
			return nil
		})
		return err
	})
	return user, err
}
