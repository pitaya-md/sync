package deletion

import (
	"context"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type Transactor interface {
	RunInTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type AccountRepository interface {
	Lock(ctx context.Context, userID uuid.UUID) (*domain.User, error)
	HasOthers(ctx context.Context, userID uuid.UUID) (bool, error)
	Erase(ctx context.Context, user *domain.User) error
}

type UserRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
	ListByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.User, error)
}

type VaultRepository interface {
	ListSummariesForUser(ctx context.Context, userID uuid.UUID) ([]domain.VaultSummary, error)
	GetForUpdate(ctx context.Context, id uuid.UUID) (*domain.Vault, error)
	TransferOwner(ctx context.Context, vaultID, ownerID uuid.UUID) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type VaultMemberRepository interface {
	Add(ctx context.Context, member *domain.VaultMember) error
	ListByVaultID(ctx context.Context, vaultID uuid.UUID) ([]domain.VaultMember, error)
	UpdateRole(ctx context.Context, vaultID, userID uuid.UUID, role domain.VaultRole) error
	Remove(ctx context.Context, vaultID, userID uuid.UUID) error
}

type VaultKeyRepository interface {
	ListByVaultID(ctx context.Context, vaultID uuid.UUID) ([]domain.VaultKey, error)
}

type VaultAccessRepository interface {
	RemovePrincipal(ctx context.Context, vaultID uuid.UUID, principalType domain.PrincipalType, principalID uuid.UUID) error
}

type TeamRepository interface {
	ListForUser(ctx context.Context, userID uuid.UUID) ([]domain.Team, []domain.TeamRole, error)
	GetForUpdate(ctx context.Context, id uuid.UUID) (*domain.Team, error)
	ListMembers(ctx context.Context, teamID uuid.UUID) ([]domain.TeamMember, error)
	UpdateMemberRole(ctx context.Context, teamID, userID uuid.UUID, role domain.TeamRole) error
	TransferOwner(ctx context.Context, teamID, ownerID uuid.UUID) error
	RemoveMember(ctx context.Context, teamID, userID uuid.UUID) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type SnapshotRepository interface {
	ListBlobKeysByVault(ctx context.Context, vaultID uuid.UUID) ([]string, error)
}

type ShareBlobLister interface {
	ListBlobsByVault(ctx context.Context, vaultID uuid.UUID) ([]string, error)
}

type BlobQueue interface {
	EnqueueDeletion(ctx context.Context, keys ...string) error
}

type EmailOutbox interface {
	Enqueue(ctx context.Context, email *domain.OutboxEmail) error
}

type TokenRevoker interface {
	RevokeUser(ctx context.Context, userID uuid.UUID)
}

type VaultInvalidator interface {
	InvalidateVault(vaultID uuid.UUID)
}
