package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/postgres/db"
)

type AuthCodeRepository struct{ store }

func NewAuthCodeRepository(pool *pgxpool.Pool) *AuthCodeRepository {
	return &AuthCodeRepository{store{pool}}
}

func (r *AuthCodeRepository) Create(ctx context.Context, code *domain.AuthCode, passwordHash string) error {
	rows, err := r.q(ctx).CreateAuthCode(ctx, db.CreateAuthCodeParams{
		ID:            code.ID,
		UserID:        code.UserID,
		PasswordHash:  passwordHash,
		CodeHash:      code.CodeHash,
		CodeChallenge: code.CodeChallenge,
		RedirectUri:   code.RedirectURI,
		TtlSeconds:    domain.AuthCodeTTL.Seconds(),
	})
	if err != nil {
		return mapError(err)
	}
	if rows == 0 {
		return domain.ErrInvalidCredentials
	}
	return nil
}

func (r *AuthCodeRepository) LockActive(ctx context.Context, codeHash string) (*domain.AuthCode, error) {
	row, err := r.q(ctx).LockActiveAuthCode(ctx, codeHash)
	if err != nil {
		return nil, mapError(err)
	}
	return &domain.AuthCode{
		ID:            row.ID,
		UserID:        row.UserID,
		CodeHash:      row.CodeHash,
		CodeChallenge: row.CodeChallenge,
		RedirectURI:   row.RedirectUri,
		ExpiresAt:     row.ExpiresAt,
		UsedAt:        row.UsedAt,
	}, nil
}

func (r *AuthCodeRepository) MarkUsed(ctx context.Context, id uuid.UUID) error {
	rows, err := r.q(ctx).MarkAuthCodeUsed(ctx, id)
	if err != nil {
		return mapError(err)
	}
	if rows == 0 {
		return domain.ErrCodeInvalid
	}
	return nil
}

func (r *AuthCodeRepository) DeleteByUser(ctx context.Context, userID uuid.UUID) error {
	return mapError(r.q(ctx).DeleteAuthCodesByUser(ctx, userID))
}

func (r *AuthCodeRepository) DeleteExpired(ctx context.Context) (int64, error) {
	n, err := r.q(ctx).DeleteExpiredAuthCodes(ctx)
	return n, mapError(err)
}
