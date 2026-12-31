package domain

import (
	"time"

	"github.com/google/uuid"
)

const (
	AccountPageLinkTTL = time.Minute
	AccountSessionTTL  = time.Hour
)

type AccountPageLink struct {
	CodeHash string
	UserID   uuid.UUID
	DeviceID uuid.UUID
}

type AccountSession struct {
	TokenHash string
	UserID    uuid.UUID
	DeviceID  uuid.UUID
	Email     string
	ExpiresAt time.Time
}

func (s *AccountSession) FromApp() bool {
	return s.DeviceID != uuid.Nil
}
