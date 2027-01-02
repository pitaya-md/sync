package auth

import (
	"context"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/httpx"
)

type DeviceRepository interface {
	Create(ctx context.Context, device *domain.Device) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Device, error)
	GetByToken(ctx context.Context, tokenHash string) (*domain.Device, error)
	ListByUserID(ctx context.Context, userID uuid.UUID) ([]domain.Device, error)
	UpdateLastSeen(ctx context.Context, id uuid.UUID) error
	Revoke(ctx context.Context, id uuid.UUID) error
	Update(ctx context.Context, device *domain.Device) error
}

type PasswordHasher interface {
	HashFor(kdfVersion int, password string) (string, error)
	Compare(hash string, password string) error
	NeedsRehash(hash string, kdfVersion int) bool
	DummyHash() string
}

type RefreshTokenRepository interface {
	Create(ctx context.Context, token *domain.RefreshToken) error
	GetByTokenHash(ctx context.Context, tokenHash string) (*domain.RefreshToken, error)
	RevokeByID(ctx context.Context, id uuid.UUID) error
	RevokeIfActive(ctx context.Context, id uuid.UUID) (bool, error)
	FamilyIsActive(ctx context.Context, familyID uuid.UUID) (bool, error)
	RevokeUnusedSuccessors(ctx context.Context, rotated *domain.RefreshToken) (bool, error)
	RevokeByFamilyID(ctx context.Context, familyID uuid.UUID) error
	RevokeAllByUserID(ctx context.Context, userID uuid.UUID) error
	RevokeAllByDeviceID(ctx context.Context, deviceID uuid.UUID) error
	RevokeAllByUserExceptDevice(ctx context.Context, userID uuid.UUID, deviceID uuid.UUID) error
	DeleteExpired(ctx context.Context) (int64, error)
}

type AuthCodeRepository interface {
	Create(ctx context.Context, code *domain.AuthCode, passwordHash string) error
	LockActive(ctx context.Context, codeHash string) (*domain.AuthCode, error)
	MarkUsed(ctx context.Context, id uuid.UUID) error
}

type RegistrationCodeRepository interface {
	Reserve(ctx context.Context, emailHash, codeHash string) (bool, error)
	Limit(ctx context.Context, emailHash string) (domain.RegistrationCodeLimit, error)
	Release(ctx context.Context, emailHash, codeHash string) error
	LockActive(ctx context.Context, emailHash string) (*domain.RegistrationCode, error)
	CountAttempt(ctx context.Context, emailHash string) error
	Spend(ctx context.Context, emailHash, codeHash string) error
}

type Mailer interface {
	Send(ctx context.Context, email domain.OutboxEmail) error
}

type TokenGenerator interface {
	GenerateAccessToken(userID uuid.UUID, email string, deviceID uuid.UUID) (string, error)
	ValidateAccessToken(tokenString string) (*httpx.Claims, error)
	GenerateRefreshToken() (string, error)
	HashToken(token string) string
}

type UserRepository interface {
	Create(ctx context.Context, user *domain.User) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	Count(ctx context.Context) (int64, error)
	LockRegistrations(ctx context.Context) error
	UpdatePublicKey(ctx context.Context, id uuid.UUID, publicKey []byte) error
	Edit(ctx context.Context, id uuid.UUID, change func(user *domain.User) error) (*domain.User, error)
	ListByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.User, error)
}

type TokenRevoker interface {
	RevokeDevice(ctx context.Context, deviceID uuid.UUID)
	RevokeUser(ctx context.Context, userID uuid.UUID)
}

type PageSessions interface {
	DeleteByUser(ctx context.Context, userID uuid.UUID) error
	DeleteByDevice(ctx context.Context, userID, deviceID uuid.UUID) error
}
