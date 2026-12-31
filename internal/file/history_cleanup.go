package file

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

const purgeBatchFiles = 200

type HistoryUsage struct {
	domain.HistoryUsage
	AsOf time.Time
}

func (s *Service) GetHistoryUsage(ctx context.Context, userID, vaultID uuid.UUID) (*HistoryUsage, error) {
	if _, err := s.authz.Require(ctx, vaultID, userID, domain.PermHistoryPurge); err != nil {
		return nil, err
	}
	asOf := time.Now().UTC()
	usage, err := s.snapshots.HistoryUsage(ctx, vaultID, asOf)
	if err != nil {
		return nil, err
	}
	return &HistoryUsage{HistoryUsage: *usage, AsOf: asOf}, nil
}

type PurgeHistoryInput struct {
	UserID  uuid.UUID
	VaultID uuid.UUID
	Before  time.Time
}

type PurgeHistoryResult struct {
	FreedBytes int64
	HasMore    bool
}

func (s *Service) PurgeHistory(ctx context.Context, input PurgeHistoryInput) (*PurgeHistoryResult, error) {
	if input.Before.IsZero() {
		return nil, domain.ErrInvalidInput
	}
	before := input.Before
	if now := time.Now(); before.After(now) {
		before = now
	}
	if _, err := s.authz.Require(ctx, input.VaultID, input.UserID, domain.PermHistoryPurge); err != nil {
		return nil, err
	}
	var result PurgeHistoryResult
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		result = PurgeHistoryResult{}
		paths, err := s.snapshots.LockPurgeablePaths(ctx, input.VaultID, before, purgeBatchFiles+1)
		if err != nil || len(paths) == 0 {
			return err
		}
		hasMore := len(paths) > purgeBatchFiles
		paths = paths[:min(len(paths), purgeBatchFiles)]
		purged, err := s.snapshots.PurgeHistory(ctx, input.VaultID, paths, before)
		if err != nil {
			return err
		}
		if err := s.releaseBlobs(ctx, purged.BlobKeys); err != nil {
			return err
		}
		result = PurgeHistoryResult{FreedBytes: purged.FreedBytes, HasMore: hasMore}
		return s.addStorage(ctx, input.VaultID, -purged.FreedBytes)
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}
