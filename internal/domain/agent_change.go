package domain

import (
	"time"

	"github.com/google/uuid"
)

type FileVersion struct {
	FilePath  string
	Version   int
	DeviceID  uuid.UUID
	CreatedAt time.Time
	Purged    bool
}

type RunStart string

const (
	RunStartCreated RunStart = "created"
	RunStartChanged RunStart = "changed"
	RunStartUnknown RunStart = "unknown"
)

type AgentRun struct {
	Start         RunStart
	BeforeVersion int
	FirstVersion  int
	LastVersion   int
}

type AgentChange struct {
	FilePath       string
	Version        int
	Deleted        bool
	DeletedByAgent bool
	MovedFrom      string
	ChangedAt      time.Time
	Runs           []AgentRun
}
