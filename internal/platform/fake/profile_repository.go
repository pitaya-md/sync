package fake

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type ProfileRepository struct {
	mu       sync.Mutex
	users    *UserRepository
	profiles map[uuid.UUID]domain.Profile
}

func NewProfileRepository(users *UserRepository) *ProfileRepository {
	return &ProfileRepository{users: users, profiles: make(map[uuid.UUID]domain.Profile)}
}

func (r *ProfileRepository) Connect(_ context.Context, userID uuid.UUID, github domain.GitHubAccount) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for owner, profile := range r.profiles {
		if owner != userID && profile.GitHub.ID == github.ID {
			return domain.ErrGitHubInUse
		}
	}
	profile, connected := r.profiles[userID]
	if connected && profile.GitHub.ID != github.ID {
		return domain.ErrGitHubConnected
	}
	profile.GitHub = &domain.GitHubConnection{GitHubAccount: github, UserID: userID, ConnectedAt: time.Now()}
	r.profiles[userID] = profile
	return nil
}

func (r *ProfileRepository) Disconnect(_ context.Context, userID uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.profiles, userID)
	return nil
}

func (r *ProfileRepository) Get(_ context.Context, userID uuid.UUID) (*domain.Profile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	profile := r.profiles[userID]
	return &profile, nil
}

func (r *ProfileRepository) Save(_ context.Context, userID uuid.UUID, text domain.ProfileText) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	profile, connected := r.profiles[userID]
	if !connected {
		return domain.ErrGitHubRequired
	}
	profile.ProfileText = text
	r.profiles[userID] = profile
	return nil
}

func (r *ProfileRepository) Published(ctx context.Context, login string) (*domain.PublishedProfile, error) {
	r.mu.Lock()
	var newest domain.Profile
	for _, profile := range r.profiles {
		if strings.EqualFold(profile.GitHub.Login, login) && (newest.GitHub == nil || profile.GitHub.ConnectedAt.After(newest.GitHub.ConnectedAt)) {
			newest = profile
		}
	}
	r.mu.Unlock()
	if newest.GitHub == nil || !newest.Enabled {
		return nil, domain.ErrNotFound
	}
	user, err := r.users.GetByID(ctx, newest.GitHub.UserID)
	if err != nil {
		return nil, err
	}
	return &domain.PublishedProfile{
		GitHub: newest.GitHub.GitHubAccount, Name: user.DisplayName, AvatarKey: user.AvatarKey, Bio: newest.Bio, Site: newest.Site,
	}, nil
}
