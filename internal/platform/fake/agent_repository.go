package fake

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type AgentAccessRepository struct {
	mu       sync.Mutex
	accesses map[uuid.UUID]*domain.AgentAccess
}

func NewAgentAccessRepository() *AgentAccessRepository {
	return &AgentAccessRepository{accesses: make(map[uuid.UUID]*domain.AgentAccess)}
}

func (r *AgentAccessRepository) Create(_ context.Context, access *domain.AgentAccess) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.accesses[access.ID]; exists {
		return domain.ErrAlreadyExists
	}
	stored := cloneAgentAccess(access)
	r.accesses[access.ID] = stored
	return nil
}

func (r *AgentAccessRepository) GetByID(_ context.Context, id uuid.UUID) (*domain.AgentAccess, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	access, ok := r.accesses[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return cloneAgentAccess(access), nil
}

func (r *AgentAccessRepository) ListByVault(_ context.Context, vaultID uuid.UUID) ([]domain.AgentAccess, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.AgentAccess
	for _, access := range r.accesses {
		if access.VaultID == vaultID {
			out = append(out, *cloneAgentAccess(access))
		}
	}
	return out, nil
}

func (r *AgentAccessRepository) CountByVaultUser(_ context.Context, vaultID, userID uuid.UUID) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, access := range r.accesses {
		if access.VaultID == vaultID && access.CreatedBy == userID {
			n++
		}
	}
	return n, nil
}

func (r *AgentAccessRepository) Delete(_ context.Context, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.accesses, id)
	return nil
}

func (r *AgentAccessRepository) DeleteByVaultUser(_ context.Context, vaultID, userID uuid.UUID) ([]uuid.UUID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []uuid.UUID
	for id, access := range r.accesses {
		if access.VaultID == vaultID && access.CreatedBy == userID {
			ids = append(ids, id)
			delete(r.accesses, id)
		}
	}
	return ids, nil
}

func (r *AgentAccessRepository) DeleteByUser(_ context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []uuid.UUID
	for id, access := range r.accesses {
		if access.CreatedBy == userID {
			ids = append(ids, id)
			delete(r.accesses, id)
		}
	}
	return ids, nil
}

func (r *AgentAccessRepository) Touch(_ context.Context, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	access, ok := r.accesses[id]
	if !ok {
		return domain.ErrNotFound
	}
	now := time.Now()
	if access.LastUsedAt != nil && now.Sub(*access.LastUsedAt) < time.Minute {
		return nil
	}
	access.LastUsedAt = &now
	return nil
}

func (r *AgentAccessRepository) GetForUpdate(ctx context.Context, id uuid.UUID) (*domain.AgentAccess, error) {
	return r.GetByID(ctx, id)
}

func (r *AgentAccessRepository) Update(_ context.Context, access *domain.AgentAccess) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.accesses[access.ID]; !ok {
		return domain.ErrNotFound
	}
	r.accesses[access.ID] = cloneAgentAccess(access)
	return nil
}

func cloneAgentAccess(access *domain.AgentAccess) *domain.AgentAccess {
	stored := *access
	stored.Folders = append([]string(nil), access.Folders...)
	stored.AuthHash = append([]byte(nil), access.AuthHash...)
	stored.PublicKey = append([]byte(nil), access.PublicKey...)
	stored.EncryptedVaultKey = append([]byte(nil), access.EncryptedVaultKey...)
	if access.LastUsedAt != nil {
		at := *access.LastUsedAt
		stored.LastUsedAt = &at
	}
	return &stored
}
