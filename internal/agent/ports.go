package agent

import (
	"context"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type AccessRepository interface {
	Create(ctx context.Context, access *domain.AgentAccess) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.AgentAccess, error)
	ListByVault(ctx context.Context, vaultID uuid.UUID) ([]domain.AgentAccess, error)
	CountByVaultUser(ctx context.Context, vaultID, userID uuid.UUID) (int, error)
	Delete(ctx context.Context, id uuid.UUID) error
	DeleteByVaultUser(ctx context.Context, vaultID, userID uuid.UUID) ([]uuid.UUID, error)
	DeleteByUser(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	Touch(ctx context.Context, id uuid.UUID) error
	GetForUpdate(ctx context.Context, id uuid.UUID) (*domain.AgentAccess, error)
	Update(ctx context.Context, access *domain.AgentAccess) error
}

type ChangeRepository interface {
	ListChangedFiles(ctx context.Context, vaultID, deviceID uuid.UUID, after string, limit int) ([]domain.FileLatest, error)
	ListVersions(ctx context.Context, vaultID uuid.UUID, paths []string) ([]domain.FileVersion, error)
	ListRenames(ctx context.Context, vaultID uuid.UUID) ([]domain.SyncEvent, error)
	ListLifeEvents(ctx context.Context, vaultID uuid.UUID, paths []string) ([]domain.SyncEvent, error)
}

type DeviceRepository interface {
	Create(ctx context.Context, device *domain.Device) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Device, error)
	Revoke(ctx context.Context, id uuid.UUID) error
}

type MemberRepository interface {
	GetByVaultAndUser(ctx context.Context, vaultID, userID uuid.UUID) (*domain.VaultMember, error)
}

type VaultRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Vault, error)
}

type Transactor interface {
	RunInTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type TokenIssuer interface {
	GenerateAgentToken(userID, accessID uuid.UUID) (string, error)
}

type Revoker interface {
	RevokeDevice(ctx context.Context, deviceID uuid.UUID)
}
