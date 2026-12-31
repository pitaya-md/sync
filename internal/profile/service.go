package profile

import (
	"context"
	"io"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

const (
	maxBioRunes  = 160
	maxSiteBytes = 200
)

var loginShape = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

type Deps struct {
	Profiles Repository
	GitHub   GitHub
	Blobs    BlobStorage
	StateKey []byte
}

type Service struct {
	Deps
	attempts attempts
}

func NewService(d Deps) *Service {
	return &Service{Deps: d, attempts: attempts{d.StateKey}}
}

func (s *Service) StartGitHub(session string) string {
	state := s.attempts.start(session, time.Now())
	return s.GitHub.SignInURL(state, s.attempts.challenge(state))
}

func (s *Service) ConnectGitHub(ctx context.Context, userID uuid.UUID, session, state, code string) (*domain.Profile, error) {
	if code == "" || !s.attempts.valid(state, session, time.Now()) {
		return nil, domain.ErrGitHubRefused
	}
	account, err := s.GitHub.Account(ctx, code, s.attempts.verifier(state))
	if err != nil {
		return nil, err
	}
	if err := s.Profiles.Connect(ctx, userID, account); err != nil {
		return nil, err
	}
	return s.Profiles.Get(ctx, userID)
}

func (s *Service) DisconnectGitHub(ctx context.Context, userID uuid.UUID) error {
	return s.Profiles.Disconnect(ctx, userID)
}

func (s *Service) Get(ctx context.Context, userID uuid.UUID) (*domain.Profile, error) {
	return s.Profiles.Get(ctx, userID)
}

func (s *Service) Save(ctx context.Context, userID uuid.UUID, text domain.ProfileText) (*domain.Profile, error) {
	text.Bio = strings.Join(strings.Fields(text.Bio), " ")
	text.Site = strings.TrimSpace(text.Site)
	if utf8.RuneCountInString(text.Bio) > maxBioRunes || !validSite(text.Site) {
		return nil, domain.ErrInvalidInput
	}
	if err := s.Profiles.Save(ctx, userID, text); err != nil {
		return nil, err
	}
	return s.Profiles.Get(ctx, userID)
}

func validSite(site string) bool {
	if site == "" {
		return true
	}
	address, err := url.Parse(site)
	return err == nil && len(site) <= maxSiteBytes && address.Scheme == "https" && address.User == nil && strings.Contains(address.Hostname(), ".")
}

func (s *Service) Published(ctx context.Context, login string) (*domain.PublishedProfile, error) {
	if !loginShape.MatchString(login) {
		return nil, domain.ErrNotFound
	}
	return s.Profiles.Published(ctx, login)
}

func (s *Service) OpenAvatar(ctx context.Context, login, file string) (io.ReadCloser, error) {
	profile, err := s.Published(ctx, login)
	if err != nil {
		return nil, err
	}
	if profile.AvatarKey == "" || file != avatarFile(profile.AvatarKey) {
		return nil, domain.ErrNotFound
	}
	return s.Blobs.Download(ctx, profile.AvatarKey)
}

func avatarFile(key string) string {
	return key[strings.LastIndexByte(key, '/')+1:]
}
