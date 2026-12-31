package vaultcheck

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

const (
	StatusOK   = "ok"
	StatusWarn = "warn"
	StatusFail = "fail"
)

type Result struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Hint   string `json:"hint,omitempty"`
}

type Vaults interface {
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Vault, error)
}

type Latest interface {
	List(ctx context.Context, query domain.FileListQuery) ([]domain.FileLatest, error)
}

type Snapshots interface {
	GetAtOrBefore(ctx context.Context, vaultID uuid.UUID, filePath string, version int) (*domain.FileSnapshot, error)
	GetLatest(ctx context.Context, vaultID uuid.UUID, filePath string) (*domain.FileSnapshot, error)
}

type Blobs interface {
	Exists(ctx context.Context, key string) (bool, error)
}

type Checker struct {
	Vaults    Vaults
	Latest    Latest
	Snapshots Snapshots
	Blobs     Blobs
}

func Failed(results []Result) bool {
	for _, result := range results {
		if result.Status == StatusFail {
			return true
		}
	}
	return false
}

func (c *Checker) Run(ctx context.Context, vaultID uuid.UUID) []Result {
	vaultResult, vaultOK := c.checkVault(ctx, vaultID)
	results := []Result{vaultResult}
	if !vaultOK {
		return results
	}

	files, err := c.Latest.List(ctx, domain.FileListQuery{
		VaultID:        vaultID,
		IncludeDeleted: true,
		Scope:          domain.FullScope(),
	})
	if err != nil {
		results = append(results, Result{Name: "files", Status: StatusFail, Detail: err.Error()})
		return results
	}
	results = append(results, Result{Name: "files", Status: StatusOK, Detail: fmt.Sprintf("%d file_latest rows", len(files))})
	results = append(results, c.checkSnapshots(ctx, vaultID, files))
	results = append(results, c.checkBlobs(ctx, vaultID, files))
	results = append(results, Result{
		Name:   "history",
		Status: StatusOK,
		Detail: "historical snapshot blobs are not checked",
	})
	return results
}

func (c *Checker) checkVault(ctx context.Context, vaultID uuid.UUID) (Result, bool) {
	_, err := c.Vaults.GetByID(ctx, vaultID)
	if err != nil {
		return Result{Name: "vault", Status: StatusFail, Detail: err.Error(), Hint: "confirm the vault id"}, false
	}
	return Result{Name: "vault", Status: StatusOK, Detail: vaultID.String()}, true
}

func (c *Checker) checkSnapshots(ctx context.Context, vaultID uuid.UUID, files []domain.FileLatest) Result {
	var problems []string
	for _, file := range files {
		if file.Purged() {
			continue
		}
		if file.LatestSnapshotVersion > file.CurrentVersion {
			problems = append(problems, fmt.Sprintf("%s latest_snapshot_version %d is ahead of current_version %d", file.FilePath, file.LatestSnapshotVersion, file.CurrentVersion))
			continue
		}
		if _, err := c.currentSnapshot(ctx, vaultID, file); err != nil {
			problems = append(problems, fmt.Sprintf("%s has no snapshot at or before latest_snapshot_version %d", file.FilePath, file.LatestSnapshotVersion))
		}
	}
	if len(problems) > 0 {
		return Result{Name: "snapshots", Status: StatusFail, Detail: joinProblems(problems), Hint: "restore the missing snapshot rows or repair file_latest"}
	}
	return Result{Name: "snapshots", Status: StatusOK, Detail: fmt.Sprintf("%d files have a current snapshot", len(files))}
}

func (c *Checker) checkBlobs(ctx context.Context, vaultID uuid.UUID, files []domain.FileLatest) Result {
	var missing []string
	var firstErr error
	for _, file := range files {
		if file.Purged() {
			continue
		}
		snapshot, err := c.currentSnapshot(ctx, vaultID, file)
		if err != nil {
			continue
		}
		exists, err := c.Blobs.Exists(ctx, snapshot.EncryptedBlobKey)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if !exists {
			missing = append(missing, file.FilePath)
		}
	}
	if firstErr != nil {
		return Result{Name: "blobs", Status: StatusFail, Detail: firstErr.Error(), Hint: "check object storage credentials and connectivity"}
	}
	if len(missing) > 0 {
		return Result{Name: "blobs", Status: StatusFail, Detail: "missing current snapshot blob for " + joinProblems(missing), Hint: "restore the missing objects from backup"}
	}
	return Result{Name: "blobs", Status: StatusOK, Detail: fmt.Sprintf("%d current snapshot blobs exist", len(files))}
}

func (c *Checker) currentSnapshot(ctx context.Context, vaultID uuid.UUID, file domain.FileLatest) (*domain.FileSnapshot, error) {
	if file.LatestSnapshotVersion > 0 {
		return c.Snapshots.GetAtOrBefore(ctx, vaultID, file.FilePath, file.LatestSnapshotVersion)
	}
	return c.Snapshots.GetLatest(ctx, vaultID, file.FilePath)
}

func joinProblems(items []string) string {
	limit := 8
	if len(items) <= limit {
		return joinComma(items)
	}
	return joinComma(items[:limit]) + fmt.Sprintf(" and %d more", len(items)-limit)
}

func joinComma(items []string) string {
	if len(items) == 0 {
		return ""
	}
	out := items[0]
	for _, item := range items[1:] {
		out += "; " + item
	}
	return out
}
