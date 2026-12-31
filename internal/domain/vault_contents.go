package domain

import (
	"strings"
	"time"
)

type VaultContents struct {
	NoteCount    int64
	FileCount    int64
	ContentBytes int64
	LastChangeAt *time.Time
}

func (c *VaultContents) Add(file *FileLatest) {
	if c.LastChangeAt == nil || file.UpdatedAt.After(*c.LastChangeAt) {
		changedAt := file.UpdatedAt
		c.LastChangeAt = &changedAt
	}
	if file.Deleted {
		return
	}
	c.FileCount++
	c.ContentBytes += file.SizeBytes
	if strings.HasSuffix(strings.ToLower(file.FilePath), ".md") && !strings.HasPrefix(file.FilePath, ".pitaya/") {
		c.NoteCount++
	}
}
