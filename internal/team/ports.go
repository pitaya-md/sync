package team

import (
	"context"
	"io"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type Transactor interface {
	RunInTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type Repository interface {
	Create(ctx context.Context, team *domain.Team) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Team, error)
	Update(ctx context.Context, team *domain.Team) error
	Delete(ctx context.Context, id uuid.UUID) error
	ListForUser(ctx context.Context, userID uuid.UUID) ([]domain.Team, []domain.TeamRole, error)
	AddMember(ctx context.Context, member *domain.TeamMember) error
	GetMember(ctx context.Context, teamID, userID uuid.UUID) (*domain.TeamMember, error)
	ListMembers(ctx context.Context, teamID uuid.UUID) ([]domain.TeamMember, error)
	UpdateMemberRole(ctx context.Context, teamID, userID uuid.UUID, role domain.TeamRole) error
	RemoveMember(ctx context.Context, teamID, userID uuid.UUID) error
	CreateInvite(ctx context.Context, invite *domain.TeamInvite) error
	GetInvite(ctx context.Context, id uuid.UUID) (*domain.TeamInvite, error)
	GetInviteByTokenHash(ctx context.Context, tokenHash string) (*domain.TeamInvite, error)
	ListInviteVaults(ctx context.Context, inviteIDs []uuid.UUID) (map[uuid.UUID][]domain.TeamInviteVault, error)
	RotateInviteToken(ctx context.Context, id uuid.UUID, tokenHash string) error
	ListPendingInvites(ctx context.Context, teamID uuid.UUID) ([]domain.TeamInvite, error)
	ListPendingInvitesForEmail(ctx context.Context, email string) ([]domain.TeamInviteDetails, error)
	PendingInviteExists(ctx context.Context, teamID uuid.UUID, email string) (bool, error)
	AcceptInvite(ctx context.Context, id uuid.UUID) error
	DeleteInvite(ctx context.Context, id uuid.UUID) error
	UpdateImage(ctx context.Context, teamID uuid.UUID, imageKey string, imageBytes int64) error
	SumOwnedImageBytes(ctx context.Context, ownerID uuid.UUID) (int64, error)
}

type UserRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	ListByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.User, error)
}

type VaultRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Vault, error)
	ListByTeam(ctx context.Context, teamID uuid.UUID) ([]domain.Vault, error)
	ListTeamMembers(ctx context.Context, teamID uuid.UUID) ([]domain.VaultMemberAccess, error)
	TransferOwner(ctx context.Context, vaultID, ownerID uuid.UUID) error
	SumOwnedStorage(ctx context.Context, ownerID uuid.UUID) (int64, error)
}

type ImageProcessor interface {
	Process(reader io.Reader) ([]byte, error)
}

type BlobStorage interface {
	Upload(ctx context.Context, key string, reader io.Reader, size int64, contentType string) (int64, error)
	Download(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

type BlobQueue interface {
	EnqueueDeletion(ctx context.Context, keys ...string) error
}

type VaultMemberRepository interface {
	Add(ctx context.Context, member *domain.VaultMember) error
	GetByVaultAndUser(ctx context.Context, vaultID, userID uuid.UUID) (*domain.VaultMember, error)
	ListByVaultID(ctx context.Context, vaultID uuid.UUID) ([]domain.VaultMember, error)
	UpdateRole(ctx context.Context, vaultID, userID uuid.UUID, role domain.VaultRole) error
	Remove(ctx context.Context, vaultID, userID uuid.UUID) error
}

type VaultKeyRepository interface {
	Delete(ctx context.Context, vaultID, userID uuid.UUID) error
}

type AccessRepository interface {
	RemovePrincipal(ctx context.Context, vaultID uuid.UUID, principalType domain.PrincipalType, principalID uuid.UUID) error
}

type EmailOutboxRepository interface {
	Enqueue(ctx context.Context, email *domain.OutboxEmail) error
}
