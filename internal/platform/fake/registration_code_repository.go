package fake

import (
	"context"
	"sync"
	"time"

	"github.com/pitaya-md/sync/internal/domain"
)

type registrationCode struct {
	domain.RegistrationCode
	sends         int
	windowStarted time.Time
	nextSend      time.Time
	expires       time.Time
}

func (c *registrationCode) windowOver(now time.Time) bool {
	return !now.Before(c.windowStarted.Add(domain.RegistrationCodeWindow))
}

type RegistrationCodeRepository struct {
	mu    sync.Mutex
	codes map[string]*registrationCode
	now   func() time.Time
}

func NewRegistrationCodeRepository() *RegistrationCodeRepository {
	return &RegistrationCodeRepository{codes: make(map[string]*registrationCode), now: time.Now}
}

func (r *RegistrationCodeRepository) WithClock(now func() time.Time) *RegistrationCodeRepository {
	r.now = now
	return r
}

func (r *RegistrationCodeRepository) Reserve(_ context.Context, emailHash, codeHash string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	next := &registrationCode{sends: 1, windowStarted: now}
	if stored, ok := r.codes[emailHash]; ok {
		if now.Before(stored.nextSend) {
			return false, nil
		}
		if !stored.windowOver(now) {
			if stored.sends >= domain.RegistrationCodeMaxSends {
				return false, nil
			}
			next.sends, next.windowStarted = stored.sends+1, stored.windowStarted
		}
	}
	next.CodeHash = codeHash
	next.nextSend = now.Add(domain.RegistrationCodeWait)
	next.expires = now.Add(domain.RegistrationCodeTTL)
	r.codes[emailHash] = next
	return true, nil
}

func (r *RegistrationCodeRepository) Limit(_ context.Context, emailHash string) (domain.RegistrationCodeLimit, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	stored, ok := r.codes[emailHash]
	if !ok {
		return domain.RegistrationCodeLimit{}, domain.ErrNotFound
	}
	now := r.now()
	return domain.RegistrationCodeLimit{
		Sends:    stored.sends,
		NextSend: stored.nextSend.Sub(now),
		Window:   stored.windowStarted.Add(domain.RegistrationCodeWindow).Sub(now),
	}, nil
}

func (r *RegistrationCodeRepository) Release(_ context.Context, emailHash, codeHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if stored, ok := r.codes[emailHash]; ok && stored.CodeHash == codeHash && stored.sends > 0 {
		stored.sends--
		stored.nextSend = r.now()
	}
	return nil
}

func (r *RegistrationCodeRepository) LockActive(_ context.Context, emailHash string) (*domain.RegistrationCode, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	stored, ok := r.codes[emailHash]
	if !ok || !r.now().Before(stored.expires) {
		return nil, domain.ErrNotFound
	}
	found := stored.RegistrationCode
	return &found, nil
}

func (r *RegistrationCodeRepository) CountAttempt(_ context.Context, emailHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if stored, ok := r.codes[emailHash]; ok {
		stored.Attempts++
	}
	return nil
}

func (r *RegistrationCodeRepository) Spend(_ context.Context, emailHash, codeHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if stored, ok := r.codes[emailHash]; !ok || stored.CodeHash != codeHash {
		return domain.ErrEmailCodeInvalid
	}
	delete(r.codes, emailHash)
	return nil
}

func (r *RegistrationCodeRepository) DeleteExpired(_ context.Context) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	var deleted int64
	for hash, stored := range r.codes {
		if stored.windowOver(now) && !now.Before(stored.expires) {
			delete(r.codes, hash)
			deleted++
		}
	}
	return deleted, nil
}
