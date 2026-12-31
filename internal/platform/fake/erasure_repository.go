package fake

import (
	"context"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type ErasureRepository struct {
	users    *UserRepository
	sessions *AccountSessionRepository
	tokens   *RefreshTokenRepository
	profiles *ProfileRepository
	keys     *VaultKeyRepository
}

func NewErasureRepository(users *UserRepository, sessions *AccountSessionRepository, tokens *RefreshTokenRepository, profiles *ProfileRepository, keys *VaultKeyRepository) *ErasureRepository {
	return &ErasureRepository{users: users, sessions: sessions, tokens: tokens, profiles: profiles, keys: keys}
}

func (r *ErasureRepository) Lock(ctx context.Context, userID uuid.UUID) (*domain.User, error) {
	return r.users.GetByID(ctx, userID)
}

func (r *ErasureRepository) HasOthers(ctx context.Context, _ uuid.UUID) (bool, error) {
	count, err := r.users.Count(ctx)
	return count > 1, err
}

func (r *ErasureRepository) Erase(ctx context.Context, user *domain.User) error {
	if err := r.sessions.DeleteByUser(ctx, user.ID); err != nil {
		return err
	}
	if err := r.tokens.RevokeAllByUserID(ctx, user.ID); err != nil {
		return err
	}
	if err := r.profiles.Disconnect(ctx, user.ID); err != nil {
		return err
	}
	if err := r.keys.DeleteForUser(ctx, user.ID); err != nil {
		return err
	}
	r.users.mu.Lock()
	defer r.users.mu.Unlock()
	delete(r.users.byEmail, user.Email)
	delete(r.users.users, user.ID)
	return nil
}
