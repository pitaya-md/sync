package profile

import (
	"context"
	"io"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type Repository interface {
	Connect(ctx context.Context, userID uuid.UUID, github domain.GitHubAccount) error
	Disconnect(ctx context.Context, userID uuid.UUID) error
	Get(ctx context.Context, userID uuid.UUID) (*domain.Profile, error)
	Save(ctx context.Context, userID uuid.UUID, text domain.ProfileText) error
	Published(ctx context.Context, login string) (*domain.PublishedProfile, error)
}

type GitHub interface {
	SignInURL(state, challenge string) string
	Account(ctx context.Context, code, verifier string) (domain.GitHubAccount, error)
}

type BlobStorage interface {
	Download(ctx context.Context, key string) (io.ReadCloser, error)
}
