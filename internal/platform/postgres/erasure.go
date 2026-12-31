package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/postgres/db"
)

type ErasureRepository struct{ store }

func NewErasureRepository(pool *pgxpool.Pool) *ErasureRepository {
	return &ErasureRepository{store{pool}}
}

func (r *ErasureRepository) Lock(ctx context.Context, userID uuid.UUID) (*domain.User, error) {
	row, err := r.q(ctx).LockUserForErasure(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	user := toUser(row)
	return &user, nil
}

func (r *ErasureRepository) HasOthers(ctx context.Context, userID uuid.UUID) (bool, error) {
	others, err := r.q(ctx).HasOtherUsers(ctx, userID)
	return others, mapError(err)
}

func (r *ErasureRepository) Erase(ctx context.Context, user *domain.User) error {
	q := r.q(ctx)
	for _, erase := range []func(context.Context, uuid.UUID) error{
		q.EraseCursorsOfUser,
		q.EraseRefreshTokensOfUser,
		q.EraseUserTokensOfUser,
		q.EraseAuthCodesOfUser,
		q.EraseAccountSessionsOfUser,
		q.EraseAccountPageLinksOfUser,
		q.EraseGitHubOfUser,
		q.EraseSubscriptionOfUser,
		q.EraseVaultKeysOfUser,
		q.ErasePresenceOfUser,
		q.EraseDevicesOfUser,
	} {
		if err := erase(ctx, user.ID); err != nil {
			return mapError(err)
		}
	}
	for _, forget := range []func(context.Context, *uuid.UUID) error{
		q.EraseTemplateOwner,
		q.EraseGroupAuthor,
		q.EraseRuleAuthor,
	} {
		if err := forget(ctx, &user.ID); err != nil {
			return mapError(err)
		}
	}
	if err := q.EraseVaultInvitesOfUser(ctx, db.EraseVaultInvitesOfUserParams{UserID: user.ID, Email: user.Email}); err != nil {
		return mapError(err)
	}
	if err := q.EraseTeamInvitesOfUser(ctx, db.EraseTeamInvitesOfUserParams{UserID: user.ID, Email: user.Email}); err != nil {
		return mapError(err)
	}
	if err := q.EraseEmailsTo(ctx, user.Email); err != nil {
		return mapError(err)
	}
	return mapError(q.EraseUser(ctx, db.EraseUserParams{ID: user.ID, DisplayName: domain.DeletedAccountName}))
}
