package account

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/pitaya-md/sync/internal/platform/txhook"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/bus"
	"github.com/pitaya-md/sync/internal/platform/secret"
)

const (
	maxDisplayNameRunes  = 80
	emailTokenTTL        = 24 * time.Hour
	passwordResetTTL     = time.Hour
	passwordResetCodeTTL = 15 * time.Minute
	exchangedResetTTL    = 15 * time.Minute
	resetByOperator      = "operator"
	resetCodeAttempts    = 5
)

type Service struct {
	guard         PasswordGuard
	revoker       TokenRevoker
	users         UserRepository
	members       MembershipRepository
	vaultKeys     VaultKeyRepository
	bus           bus.Bus
	tokens        UserTokenRepository
	refreshTokens RefreshTokenRepository
	outbox        EmailOutboxRepository
	hasher        PasswordHasher
	blobs         BlobStorage
	avatars       AvatarProcessor
	tx            Transactor
	publicURL     string
	blobQueue     BlobQueue
	verification  bool
	resetCodeKey  []byte
	onPasswordSet func(ctx context.Context, userID uuid.UUID, keptPageSession string) error
}

type PasswordGuard interface {
	Guard(email, clientIP string, check func() error) error
}

type Deps struct {
	Users         UserRepository
	Members       MembershipRepository
	VaultKeys     VaultKeyRepository
	Bus           bus.Bus
	Tokens        UserTokenRepository
	RefreshTokens RefreshTokenRepository
	Outbox        EmailOutboxRepository
	Hasher        PasswordHasher
	Guard         PasswordGuard
	Blobs         BlobStorage
	Avatars       AvatarProcessor
	Tx            Transactor
	BlobQueue     BlobQueue
	PublicURL     string
	Verification  bool
	Revoker       TokenRevoker
	ResetCodeKey  []byte
	OnPasswordSet func(ctx context.Context, userID uuid.UUID, keptPageSession string) error
}

func NewService(deps Deps) *Service {
	return &Service{
		guard:         deps.Guard,
		revoker:       deps.Revoker,
		blobQueue:     deps.BlobQueue,
		verification:  deps.Verification,
		users:         deps.Users,
		members:       deps.Members,
		vaultKeys:     deps.VaultKeys,
		bus:           deps.Bus,
		tokens:        deps.Tokens,
		refreshTokens: deps.RefreshTokens,
		outbox:        deps.Outbox,
		hasher:        deps.Hasher,
		blobs:         deps.Blobs,
		avatars:       deps.Avatars,
		tx:            deps.Tx,
		publicURL:     deps.PublicURL,
		resetCodeKey:  deps.ResetCodeKey,
		onPasswordSet: deps.OnPasswordSet,
	}
}

type UpdateProfileInput struct {
	DisplayName *string
	Locale      *string
}

type ChangePasswordInput struct {
	UserID              uuid.UUID
	DeviceID            uuid.UUID
	PageSession         string
	CurrentPassword     string
	ClientIP            string
	NewPassword         string
	KDFSalt             []byte
	EncryptedPrivateKey []byte
}

type ResetPasswordInput struct {
	Token    string
	Password string
	Keys     *KeyMaterial
}

func (s *Service) ensureEmailAvailable(ctx context.Context, email string) error {
	_, err := s.users.GetByEmail(ctx, email)
	if err == nil {
		return domain.ErrAlreadyExists
	}
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	return err
}

func (s *Service) issueToken(ctx context.Context, userID uuid.UUID, kind domain.UserTokenKind, payload string, ttl time.Duration) (string, error) {
	raw, hash, err := secret.New()
	if err != nil {
		return "", err
	}
	now := time.Now()
	err = s.tokens.Create(ctx, &domain.UserToken{
		ID:        uuid.New(),
		UserID:    userID,
		Kind:      kind,
		TokenHash: hash,
		Payload:   payload,
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
	})
	return raw, err
}

func (s *Service) consume(ctx context.Context, kind domain.UserTokenKind, rawToken string) (*domain.UserToken, error) {
	if rawToken == "" {
		return nil, domain.ErrNotFound
	}
	return s.tokens.Consume(ctx, kind, secret.Hash(rawToken))
}

func (s *Service) enqueue(ctx context.Context, to string, template string, user *domain.User, data map[string]string) error {
	if s.outbox == nil {
		return nil
	}
	payload := map[string]string{"DisplayName": user.DisplayNameOrEmail()}
	for k, v := range data {
		payload[k] = v
	}
	return s.outbox.Enqueue(ctx, &domain.OutboxEmail{
		To:       to,
		Template: template,
		Locale:   user.Locale,
		Data:     payload,
	})
}

func (s *Service) link(path string, rawToken string) string {
	return s.publicURL + path + "?token=" + url.QueryEscape(rawToken)
}

func (s *Service) releaseBlob(ctx context.Context, key string) {
	if key == "" {
		return
	}
	if s.blobQueue != nil && s.blobQueue.EnqueueDeletion(ctx, key) == nil {
		return
	}
	_ = s.blobs.Delete(context.WithoutCancel(ctx), key)
}

func (s *Service) revokeSessionsAfterCommit(ctx context.Context, userID uuid.UUID, keepDevice uuid.UUID) {
	if s.revoker == nil {
		return
	}
	txhook.AfterCommit(ctx, func() { s.revoker.RevokeUserExcept(context.WithoutCancel(ctx), userID, keepDevice) })
}

func (s *Service) checkPassword(user *domain.User, password, clientIP string) error {
	check := func() error {
		err := s.hasher.Compare(user.PasswordHash, password)
		if err != nil && !errors.Is(err, domain.ErrServerBusy) {
			return domain.ErrInvalidCredentials
		}
		return err
	}
	if s.guard == nil {
		return check()
	}
	return s.guard.Guard(user.Email, clientIP, check)
}
