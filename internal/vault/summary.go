package vault

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"golang.org/x/sync/errgroup"
)

const maxScopedSummaries = 4

type Summary struct {
	domain.VaultContents
	HasMemberKeys bool
}

func (s *Service) ListWithSummary(ctx context.Context, userID uuid.UUID) ([]VaultInfo, error) {
	vaults, err := s.List(ctx, userID)
	if err != nil || len(vaults) == 0 {
		return vaults, err
	}
	ids := make([]uuid.UUID, len(vaults))
	for i := range vaults {
		ids[i] = vaults[i].ID
	}
	keyed, err := s.keys.ListVaultsWithKeys(ctx, ids)
	if err != nil {
		return nil, err
	}
	holdsKeys := make(map[uuid.UUID]bool, len(keyed))
	for _, id := range keyed {
		holdsKeys[id] = true
	}

	var open []uuid.UUID
	restricted := make(map[int]domain.Scope)
	for i := range vaults {
		vaults[i].Summary = &Summary{HasMemberKeys: vaults[i].EncryptionMode == domain.EncryptionManaged || holdsKeys[vaults[i].ID]}
		access, err := s.authz.Access(ctx, vaults[i].ID, userID, 0)
		if err != nil {
			return nil, err
		}
		if access.Scope.Unrestricted() {
			open = append(open, vaults[i].ID)
		} else {
			restricted[i] = access.Scope
		}
	}
	contents, err := s.files.Summarize(ctx, open)
	if err != nil {
		return nil, err
	}
	for i := range vaults {
		if found, ok := contents[vaults[i].ID]; ok {
			vaults[i].Summary.VaultContents = found
		}
	}

	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(maxScopedSummaries)
	for i, scope := range restricted {
		group.Go(func() error {
			files, err := s.files.List(ctx, domain.FileListQuery{VaultID: vaults[i].ID, IncludeDeleted: true, Scope: scope})
			if err != nil {
				return err
			}
			for j := range files {
				vaults[i].Summary.Add(&files[j])
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	return vaults, nil
}

type VaultSummaryResponse struct {
	NoteCount     int64   `json:"note_count"`
	FileCount     int64   `json:"file_count"`
	ContentBytes  int64   `json:"content_bytes"`
	LastChangeAt  *string `json:"last_change_at"`
	HasMemberKeys bool    `json:"has_member_keys"`
}

func toSummaryResponse(summary *Summary) *VaultSummaryResponse {
	if summary == nil {
		return nil
	}
	resp := &VaultSummaryResponse{
		NoteCount: summary.NoteCount, FileCount: summary.FileCount, ContentBytes: summary.ContentBytes, HasMemberKeys: summary.HasMemberKeys,
	}
	if summary.LastChangeAt != nil {
		at := summary.LastChangeAt.UTC().Format(time.RFC3339)
		resp.LastChangeAt = &at
	}
	return resp
}
