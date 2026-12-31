package domain

import (
	"time"

	"github.com/google/uuid"
)

type GitHubAccount struct {
	ID    int64
	Login string
}

type GitHubConnection struct {
	GitHubAccount
	UserID      uuid.UUID
	ConnectedAt time.Time
}

type ProfileText struct {
	Enabled bool
	Bio     string
	Site    string
}

type Profile struct {
	ProfileText
	GitHub *GitHubConnection
}

type PublishedProfile struct {
	GitHub    GitHubAccount
	Name      string
	AvatarKey string
	Bio       string
	Site      string
}
