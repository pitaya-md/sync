package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/postgres/db"
)

type AgentAccessRepository struct{ store }

func NewAgentAccessRepository(pool *pgxpool.Pool) *AgentAccessRepository {
	return &AgentAccessRepository{store{pool}}
}

func toAgentAccess(row db.AgentAccess) domain.AgentAccess {
	return domain.AgentAccess{
		ID:                row.ID,
		VaultID:           row.VaultID,
		CreatedBy:         row.CreatedBy,
		Name:              row.Name,
		Mode:              domain.AgentMode(row.Mode),
		AllFolders:        row.AllFolders,
		ChangedAt:         row.ChangedAt,
		Folders:           row.Folders,
		MemoryFolder:      row.MemoryFolder,
		AuthHash:          row.AuthHash,
		PublicKey:         row.PublicKey,
		EncryptedVaultKey: row.EncryptedVaultKey,
		LastUsedAt:        row.LastUsedAt,
		CreatedAt:         row.CreatedAt,
	}
}

func (r *AgentAccessRepository) Create(ctx context.Context, access *domain.AgentAccess) error {
	return mapError(r.q(ctx).CreateAgentAccess(ctx, db.CreateAgentAccessParams{
		ID:                access.ID,
		VaultID:           access.VaultID,
		CreatedBy:         access.CreatedBy,
		Name:              access.Name,
		Mode:              string(access.Mode),
		AllFolders:        access.AllFolders,
		Folders:           access.Folders,
		MemoryFolder:      access.MemoryFolder,
		AuthHash:          access.AuthHash,
		PublicKey:         access.PublicKey,
		EncryptedVaultKey: access.EncryptedVaultKey,
		CreatedAt:         access.CreatedAt,
	}))
}

func (r *AgentAccessRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.AgentAccess, error) {
	row, err := r.q(ctx).GetAgentAccess(ctx, id)
	if err != nil {
		return nil, mapError(err)
	}
	access := toAgentAccess(row)
	return &access, nil
}

func (r *AgentAccessRepository) ListByVault(ctx context.Context, vaultID uuid.UUID) ([]domain.AgentAccess, error) {
	rows, err := r.q(ctx).ListAgentAccessesByVault(ctx, vaultID)
	if err != nil {
		return nil, mapError(err)
	}
	out := make([]domain.AgentAccess, 0, len(rows))
	for _, row := range rows {
		out = append(out, toAgentAccess(row))
	}
	return out, nil
}

func (r *AgentAccessRepository) CountByVaultUser(ctx context.Context, vaultID, userID uuid.UUID) (int, error) {
	n, err := r.q(ctx).CountAgentAccessesByVaultUser(ctx, db.CountAgentAccessesByVaultUserParams{VaultID: vaultID, CreatedBy: userID})
	return int(n), mapError(err)
}

func (r *AgentAccessRepository) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := r.q(ctx).DeleteAgentAccess(ctx, id)
	return mapError(err)
}

func (r *AgentAccessRepository) DeleteByVaultUser(ctx context.Context, vaultID, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.q(ctx).DeleteAgentAccessesByVaultUser(ctx, db.DeleteAgentAccessesByVaultUserParams{VaultID: vaultID, CreatedBy: userID})
	return ids, mapError(err)
}

func (r *AgentAccessRepository) DeleteByUser(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.q(ctx).DeleteAgentAccessesByUser(ctx, userID)
	return ids, mapError(err)
}

func (r *AgentAccessRepository) Touch(ctx context.Context, id uuid.UUID) error {
	return mapError(r.q(ctx).TouchAgentAccess(ctx, id))
}

func (r *AgentAccessRepository) GetForUpdate(ctx context.Context, id uuid.UUID) (*domain.AgentAccess, error) {
	row, err := r.q(ctx).GetAgentAccessForUpdate(ctx, id)
	if err != nil {
		return nil, mapError(err)
	}
	access := toAgentAccess(row)
	return &access, nil
}

func (r *AgentAccessRepository) Update(ctx context.Context, access *domain.AgentAccess) error {
	if err := r.q(ctx).UpdateAgentAccess(ctx, db.UpdateAgentAccessParams{
		ID: access.ID, Name: access.Name, Mode: string(access.Mode), AllFolders: access.AllFolders,
		Folders: access.Folders, MemoryFolder: access.MemoryFolder, ChangedAt: access.ChangedAt,
	}); err != nil {
		return mapError(err)
	}
	return mapError(r.q(ctx).RenameAgentDevice(ctx, db.RenameAgentDeviceParams{ID: access.ID, DeviceName: access.Name}))
}
