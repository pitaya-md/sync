package file

import (
	"context"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type DeleteFileInput struct {
	UserID      uuid.UUID
	DeviceID    uuid.UUID
	VaultID     uuid.UUID
	FilePath    string
	BaseVersion *int
}

func (s *Service) DeleteFile(ctx context.Context, input DeleteFileInput) error {
	if input.FilePath == "" {
		return domain.ErrInvalidInput
	}
	if _, err := s.requirePath(ctx, input.VaultID, input.UserID, input.FilePath, domain.PermFileWrite); err != nil {
		return err
	}
	if err := checkAgentMutation(ctx, input.BaseVersion); err != nil {
		return err
	}

	now := time.Now()
	var syncEvent *domain.SyncEvent
	accessChanged := false

	if err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		existing, txErr := s.latest.GetForUpdate(ctx, input.VaultID, input.FilePath)
		if txErr != nil {
			return txErr
		}
		if existing.Deleted {
			return domain.ErrNotFound
		}
		if input.BaseVersion != nil && *input.BaseVersion != existing.CurrentVersion {
			return domain.ErrConflict
		}

		existing.Deleted = true
		existing.LastModifiedBy = input.UserID
		existing.LastDeviceID = input.DeviceID
		existing.UpdatedAt = now
		existing.CurrentVersion++
		if txErr = s.latest.Upsert(ctx, existing); txErr != nil {
			return txErr
		}
		if s.shares != nil {
			if txErr = s.shares.RemoveForPath(ctx, input.VaultID, input.FilePath); txErr != nil {
				return txErr
			}
		}
		if s.collabDocs != nil {
			if txErr = s.collabDocs.DeleteForPath(ctx, input.VaultID, input.FilePath); txErr != nil {
				return txErr
			}
		}
		if s.access != nil {
			if accessChanged, txErr = s.access.RemoveForPath(ctx, input.VaultID, input.FilePath); txErr != nil {
				return txErr
			}
		}

		syncEvent = &domain.SyncEvent{
			VaultID:   input.VaultID,
			EventType: domain.EventFileDeleted,
			FilePath:  input.FilePath,
			Version:   existing.CurrentVersion,
			ActorID:   input.UserID,
			DeviceID:  input.DeviceID,
			Metadata:  map[string]any{},
			CreatedAt: now,
		}
		return s.events.Create(ctx, syncEvent)
	}); err != nil {
		return err
	}
	s.publishSSE(syncEvent)
	if accessChanged {
		s.access.Changed(ctx, input.VaultID)
	}
	return nil
}

type RestoreFileInput struct {
	UserID   uuid.UUID
	DeviceID uuid.UUID
	VaultID  uuid.UUID
	FilePath string
}

func (s *Service) RestoreFile(ctx context.Context, input RestoreFileInput) error {
	if input.FilePath == "" {
		return domain.ErrInvalidInput
	}
	if _, err := s.requirePath(ctx, input.VaultID, input.UserID, input.FilePath, domain.PermFileWrite); err != nil {
		return err
	}

	now := time.Now()
	var syncEvent *domain.SyncEvent

	if err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		existing, txErr := s.latest.GetForUpdate(ctx, input.VaultID, input.FilePath)
		if txErr != nil {
			return txErr
		}
		if !existing.Deleted {
			return domain.ErrInvalidInput
		}
		content, txErr := s.snapshots.GetLatest(ctx, input.VaultID, input.FilePath)
		if txErr != nil {
			return txErr
		}
		if content.Purged() {
			return domain.ErrNotFound
		}

		existing.Deleted = false
		existing.LastModifiedBy = input.UserID
		existing.LastDeviceID = input.DeviceID
		existing.UpdatedAt = now
		existing.CurrentVersion++
		if txErr = s.latest.Upsert(ctx, existing); txErr != nil {
			return txErr
		}

		syncEvent = &domain.SyncEvent{
			VaultID:   input.VaultID,
			EventType: domain.EventFileCreated,
			FilePath:  input.FilePath,
			Version:   existing.CurrentVersion,
			ActorID:   input.UserID,
			DeviceID:  input.DeviceID,
			Metadata:  map[string]any{},
			CreatedAt: now,
		}
		return s.events.Create(ctx, syncEvent)
	}); err != nil {
		return err
	}
	s.publishSSE(syncEvent)
	return nil
}

type RenameFileInput struct {
	UserID   uuid.UUID
	DeviceID uuid.UUID
	VaultID  uuid.UUID
	OldPath  string
	NewPath  string

	BaseVersion *int
}

func (s *Service) RenameFile(ctx context.Context, input RenameFileInput) (*FileInfo, error) {
	if input.OldPath == "" || input.NewPath == "" || input.OldPath == input.NewPath {
		return nil, domain.ErrInvalidInput
	}
	if _, err := s.requirePath(ctx, input.VaultID, input.UserID, input.OldPath, domain.PermFileWrite); err != nil {
		return nil, err
	}
	if _, err := s.requirePath(ctx, input.VaultID, input.UserID, input.NewPath, domain.PermFileWrite); err != nil {
		return nil, err
	}

	if err := checkAgentMutation(ctx, input.BaseVersion); err != nil {
		return nil, err
	}

	now := time.Now()
	var result *FileInfo
	var syncEvents []*domain.SyncEvent
	accessChanged := false
	movesComments, err := s.movesAgentComments(ctx, input)
	if err != nil {
		return nil, err
	}

	if err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		syncEvents = nil
		paths := []string{input.OldPath, input.NewPath}
		if movesComments {
			paths = append(paths, commentsPath(input.OldPath), commentsPath(input.NewPath))
		}
		locked, txErr := s.lockPaths(ctx, input.VaultID, paths...)
		if txErr != nil {
			return txErr
		}
		existing, target := locked[input.OldPath], locked[input.NewPath]
		if existing == nil || existing.Deleted {
			return domain.ErrNotFound
		}
		if input.BaseVersion != nil && *input.BaseVersion != existing.CurrentVersion {
			return domain.ErrConflict
		}
		if target != nil && !target.Deleted {
			return domain.ErrAlreadyExists
		}
		if txErr = s.checkAgentRename(ctx, input, target); txErr != nil {
			return txErr
		}
		moved, changed, txErr := s.moveLocked(ctx, input, existing, target, now)
		if txErr != nil {
			return txErr
		}
		accessChanged = changed
		syncEvents = append(syncEvents, renameEvent(input, moved, now))
		if movesComments {
			comments := input
			comments.OldPath, comments.NewPath = commentsPath(input.OldPath), commentsPath(input.NewPath)
			from, to := locked[comments.OldPath], locked[comments.NewPath]
			if from != nil && !from.Deleted && (to == nil || to.Deleted) {
				movedComments, changed, txErr := s.moveLocked(ctx, comments, from, to, now)
				if txErr != nil {
					return txErr
				}
				accessChanged = accessChanged || changed
				syncEvents = append(syncEvents, renameEvent(comments, movedComments, now))
			}
		}
		for _, event := range syncEvents {
			if txErr := s.events.Create(ctx, event); txErr != nil {
				return txErr
			}
		}
		result = fileInfoFromLatest(moved)
		return nil
	}); err != nil {
		return nil, err
	}
	for _, event := range syncEvents {
		s.publishSSE(event)
	}
	if accessChanged {
		s.access.Changed(ctx, input.VaultID)
	}
	return result, nil
}

func (s *Service) moveLocked(ctx context.Context, input RenameFileInput, existing, target *domain.FileLatest, now time.Time) (*domain.FileLatest, bool, error) {
	accessChanged := false
	if target != nil {
		if err := s.purgePath(ctx, input.VaultID, input.NewPath); err != nil {
			return nil, false, err
		}
	}
	if s.shares != nil {
		if err := s.shares.RemoveForPath(ctx, input.VaultID, input.NewPath); err != nil {
			return nil, false, err
		}
		if err := s.shares.MovePath(ctx, input.VaultID, input.OldPath, input.NewPath); err != nil {
			return nil, false, err
		}
	}
	if err := s.snapshots.MovePath(ctx, input.VaultID, input.OldPath, input.NewPath); err != nil {
		return nil, false, err
	}
	if err := s.deltas.MovePath(ctx, input.VaultID, input.OldPath, input.NewPath); err != nil {
		return nil, false, err
	}
	if s.collabDocs != nil {
		if err := s.collabDocs.MovePath(ctx, input.VaultID, input.OldPath, input.NewPath); err != nil {
			return nil, false, err
		}
	}
	if s.access != nil {
		changed, err := s.access.MovePath(ctx, input.VaultID, input.OldPath, input.NewPath)
		if err != nil {
			return nil, false, err
		}
		accessChanged = changed
	}

	currentVersion := existing.CurrentVersion
	if target != nil && target.CurrentVersion > currentVersion {
		currentVersion = target.CurrentVersion
	}

	moved := *existing
	moved.FilePath = input.NewPath
	moved.CurrentVersion = currentVersion + 1
	moved.Deleted = false
	moved.LastModifiedBy = input.UserID
	moved.LastDeviceID = input.DeviceID
	moved.UpdatedAt = now
	if err := s.latest.Upsert(ctx, &moved); err != nil {
		return nil, false, err
	}

	existing.Deleted = true
	existing.LastModifiedBy = input.UserID
	existing.LastDeviceID = input.DeviceID
	existing.UpdatedAt = now
	existing.CurrentVersion++
	existing.DeltasSinceSnapshot = 0
	existing.DeltaBytesSinceSnapshot = 0
	if err := s.latest.Upsert(ctx, existing); err != nil {
		return nil, false, err
	}
	return &moved, accessChanged, nil
}

func renameEvent(input RenameFileInput, moved *domain.FileLatest, now time.Time) *domain.SyncEvent {
	return &domain.SyncEvent{
		VaultID:   input.VaultID,
		EventType: domain.EventFileRenamed,
		FilePath:  input.NewPath,
		Version:   moved.CurrentVersion,
		ActorID:   input.UserID,
		DeviceID:  input.DeviceID,
		Metadata:  map[string]any{"old_path": input.OldPath, "new_path": input.NewPath},
		CreatedAt: now,
	}
}

func (s *Service) purgePath(ctx context.Context, vaultID uuid.UUID, path string) error {
	purged, err := s.snapshots.DeleteByFilePath(ctx, vaultID, path)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(purged))
	var freed int64
	for _, snapshot := range purged {
		if !snapshot.Purged() {
			keys = append(keys, snapshot.EncryptedBlobKey)
		}
		freed += snapshot.SizeBytes
	}
	if err := s.releaseBlobs(ctx, keys); err != nil {
		return err
	}
	freedDeltas, err := s.deltas.DeleteByFilePath(ctx, vaultID, path, math.MaxInt32)
	if err != nil {
		return err
	}
	return s.addStorage(ctx, vaultID, -freed-freedDeltas)
}

func (s *Service) lockPaths(ctx context.Context, vaultID uuid.UUID, paths ...string) (map[string]*domain.FileLatest, error) {
	ordered := slices.Clone(paths)
	slices.Sort(ordered)
	locked := make(map[string]*domain.FileLatest, len(ordered))
	for _, path := range slices.Compact(ordered) {
		fl, err := s.latest.GetForUpdate(ctx, vaultID, path)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
		locked[path] = fl
	}
	return locked, nil
}
