package domain

import (
	"time"

	"github.com/google/uuid"
)

type TeamRole string

const (
	TeamRoleOwner  TeamRole = "owner"
	TeamRoleAdmin  TeamRole = "admin"
	TeamRoleMember TeamRole = "member"
)

func (r TeamRole) Valid() bool {
	return r == TeamRoleOwner || r == TeamRoleAdmin || r == TeamRoleMember
}

func (r TeamRole) CanManage() bool {
	return r == TeamRoleOwner || r == TeamRoleAdmin
}

const TeamImageKeyPrefix = "team-images/"

type Team struct {
	ID         uuid.UUID
	Name       string
	OwnerID    uuid.UUID
	ImageKey   string
	ImageBytes int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (t *Team) ImageURL() string {
	if t.ImageKey == "" {
		return ""
	}
	return "/team-images/v1/" + t.ImageKey[len(TeamImageKeyPrefix):]
}

type TeamMember struct {
	TeamID    uuid.UUID
	UserID    uuid.UUID
	Role      TeamRole
	CreatedAt time.Time
}

type TeamInvite struct {
	ID           uuid.UUID
	TeamID       uuid.UUID
	InviterID    uuid.UUID
	InviteeEmail string
	Role         TeamRole
	TokenHash    string
	Accepted     bool
	ExpiresAt    time.Time
	CreatedAt    time.Time
	Vaults       []TeamInviteVault
}

type TeamInviteVault struct {
	VaultID        uuid.UUID
	Name           string
	EncryptionMode EncryptionMode
	Role           VaultRole
}

type TeamInviteDetails struct {
	TeamInvite
	TeamName     string
	InviterName  string
	InviterEmail string
}
