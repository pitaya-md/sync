package fake

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type AuthCodeRepository struct {
	mu    sync.Mutex
	users *UserRepository
	codes map[string]*domain.AuthCode
}

func NewAuthCodeRepository(users *UserRepository) *AuthCodeRepository {
	return &AuthCodeRepository{users: users, codes: make(map[string]*domain.AuthCode)}
}

func (r *AuthCodeRepository) Create(ctx context.Context, code *domain.AuthCode, passwordHash string) error {
	user, err := r.users.GetByID(ctx, code.UserID)
	if err != nil || user.PasswordHash != passwordHash {
		return domain.ErrInvalidCredentials
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	stored := *code
	stored.ExpiresAt = time.Now().Add(domain.AuthCodeTTL)
	r.codes[code.CodeHash] = &stored
	return nil
}

func (r *AuthCodeRepository) LockActive(_ context.Context, codeHash string) (*domain.AuthCode, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	code, ok := r.codes[codeHash]
	if !ok || code.UsedAt != nil || !time.Now().Before(code.ExpiresAt) {
		return nil, domain.ErrNotFound
	}
	found := *code
	return &found, nil
}

func (r *AuthCodeRepository) MarkUsed(_ context.Context, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, code := range r.codes {
		if code.ID == id && code.UsedAt == nil {
			now := time.Now()
			code.UsedAt = &now
			return nil
		}
	}
	return domain.ErrCodeInvalid
}

func (r *AuthCodeRepository) DeleteByUser(_ context.Context, userID uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for hash, code := range r.codes {
		if code.UserID == userID {
			delete(r.codes, hash)
		}
	}
	return nil
}

func (r *AuthCodeRepository) DeleteExpired(_ context.Context) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var deleted int64
	for hash, code := range r.codes {
		if code.ExpiresAt.Before(time.Now()) {
			delete(r.codes, hash)
			deleted++
		}
	}
	return deleted, nil
}
