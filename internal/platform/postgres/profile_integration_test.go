//go:build integration

package postgres_test

import (
	"context"
	"math/rand/v2"
	"testing"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/postgres"
	"github.com/stretchr/testify/require"
)

func TestProfileFollowsTheGitHubAccount(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	lia, _ := seedVault(t, pool)
	ana, _ := seedVault(t, pool)
	profiles := postgres.NewProfileRepository(pool)
	github := domain.GitHubAccount{ID: rand.Int64(), Login: "Lia-" + lia.String()}
	text := domain.ProfileText{Enabled: true, Bio: "Makes themes", Site: "https://lia.dev"}

	require.ErrorIs(t, profiles.Save(ctx, lia, text), domain.ErrGitHubRequired)
	require.NoError(t, profiles.Connect(ctx, lia, github))
	require.ErrorIs(t, profiles.Connect(ctx, ana, github), domain.ErrGitHubInUse)
	require.ErrorIs(t, profiles.Connect(ctx, lia, domain.GitHubAccount{ID: rand.Int64(), Login: "other"}), domain.ErrGitHubConnected)
	_, err := profiles.Published(ctx, github.Login)
	require.ErrorIs(t, err, domain.ErrNotFound)

	require.NoError(t, profiles.Save(ctx, lia, text))
	require.NoError(t, profiles.Connect(ctx, lia, github))
	stored, err := profiles.Get(ctx, lia)
	require.NoError(t, err)
	require.Equal(t, text, stored.ProfileText)
	published, err := profiles.Published(ctx, "lia-"+lia.String())
	require.NoError(t, err)
	require.Equal(t, domain.PublishedProfile{GitHub: github, Name: "T", Bio: text.Bio, Site: text.Site}, *published)

	require.NoError(t, profiles.Connect(ctx, ana, domain.GitHubAccount{ID: rand.Int64(), Login: github.Login}))
	_, err = profiles.Published(ctx, github.Login)
	require.ErrorIs(t, err, domain.ErrNotFound, "a login that moved to someone else no longer shows the earlier owner")

	require.NoError(t, profiles.Disconnect(ctx, lia))
	stored, err = profiles.Get(ctx, lia)
	require.NoError(t, err)
	require.Equal(t, domain.Profile{}, *stored)
}
