package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/postgres/db"
)

type ProfileRepository struct{ store }

func NewProfileRepository(pool *pgxpool.Pool) *ProfileRepository {
	return &ProfileRepository{store{pool}}
}

func (r *ProfileRepository) Connect(ctx context.Context, userID uuid.UUID, github domain.GitHubAccount) error {
	rows, err := r.q(ctx).SaveGitHubConnection(ctx, db.SaveGitHubConnectionParams{UserID: userID, GithubID: github.ID, Login: github.Login})
	if err = mapError(err); errors.Is(err, domain.ErrAlreadyExists) {
		return domain.ErrGitHubInUse
	}
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrGitHubConnected
	}
	return nil
}

func (r *ProfileRepository) Disconnect(ctx context.Context, userID uuid.UUID) error {
	return mapError(r.q(ctx).DeleteGitHubConnection(ctx, userID))
}

func (r *ProfileRepository) Get(ctx context.Context, userID uuid.UUID) (*domain.Profile, error) {
	row, err := r.q(ctx).GetProfile(ctx, userID)
	if err = mapError(err); errors.Is(err, domain.ErrNotFound) {
		return &domain.Profile{}, nil
	}
	if err != nil {
		return nil, err
	}
	return &domain.Profile{
		ProfileText: domain.ProfileText{Enabled: row.Enabled, Bio: row.Bio, Site: row.Site},
		GitHub: &domain.GitHubConnection{
			GitHubAccount: domain.GitHubAccount{ID: row.GithubID, Login: row.Login}, UserID: userID, ConnectedAt: row.ConnectedAt,
		},
	}, nil
}

func (r *ProfileRepository) Save(ctx context.Context, userID uuid.UUID, text domain.ProfileText) error {
	err := mapError(r.q(ctx).SaveProfile(ctx, db.SaveProfileParams{UserID: userID, Enabled: text.Enabled, Bio: text.Bio, Site: text.Site}))
	if errors.Is(err, domain.ErrNotFound) {
		return domain.ErrGitHubRequired
	}
	return err
}

func (r *ProfileRepository) Published(ctx context.Context, login string) (*domain.PublishedProfile, error) {
	row, err := r.q(ctx).GetPublishedProfile(ctx, login)
	if err != nil {
		return nil, mapError(err)
	}
	return &domain.PublishedProfile{
		GitHub: domain.GitHubAccount{ID: row.GithubID, Login: row.Login},
		Name:   row.DisplayName, AvatarKey: row.AvatarKey, Bio: row.Bio, Site: row.Site,
	}, nil
}
