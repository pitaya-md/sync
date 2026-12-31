package file

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

const vaultStateHashPrefix = "pitaya-vault-state-v1\n"

type VaultState struct {
	VaultID       uuid.UUID
	LatestEventID int64
	FileCount     int
	StateHash     string
}

func (s *Service) VaultState(ctx context.Context, userID, vaultID uuid.UUID) (*VaultState, error) {
	access, err := s.fileAccess(ctx, vaultID, userID, domain.PermFileRead)
	if err != nil {
		return nil, err
	}

	latestEventID, err := s.events.LatestID(ctx, vaultID)
	if err != nil {
		return nil, err
	}

	files, err := s.latest.List(ctx, domain.FileListQuery{
		VaultID:        vaultID,
		IncludeDeleted: true,
		Scope:          access.Scope,
	})
	if err != nil {
		return nil, err
	}

	return &VaultState{
		VaultID:       vaultID,
		LatestEventID: latestEventID,
		FileCount:     len(files),
		StateHash:     HashVaultState(files),
	}, nil
}

func HashVaultState(files []domain.FileLatest) string {
	ordered := make([]domain.FileLatest, len(files))
	copy(ordered, files)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].FilePath < ordered[j].FilePath })

	sum := sha256.New()
	_, _ = sum.Write([]byte(vaultStateHashPrefix))
	for _, file := range ordered {
		deleted := "0"
		if file.Deleted {
			deleted = "1"
		}
		_, _ = sum.Write([]byte(file.FilePath))
		_, _ = sum.Write([]byte{0})
		_, _ = sum.Write([]byte(strconv.Itoa(file.CurrentVersion)))
		_, _ = sum.Write([]byte{0})
		_, _ = sum.Write([]byte(file.Checksum))
		_, _ = sum.Write([]byte{0})
		_, _ = sum.Write([]byte(deleted))
		_, _ = sum.Write([]byte{'\n'})
	}
	return hex.EncodeToString(sum.Sum(nil))
}
