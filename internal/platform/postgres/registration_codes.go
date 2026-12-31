package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/postgres/db"
)

type RegistrationCodeRepository struct{ store }

func NewRegistrationCodeRepository(pool *pgxpool.Pool) *RegistrationCodeRepository {
	return &RegistrationCodeRepository{store{pool}}
}

func (r *RegistrationCodeRepository) Reserve(ctx context.Context, emailHash, codeHash string) (bool, error) {
	rows, err := r.q(ctx).ReserveRegistrationCode(ctx, db.ReserveRegistrationCodeParams{
		EmailHash:     emailHash,
		CodeHash:      codeHash,
		WaitSeconds:   domain.RegistrationCodeWait.Seconds(),
		TtlSeconds:    domain.RegistrationCodeTTL.Seconds(),
		WindowSeconds: domain.RegistrationCodeWindow.Seconds(),
		MaxSends:      domain.RegistrationCodeMaxSends,
	})
	return rows > 0, mapError(err)
}

func (r *RegistrationCodeRepository) Limit(ctx context.Context, emailHash string) (domain.RegistrationCodeLimit, error) {
	row, err := r.q(ctx).GetRegistrationCodeWait(ctx, db.GetRegistrationCodeWaitParams{
		EmailHash:     emailHash,
		WindowSeconds: domain.RegistrationCodeWindow.Seconds(),
	})
	if err != nil {
		return domain.RegistrationCodeLimit{}, mapError(err)
	}
	return domain.RegistrationCodeLimit{
		Sends:    int(row.Sends),
		NextSend: time.Duration(row.NextSendSeconds * float64(time.Second)),
		Window:   time.Duration(row.WindowSeconds * float64(time.Second)),
	}, nil
}

func (r *RegistrationCodeRepository) Release(ctx context.Context, emailHash, codeHash string) error {
	return mapError(r.q(ctx).ReleaseRegistrationCode(ctx, db.ReleaseRegistrationCodeParams{EmailHash: emailHash, CodeHash: codeHash}))
}

func (r *RegistrationCodeRepository) LockActive(ctx context.Context, emailHash string) (*domain.RegistrationCode, error) {
	row, err := r.q(ctx).LockActiveRegistrationCode(ctx, emailHash)
	if err != nil {
		return nil, mapError(err)
	}
	return &domain.RegistrationCode{CodeHash: row.CodeHash, Attempts: int(row.Attempts)}, nil
}

func (r *RegistrationCodeRepository) CountAttempt(ctx context.Context, emailHash string) error {
	return mapError(r.q(ctx).CountRegistrationCodeAttempt(ctx, emailHash))
}

func (r *RegistrationCodeRepository) Spend(ctx context.Context, emailHash, codeHash string) error {
	rows, err := r.q(ctx).SpendRegistrationCode(ctx, db.SpendRegistrationCodeParams{EmailHash: emailHash, CodeHash: codeHash})
	if err != nil {
		return mapError(err)
	}
	if rows == 0 {
		return domain.ErrEmailCodeInvalid
	}
	return nil
}

func (r *RegistrationCodeRepository) DeleteExpired(ctx context.Context) (int64, error) {
	n, err := r.q(ctx).DeleteExpiredRegistrationCodes(ctx, domain.RegistrationCodeWindow.Seconds())
	return n, mapError(err)
}
