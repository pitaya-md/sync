package auth

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/secret"
)

type AuthorizeInput struct {
	Email    string
	Password string
	ClientIP string
	Request  domain.SignInRequest
}

type AuthorizeOutput struct {
	Code        string
	RedirectURL string
}

func (s *Service) Authorize(ctx context.Context, input AuthorizeInput) (*AuthorizeOutput, error) {
	if !input.Request.Valid(s.identityRedirects) {
		return nil, domain.ErrInvalidInput
	}
	user, err := s.VerifyCredentials(ctx, input.Email, input.Password, input.ClientIP)
	if err != nil {
		return nil, err
	}
	code, codeHash, err := secret.New()
	if err != nil {
		return nil, err
	}
	if err := s.authCodes.Create(ctx, &domain.AuthCode{
		ID:            uuid.New(),
		UserID:        user.ID,
		CodeHash:      codeHash,
		CodeChallenge: input.Request.CodeChallenge,
		RedirectURI:   input.Request.RedirectURI,
	}, user.PasswordHash); err != nil {
		return nil, err
	}
	return &AuthorizeOutput{Code: code, RedirectURL: input.Request.RedirectWith(code)}, nil
}

type ExchangeInput struct {
	Code         string
	CodeVerifier string
	RedirectURI  string
	Device       DeviceInput
}

func (s *Service) Exchange(ctx context.Context, input ExchangeInput) (*LoginOutput, error) {
	if input.Code == "" || !domain.ValidCodeVerifier(input.CodeVerifier) || !domain.ValidSignInRedirect(input.RedirectURI) {
		return nil, domain.ErrInvalidInput
	}
	var output *LoginOutput
	err := s.spendCode(ctx, input.Code, input.CodeVerifier, input.RedirectURI, func(ctx context.Context, user *domain.User) error {
		session, err := s.openSession(ctx, user, input.Device)
		output = session
		return err
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

type IdentifyInput struct {
	Code         string
	CodeVerifier string
	RedirectURI  string
}

func (s *Service) Identify(ctx context.Context, input IdentifyInput) (*domain.User, error) {
	if len(s.identityRedirects) == 0 {
		return nil, domain.ErrFeatureDisabled
	}
	if input.Code == "" || !domain.ValidCodeVerifier(input.CodeVerifier) || !s.identityRedirects.Allows(input.RedirectURI) {
		return nil, domain.ErrInvalidInput
	}
	var identified *domain.User
	err := s.spendCode(ctx, input.Code, input.CodeVerifier, input.RedirectURI, func(_ context.Context, user *domain.User) error {
		identified = user
		return nil
	})
	if err != nil {
		return nil, err
	}
	return identified, nil
}

func (s *Service) spendCode(ctx context.Context, value, verifier, redirectURI string, use func(ctx context.Context, user *domain.User) error) error {
	accepted := false
	err := s.runInTx(ctx, func(ctx context.Context) error {
		accepted = false
		code, err := s.authCodes.LockActive(ctx, secret.Hash(value))
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrCodeInvalid
		}
		if err != nil {
			return err
		}
		if !code.Accepts(verifier, redirectURI) {
			return s.authCodes.MarkUsed(ctx, code.ID)
		}
		user, err := s.users.GetByID(ctx, code.UserID)
		if err != nil {
			return err
		}
		if err := use(ctx, user); err != nil {
			return err
		}
		accepted = true
		return s.authCodes.MarkUsed(ctx, code.ID)
	})
	if err != nil {
		return err
	}
	if !accepted {
		return domain.ErrCodeInvalid
	}
	return nil
}
