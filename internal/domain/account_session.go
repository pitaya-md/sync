package domain

import (
	"time"

	"github.com/google/uuid"
)

const (
	AccountPageLinkTTL          = time.Minute
	AccountSessionTTL           = time.Hour
	RememberedAccountSessionTTL = 30 * 24 * time.Hour
)

type AccountPageLink struct {
	CodeHash string
	UserID   uuid.UUID
	DeviceID uuid.UUID
}

type NewAccountSession struct {
	TokenHash  string
	UserID     uuid.UUID
	DeviceID   uuid.UUID
	Browser    string
	Remembered bool
}

func (s NewAccountSession) TTL() time.Duration {
	if s.Remembered {
		return RememberedAccountSessionTTL
	}
	return AccountSessionTTL
}

type AccountSession struct {
	ID        uuid.UUID
	TokenHash string
	UserID    uuid.UUID
	DeviceID  uuid.UUID
	Email     string
	Browser   string
	CreatedAt time.Time
	ExpiresAt time.Time
}

func (s *AccountSession) FromApp() bool {
	return s.DeviceID != uuid.Nil
}

func (s *AccountSession) Remembered() bool {
	return s.ExpiresAt.Sub(s.CreatedAt) > AccountSessionTTL
}

func (s *AccountSession) Recent(now time.Time) bool {
	return now.Sub(s.CreatedAt) < AccountSessionTTL
}
