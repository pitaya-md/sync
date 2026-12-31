package auth

import (
	"context"
	"errors"
	"time"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/secret"
	"github.com/pitaya-md/sync/internal/platform/telemetry"
	"github.com/rs/zerolog/log"
)

const registrationMailTimeout = 20 * time.Second

type RegistrationCodes struct {
	Required  bool
	Codes     RegistrationCodeRepository
	Mailer    Mailer
	Key       []byte
	PublicURL string
}

func (c RegistrationCodes) emailHash(email string) string {
	return secret.HashCode(c.Key, "email", email)
}

func (s *Service) SendRegistrationCode(ctx context.Context, email, locale string) error {
	email = domain.NormalizeEmail(email)
	if !domain.ValidEmail(email) {
		return domain.ErrInvalidInput
	}
	if !s.registration.Required {
		return domain.ErrFeatureDisabled
	}
	if err := s.checkRegistrationOpen(ctx); err != nil {
		return err
	}
	_, err := s.users.GetByEmail(ctx, email)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	exists := err == nil

	code, err := secret.NewCode()
	if err != nil {
		return err
	}
	normalized, _ := secret.NormalizeCode(code)
	emailHash, codeHash := s.registration.emailHash(email), secret.HashCode(s.registration.Key, email, normalized)
	reserved, err := s.registration.Codes.Reserve(ctx, emailHash, codeHash)
	if err != nil {
		return err
	}
	if !reserved {
		return s.registrationCodeLimit(ctx, emailHash)
	}

	message := domain.OutboxEmail{
		To: email, Template: domain.EmailTemplateRegistrationCode, Locale: domain.SupportedLocale(locale),
		Data: map[string]string{"Code": code},
	}
	if exists {
		message.Template = domain.EmailTemplateAccountExists
		message.Data = map[string]string{"Link": s.registration.PublicURL + "/account"}
	}
	sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), registrationMailTimeout)
	defer cancel()
	if err := s.registration.Mailer.Send(sendCtx, message); err != nil {
		telemetry.AttachTrace(ctx, log.Warn()).Err(err).Msg("registration code: email not sent")
		if err := s.registration.Codes.Release(context.WithoutCancel(ctx), emailHash, codeHash); err != nil {
			return err
		}
		return domain.ErrEmailNotSent
	}
	return nil
}

func (s *Service) registrationCodeLimit(ctx context.Context, emailHash string) error {
	limit, err := s.registration.Codes.Limit(ctx, emailHash)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	if limit.SendsSpent() {
		return &RetryError{Err: domain.ErrTooManyAttempts, RetryAfter: limit.Window}
	}
	return &RetryError{Err: domain.ErrCodeRecentlySent, RetryAfter: max(limit.NextSend, time.Second)}
}

func (s *Service) checkRegistrationCode(ctx context.Context, email, typed string) (string, error) {
	if typed == "" {
		return "", domain.ErrEmailCodeRequired
	}
	normalized, ok := secret.NormalizeCode(typed)
	if !ok {
		return "", domain.ErrEmailCodeInvalid
	}
	emailHash := s.registration.emailHash(email)
	accepted := ""
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		stored, err := s.registration.Codes.LockActive(ctx, emailHash)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if stored.Attempts >= domain.RegistrationCodeMaxAttempts {
			return nil
		}
		if secret.CodeMatches(s.registration.Key, email, normalized, stored.CodeHash) {
			accepted = stored.CodeHash
			return nil
		}
		return s.registration.Codes.CountAttempt(ctx, emailHash)
	})
	if err != nil {
		return "", err
	}
	if accepted == "" {
		return "", domain.ErrEmailCodeInvalid
	}
	return accepted, nil
}
