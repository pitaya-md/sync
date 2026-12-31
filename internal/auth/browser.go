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
	if !input.Request.Valid() {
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
	err := s.runInTx(ctx, func(ctx context.Context) error {
		output = nil
		code, err := s.authCodes.LockActive(ctx, secret.Hash(input.Code))
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrCodeInvalid
		}
		if err != nil {
			return err
		}
		if !code.Accepts(input.CodeVerifier, input.RedirectURI) {
			return s.authCodes.MarkUsed(ctx, code.ID)
		}
		user, err := s.users.GetByID(ctx, code.UserID)
		if err != nil {
			return err
		}
		session, err := s.openSession(ctx, user, input.Device)
		if err != nil {
			return err
		}
		if err := s.authCodes.MarkUsed(ctx, code.ID); err != nil {
			return err
		}
		output = session
		return nil
	})
	if err != nil {
		return nil, err
	}
	if output == nil {
		return nil, domain.ErrCodeInvalid
	}
	return output, nil
}
