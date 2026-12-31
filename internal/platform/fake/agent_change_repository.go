package fake

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type AgentChangeRepository struct {
	latest    *FileLatestRepository
	snapshots *FileSnapshotRepository
	events    *SyncEventRepository
}

func NewAgentChangeRepository(latest *FileLatestRepository, snapshots *FileSnapshotRepository, events *SyncEventRepository) *AgentChangeRepository {
	return &AgentChangeRepository{latest: latest, snapshots: snapshots, events: events}
}

func (r *AgentChangeRepository) ListChangedFiles(ctx context.Context, vaultID, deviceID uuid.UUID, after string, limit int) ([]domain.FileLatest, error) {
	files, err := r.latest.ListByVaultID(ctx, vaultID, 0)
	if err != nil {
		return nil, err
	}
	moved := make(map[string]bool)
	for _, event := range r.eventsOf(vaultID) {
		if event.EventType == domain.EventFileRenamed && event.DeviceID == deviceID {
			moved[event.FilePath] = true
		}
	}
	var out []domain.FileLatest
	for _, file := range files {
		versions, err := r.ListVersions(ctx, vaultID, []string{file.FilePath})
		if err != nil {
			return nil, err
		}
		wrote := slices.ContainsFunc(versions, func(version domain.FileVersion) bool { return version.DeviceID == deviceID })
		deleted := file.Deleted && file.LastDeviceID == deviceID
		hidden := strings.HasPrefix(file.FilePath, ".") || strings.Contains(file.FilePath, "/.")
		if !hidden && file.FilePath > after && len(versions) > 0 && (wrote || deleted || moved[file.FilePath]) {
			out = append(out, file)
		}
	}
	slices.SortFunc(out, func(a, b domain.FileLatest) int { return strings.Compare(a.FilePath, b.FilePath) })
	return out[:min(len(out), limit)], nil
}

func (r *AgentChangeRepository) ListVersions(_ context.Context, vaultID uuid.UUID, paths []string) ([]domain.FileVersion, error) {
	r.snapshots.mu.RLock()
	defer r.snapshots.mu.RUnlock()
	var out []domain.FileVersion
	for _, snapshot := range r.snapshots.snapshots {
		if snapshot.VaultID == vaultID && slices.Contains(paths, snapshot.FilePath) {
			out = append(out, domain.FileVersion{
				FilePath: snapshot.FilePath, Version: snapshot.Version, DeviceID: snapshot.DeviceID,
				CreatedAt: snapshot.CreatedAt, Purged: snapshot.Purged(),
			})
		}
	}
	slices.SortFunc(out, func(a, b domain.FileVersion) int { return a.Version - b.Version })
	return out, nil
}

func (r *AgentChangeRepository) ListRenames(_ context.Context, vaultID uuid.UUID) ([]domain.SyncEvent, error) {
	return slices.DeleteFunc(r.eventsOf(vaultID), func(event domain.SyncEvent) bool {
		return event.EventType != domain.EventFileRenamed
	}), nil
}

func (r *AgentChangeRepository) ListLifeEvents(_ context.Context, vaultID uuid.UUID, paths []string) ([]domain.SyncEvent, error) {
	return slices.DeleteFunc(r.eventsOf(vaultID), func(event domain.SyncEvent) bool {
		isLife := event.EventType == domain.EventFileCreated || event.EventType == domain.EventFileDeleted
		return !isLife || !slices.Contains(paths, event.FilePath)
	}), nil
}

func (r *AgentChangeRepository) eventsOf(vaultID uuid.UUID) []domain.SyncEvent {
	r.events.mu.RLock()
	defer r.events.mu.RUnlock()
	return slices.DeleteFunc(slices.Clone(r.events.events), func(event domain.SyncEvent) bool {
		return event.VaultID != vaultID
	})
}
