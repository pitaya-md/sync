package file

import (
	"context"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

func (s *Service) checkQuota(ctx context.Context, vaultID uuid.UUID, incoming int64) error {
	if s.vaults == nil {
		return nil
	}
	if s.ownerStorageLimit == nil && !s.enforceQuota {
		return nil
	}
	vault, err := s.vaults.GetByID(ctx, vaultID)
	if err != nil {
		return err
	}
	incoming = max(incoming, 0)
	if s.enforceQuota && vault.StorageQuotaBytes != nil && vault.StorageUsedBytes+incoming > *vault.StorageQuotaBytes {
		return domain.ErrQuotaExceeded
	}
	if s.ownerStorageLimit == nil {
		return nil
	}
	limit, err := s.ownerStorageLimit(ctx, vault.OwnerID)
	if err != nil {
		return err
	}
	if limit <= 0 {
		return nil
	}
	used, err := s.vaults.SumOwnedStorage(ctx, vault.OwnerID)
	if err != nil {
		return err
	}
	if used+incoming > limit {
		return domain.ErrQuotaExceeded
	}
	return nil
}

func (s *Service) addStorage(ctx context.Context, vaultID uuid.UUID, delta int64) error {
	if s.vaults == nil || delta == 0 {
		return nil
	}
	if delta < 0 || (s.ownerStorageLimit == nil && !s.enforceQuota) {
		return s.vaults.AddStorage(ctx, vaultID, delta)
	}
	vault, err := s.vaults.GetByID(ctx, vaultID)
	if err != nil {
		return err
	}
	var ownerLimit int64
	if s.ownerStorageLimit != nil {
		ownerLimit, err = s.ownerStorageLimit(ctx, vault.OwnerID)
		if err != nil {
			return err
		}
	}
	return s.vaults.AddStorageWithinLimits(ctx, vaultID, delta, ownerLimit, s.enforceQuota)
}

func (s *Service) resolveUpload(ctx context.Context, key string) error {
	if s.blobQueue == nil {
		return nil
	}
	return s.blobQueue.ResolvePending(ctx, key)
}

func (s *Service) discardUpload(ctx context.Context, key string) {
	ctx = context.WithoutCancel(ctx)
	if err := s.blobs.Delete(ctx, key); err != nil {
		return
	}
	if s.blobQueue != nil {
		_ = s.blobQueue.ResolvePending(ctx, key)
	}
}

func (s *Service) releaseBlobs(ctx context.Context, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	if s.blobQueue != nil {
		return s.blobQueue.EnqueueDeletion(ctx, keys...)
	}
	cleanup := context.WithoutCancel(ctx)
	for _, key := range keys {
		_ = s.blobs.Delete(cleanup, key)
	}
	return nil
}

func (s *Service) pruneOldSnapshots(ctx context.Context, vaultID uuid.UUID, filePath string) (int64, error) {
	if s.maxSnapshotsPerFile <= 0 {
		return 0, nil
	}

	deleted, err := s.snapshots.DeleteOlderVersions(ctx, vaultID, filePath, s.maxSnapshotsPerFile)
	if err != nil {
		return 0, err
	}

	keys := make([]string, 0, len(deleted))
	var freed int64
	for _, s := range deleted {
		if !s.Purged() {
			keys = append(keys, s.EncryptedBlobKey)
		}
		freed += s.SizeBytes
	}
	return freed, s.releaseBlobs(ctx, keys)
}
