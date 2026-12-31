package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/postgres/db"
)

type AgentChangeRepository struct{ store }

func NewAgentChangeRepository(pool *pgxpool.Pool) *AgentChangeRepository {
	return &AgentChangeRepository{store{pool}}
}

func (r *AgentChangeRepository) ListChangedFiles(ctx context.Context, vaultID, deviceID uuid.UUID, after string, limit int) ([]domain.FileLatest, error) {
	rows, err := r.q(ctx).ListAgentChangedFiles(ctx, db.ListAgentChangedFilesParams{
		VaultID: vaultID, DeviceID: deviceID, After: after, RowLimit: rowLimit(limit),
	})
	if err != nil {
		return nil, mapError(err)
	}
	return toLatestList(rows), nil
}

func (r *AgentChangeRepository) ListVersions(ctx context.Context, vaultID uuid.UUID, paths []string) ([]domain.FileVersion, error) {
	rows, err := r.q(ctx).ListFileVersions(ctx, db.ListFileVersionsParams{VaultID: vaultID, Paths: paths})
	if err != nil {
		return nil, mapError(err)
	}
	versions := make([]domain.FileVersion, len(rows))
	for i, row := range rows {
		versions[i] = domain.FileVersion{
			FilePath: row.FilePath, Version: int(row.Version), DeviceID: row.DeviceID,
			CreatedAt: row.CreatedAt, Purged: row.Purged,
		}
	}
	return versions, nil
}

func (r *AgentChangeRepository) ListRenames(ctx context.Context, vaultID uuid.UUID) ([]domain.SyncEvent, error) {
	rows, err := r.q(ctx).ListRenameEvents(ctx, vaultID)
	return toEvents(rows), mapError(err)
}

func (r *AgentChangeRepository) ListLifeEvents(ctx context.Context, vaultID uuid.UUID, paths []string) ([]domain.SyncEvent, error) {
	rows, err := r.q(ctx).ListLifeEvents(ctx, db.ListLifeEventsParams{VaultID: vaultID, Paths: paths})
	return toEvents(rows), mapError(err)
}

func toEvents(rows []db.SyncEvent) []domain.SyncEvent {
	events := make([]domain.SyncEvent, len(rows))
	for i, row := range rows {
		events[i] = toEvent(row)
	}
	return events
}
