package fake

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

type AccountSessionRepository struct {
	mu            sync.Mutex
	users         *UserRepository
	devices       *DeviceRepository
	refreshTokens *RefreshTokenRepository
	links         map[string]expiringLink
	sessions      map[string]domain.AccountSession
}

type expiringLink struct {
	domain.AccountPageLink
	expiresAt time.Time
}

func NewAccountSessionRepository(users *UserRepository, devices *DeviceRepository, refreshTokens *RefreshTokenRepository) *AccountSessionRepository {
	return &AccountSessionRepository{
		users: users, devices: devices, refreshTokens: refreshTokens,
		links: make(map[string]expiringLink), sessions: make(map[string]domain.AccountSession),
	}
}

func (r *AccountSessionRepository) CreateLink(_ context.Context, link domain.AccountPageLink) error {
	if !r.refreshTokens.hasActive(link.UserID, link.DeviceID) {
		return domain.ErrTokenRevoked
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.links[link.CodeHash] = expiringLink{link, time.Now().Add(domain.AccountPageLinkTTL)}
	return nil
}

func (r *AccountSessionRepository) LockLink(_ context.Context, codeHash string) (*domain.AccountPageLink, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	link, ok := r.links[codeHash]
	if !ok || !time.Now().Before(link.expiresAt) {
		return nil, domain.ErrNotFound
	}
	return &link.AccountPageLink, nil
}

func (r *AccountSessionRepository) DeleteLink(_ context.Context, codeHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.links, codeHash)
	return nil
}

func (r *AccountSessionRepository) CreateWithPassword(ctx context.Context, session domain.NewAccountSession, passwordHash string) error {
	user, err := r.users.GetByID(ctx, session.UserID)
	if err != nil || user.PasswordHash != passwordHash {
		return domain.ErrInvalidCredentials
	}
	return r.CreateForDevice(ctx, session)
}

func (r *AccountSessionRepository) CreateForDevice(_ context.Context, session domain.NewAccountSession) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	r.sessions[session.TokenHash] = domain.AccountSession{
		ID: uuid.New(), TokenHash: session.TokenHash, UserID: session.UserID, DeviceID: session.DeviceID, Browser: session.Browser,
		CreatedAt: now, ExpiresAt: now.Add(session.TTL()),
	}
	return nil
}

func (r *AccountSessionRepository) List(_ context.Context, userID uuid.UUID) ([]domain.AccountSession, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	var sessions []domain.AccountSession
	for _, session := range r.sessions {
		if session.UserID == userID && now.Before(session.ExpiresAt) {
			sessions = append(sessions, session)
		}
	}
	slices.SortFunc(sessions, func(a, b domain.AccountSession) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return sessions, nil
}

func (r *AccountSessionRepository) DeleteByID(_ context.Context, userID, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for hash, session := range r.sessions {
		if session.UserID == userID && session.ID == id {
			delete(r.sessions, hash)
			return nil
		}
	}
	return domain.ErrNotFound
}

func (r *AccountSessionRepository) Get(ctx context.Context, tokenHash string) (*domain.AccountSession, error) {
	r.mu.Lock()
	session, ok := r.sessions[tokenHash]
	r.mu.Unlock()
	if !ok || !time.Now().Before(session.ExpiresAt) {
		return nil, domain.ErrNotFound
	}
	user, err := r.users.GetByID(ctx, session.UserID)
	if err != nil {
		return nil, err
	}
	if session.DeviceID != uuid.Nil {
		device, err := r.devices.GetByID(ctx, session.DeviceID)
		if err != nil || device.Revoked {
			return nil, domain.ErrNotFound
		}
	}
	session.Email = user.Email
	return &session, nil
}

func (r *AccountSessionRepository) Delete(_ context.Context, tokenHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.sessions, tokenHash)
	return nil
}

func (r *AccountSessionRepository) DeleteByUser(ctx context.Context, userID uuid.UUID) error {
	return r.DeleteByUserExcept(ctx, userID, "")
}

func (r *AccountSessionRepository) DeleteByUserExcept(_ context.Context, userID uuid.UUID, keptTokenHash string) error {
	r.deleteWhere(keptTokenHash, func(owner, _ uuid.UUID) bool { return owner == userID })
	return nil
}

func (r *AccountSessionRepository) DeleteByDevice(_ context.Context, userID, deviceID uuid.UUID) error {
	r.deleteWhere("", func(owner, device uuid.UUID) bool { return owner == userID && device == deviceID })
	return nil
}

func (r *AccountSessionRepository) deleteWhere(keptTokenHash string, matches func(userID, deviceID uuid.UUID) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for hash, link := range r.links {
		if matches(link.UserID, link.DeviceID) {
			delete(r.links, hash)
		}
	}
	for hash, session := range r.sessions {
		if hash != keptTokenHash && matches(session.UserID, session.DeviceID) {
			delete(r.sessions, hash)
		}
	}
}

func (r *AccountSessionRepository) DeleteExpired(_ context.Context) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	var deleted int64
	for hash, link := range r.links {
		if now.After(link.expiresAt) {
			delete(r.links, hash)
			deleted++
		}
	}
	for hash, session := range r.sessions {
		if now.After(session.ExpiresAt) {
			delete(r.sessions, hash)
			deleted++
		}
	}
	return deleted, nil
}
