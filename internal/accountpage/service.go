package accountpage

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/secret"
)

type Credentials interface {
	VerifyCredentials(ctx context.Context, email, password, clientIP string) (*domain.User, error)
}

type SessionRepository interface {
	CreateLink(ctx context.Context, link domain.AccountPageLink) error
	LockLink(ctx context.Context, codeHash string) (*domain.AccountPageLink, error)
	DeleteLink(ctx context.Context, codeHash string) error
	CreateWithPassword(ctx context.Context, session domain.NewAccountSession, passwordHash string) error
	CreateForDevice(ctx context.Context, session domain.NewAccountSession) error
	List(ctx context.Context, userID uuid.UUID) ([]domain.AccountSession, error)
	DeleteByID(ctx context.Context, userID, id uuid.UUID) error
	Get(ctx context.Context, tokenHash string) (*domain.AccountSession, error)
	Delete(ctx context.Context, tokenHash string) error
}

type UserRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
}

type Transactor interface {
	RunInTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type Deps struct {
	Credentials Credentials
	Sessions    SessionRepository
	Users       UserRepository
	Tx          Transactor
}

type Service struct {
	credentials Credentials
	sessions    SessionRepository
	users       UserRepository
	tx          Transactor
}

func NewService(d Deps) *Service {
	return &Service{credentials: d.Credentials, sessions: d.Sessions, users: d.Users, tx: d.Tx}
}

type OtherAccountError struct {
	Email string
}

func (e *OtherAccountError) Error() string {
	return "the browser is signed in to another account"
}

func (s *Service) CreateLink(ctx context.Context, userID, deviceID uuid.UUID) (string, error) {
	code, codeHash, err := secret.New()
	if err != nil {
		return "", err
	}
	if err := s.sessions.CreateLink(ctx, domain.AccountPageLink{CodeHash: codeHash, UserID: userID, DeviceID: deviceID}); err != nil {
		return "", err
	}
	return code, nil
}

type SignInInput struct {
	Email        string
	Password     string
	ClientIP     string
	Browser      string
	Remember     bool
	CurrentToken string
}

func (s *Service) SignIn(ctx context.Context, input SignInInput) (string, error) {
	user, err := s.credentials.VerifyCredentials(ctx, input.Email, input.Password, input.ClientIP)
	if err != nil {
		return "", err
	}
	return s.open(ctx, input.CurrentToken, func(ctx context.Context, tokenHash string) error {
		remembered, err := s.remembers(ctx, input.CurrentToken, user.ID)
		if err != nil {
			return err
		}
		return s.sessions.CreateWithPassword(ctx, domain.NewAccountSession{
			TokenHash: tokenHash, UserID: user.ID, Browser: input.Browser, Remembered: input.Remember || remembered,
		}, user.PasswordHash)
	})
}

type OpenLinkInput struct {
	Code           string
	Browser        string
	CurrentToken   string
	ReplaceAccount bool
}

func (s *Service) OpenLink(ctx context.Context, input OpenLinkInput) (string, error) {
	return s.open(ctx, input.CurrentToken, func(ctx context.Context, tokenHash string) error {
		link, err := s.sessions.LockLink(ctx, secret.Hash(input.Code))
		if errors.Is(err, domain.ErrNotFound) {
			return domain.ErrCodeInvalid
		}
		if err != nil {
			return err
		}
		if err := s.keepsAccount(ctx, link.UserID, input); err != nil {
			return err
		}
		if err := s.sessions.DeleteLink(ctx, link.CodeHash); err != nil {
			return err
		}
		remembered, err := s.remembers(ctx, input.CurrentToken, link.UserID)
		if err != nil {
			return err
		}
		return s.sessions.CreateForDevice(ctx, domain.NewAccountSession{
			TokenHash: tokenHash, UserID: link.UserID, DeviceID: link.DeviceID, Browser: input.Browser, Remembered: remembered,
		})
	})
}

func (s *Service) remembers(ctx context.Context, token string, userID uuid.UUID) (bool, error) {
	current, err := s.Current(ctx, token)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return current.UserID == userID && current.Remembered(), nil
}

func (s *Service) Sessions(ctx context.Context, userID uuid.UUID) ([]domain.AccountSession, error) {
	return s.sessions.List(ctx, userID)
}

func (s *Service) EndSession(ctx context.Context, userID, id uuid.UUID) error {
	return s.sessions.DeleteByID(ctx, userID, id)
}

func (s *Service) keepsAccount(ctx context.Context, userID uuid.UUID, input OpenLinkInput) error {
	if input.ReplaceAccount {
		return nil
	}
	current, err := s.Current(ctx, input.CurrentToken)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil || current.UserID == userID {
		return err
	}
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	return &OtherAccountError{Email: user.Email}
}

func (s *Service) open(ctx context.Context, currentToken string, create func(ctx context.Context, tokenHash string) error) (string, error) {
	token, tokenHash, err := secret.New()
	if err != nil {
		return "", err
	}
	if err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		if err := create(ctx, tokenHash); err != nil {
			return err
		}
		return s.SignOut(ctx, currentToken)
	}); err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) Current(ctx context.Context, token string) (*domain.AccountSession, error) {
	if token == "" {
		return nil, domain.ErrNotFound
	}
	return s.sessions.Get(ctx, secret.Hash(token))
}

func (s *Service) SignOut(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	return s.sessions.Delete(ctx, secret.Hash(token))
}
