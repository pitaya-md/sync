package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/postgres/db"
)

type AccountSessionRepository struct{ store }

func NewAccountSessionRepository(pool *pgxpool.Pool) *AccountSessionRepository {
	return &AccountSessionRepository{store{pool}}
}

func (r *AccountSessionRepository) CreateLink(ctx context.Context, link domain.AccountPageLink) error {
	rows, err := r.q(ctx).CreateAccountPageLink(ctx, db.CreateAccountPageLinkParams{
		CodeHash:   link.CodeHash,
		UserID:     link.UserID,
		DeviceID:   link.DeviceID,
		TtlSeconds: domain.AccountPageLinkTTL.Seconds(),
	})
	if err != nil {
		return mapError(err)
	}
	if rows == 0 {
		return domain.ErrTokenRevoked
	}
	return nil
}

func (r *AccountSessionRepository) LockLink(ctx context.Context, codeHash string) (*domain.AccountPageLink, error) {
	row, err := r.q(ctx).LockAccountPageLink(ctx, codeHash)
	if err != nil {
		return nil, mapError(err)
	}
	return &domain.AccountPageLink{CodeHash: codeHash, UserID: row.UserID, DeviceID: row.DeviceID}, nil
}

func (r *AccountSessionRepository) DeleteLink(ctx context.Context, codeHash string) error {
	return mapError(r.q(ctx).DeleteAccountPageLink(ctx, codeHash))
}

func (r *AccountSessionRepository) CreateWithPassword(ctx context.Context, session domain.NewAccountSession, passwordHash string) error {
	rows, err := r.q(ctx).CreateAccountSessionWithPassword(ctx, db.CreateAccountSessionWithPasswordParams{
		TokenHash:    session.TokenHash,
		UserID:       session.UserID,
		Browser:      session.Browser,
		PasswordHash: passwordHash,
		TtlSeconds:   session.TTL().Seconds(),
	})
	if err != nil {
		return mapError(err)
	}
	if rows == 0 {
		return domain.ErrInvalidCredentials
	}
	return nil
}

func (r *AccountSessionRepository) CreateForDevice(ctx context.Context, session domain.NewAccountSession) error {
	return mapError(r.q(ctx).CreateAccountSessionForDevice(ctx, db.CreateAccountSessionForDeviceParams{
		TokenHash:  session.TokenHash,
		UserID:     session.UserID,
		DeviceID:   session.DeviceID,
		Browser:    session.Browser,
		TtlSeconds: session.TTL().Seconds(),
	}))
}

func (r *AccountSessionRepository) Get(ctx context.Context, tokenHash string) (*domain.AccountSession, error) {
	row, err := r.q(ctx).GetAccountSession(ctx, tokenHash)
	if err != nil {
		return nil, mapError(err)
	}
	return &domain.AccountSession{
		ID: row.ID, TokenHash: tokenHash, UserID: row.UserID, DeviceID: orNil(row.DeviceID), Email: row.Email,
		Browser: row.Browser, CreatedAt: row.CreatedAt, ExpiresAt: row.ExpiresAt,
	}, nil
}

func (r *AccountSessionRepository) List(ctx context.Context, userID uuid.UUID) ([]domain.AccountSession, error) {
	rows, err := r.q(ctx).ListAccountSessions(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	sessions := make([]domain.AccountSession, 0, len(rows))
	for _, row := range rows {
		sessions = append(sessions, domain.AccountSession{
			ID: row.ID, TokenHash: row.TokenHash, UserID: row.UserID, DeviceID: orNil(row.DeviceID), Email: row.Email,
			Browser: row.Browser, CreatedAt: row.CreatedAt, ExpiresAt: row.ExpiresAt,
		})
	}
	return sessions, nil
}

func (r *AccountSessionRepository) DeleteByID(ctx context.Context, userID, id uuid.UUID) error {
	rows, err := r.q(ctx).DeleteAccountSessionByID(ctx, db.DeleteAccountSessionByIDParams{UserID: userID, ID: id})
	if err != nil {
		return mapError(err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func orNil(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

func (r *AccountSessionRepository) Delete(ctx context.Context, tokenHash string) error {
	return mapError(r.q(ctx).DeleteAccountSession(ctx, tokenHash))
}

func (r *AccountSessionRepository) DeleteByUser(ctx context.Context, userID uuid.UUID) error {
	return r.DeleteByUserExcept(ctx, userID, "")
}

func (r *AccountSessionRepository) DeleteByUserExcept(ctx context.Context, userID uuid.UUID, keptTokenHash string) error {
	if err := r.q(ctx).DeleteAccountPageLinksByUser(ctx, userID); err != nil {
		return mapError(err)
	}
	return mapError(r.q(ctx).DeleteAccountSessionsByUserExcept(ctx, db.DeleteAccountSessionsByUserExceptParams{UserID: userID, KeptTokenHash: keptTokenHash}))
}

func (r *AccountSessionRepository) DeleteByDevice(ctx context.Context, userID, deviceID uuid.UUID) error {
	if err := r.q(ctx).DeleteAccountPageLinksByDevice(ctx, db.DeleteAccountPageLinksByDeviceParams{UserID: userID, DeviceID: deviceID}); err != nil {
		return mapError(err)
	}
	return mapError(r.q(ctx).DeleteAccountSessionsByDevice(ctx, db.DeleteAccountSessionsByDeviceParams{UserID: userID, DeviceID: deviceID}))
}

func (r *AccountSessionRepository) DeleteExpired(ctx context.Context) (int64, error) {
	links, err := r.q(ctx).DeleteExpiredAccountPageLinks(ctx)
	if err != nil {
		return 0, mapError(err)
	}
	sessions, err := r.q(ctx).DeleteExpiredAccountSessions(ctx)
	return links + sessions, mapError(err)
}
