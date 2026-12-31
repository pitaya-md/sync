package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

type AgentMode string

const (
	AgentModeRead AgentMode = "read"
	AgentModeEdit AgentMode = "edit"
)

func (m AgentMode) Valid() bool {
	return m == AgentModeRead || m == AgentModeEdit
}

type AgentAccess struct {
	ID                uuid.UUID
	VaultID           uuid.UUID
	CreatedBy         uuid.UUID
	Name              string
	Mode              AgentMode
	AllFolders        bool
	Folders           []string
	MemoryFolder      string
	AuthHash          []byte
	PublicKey         []byte
	EncryptedVaultKey []byte
	LastUsedAt        *time.Time
	ChangedAt         *time.Time
	CreatedAt         time.Time
}

func (a AgentAccess) Limit(scope Scope) Scope {
	scope.HidesDotPaths = true
	if a.AllFolders {
		return scope
	}
	folders := make([]string, 0, len(a.Folders)+1)
	folders = append(folders, a.Folders...)
	scope.Folders = append(folders, a.MemoryFolder)
	return scope
}

func (a AgentAccess) Reaches(path string) bool {
	return a.Limit(FullScope()).CanRead(path)
}

func (a AgentAccess) CanWrite(path string) bool {
	if !IsNotePath(path) || !a.Reaches(path) {
		return false
	}
	return a.Mode == AgentModeEdit || strings.HasPrefix(path, a.MemoryFolder)
}

func IsNotePath(path string) bool {
	if !strings.HasSuffix(path, ".md") || !norm.NFC.IsNormalString(path) {
		return false
	}
	if strings.ContainsFunc(path, func(r rune) bool { return r < ' ' || r == '\\' || r == 0x7f }) {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}
