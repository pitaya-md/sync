package file

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/authz"
)

const (
	maxAgentMemoryBytes = 64 << 10
	maxAgentNoteBytes   = 1 << 20
)

type agentAccessKey struct{}

func WithAgentAccess(ctx context.Context, access domain.AgentAccess) context.Context {
	return context.WithValue(ctx, agentAccessKey{}, access)
}

func AgentAccessFrom(ctx context.Context) (domain.AgentAccess, bool) {
	access, ok := ctx.Value(agentAccessKey{}).(domain.AgentAccess)
	return access, ok
}

func (s *Service) fileAccess(ctx context.Context, vaultID, userID uuid.UUID, permission domain.Permission) (authz.Access, error) {
	access, err := s.authz.Access(ctx, vaultID, userID, permission)
	if err != nil {
		return authz.Access{}, err
	}
	if agent, ok := AgentAccessFrom(ctx); ok {
		if agent.VaultID != vaultID {
			return authz.Access{}, domain.ErrAgentNotAllowed
		}
		access.Scope = agent.Limit(access.Scope)
	}
	return access, nil
}

func (s *Service) requirePath(ctx context.Context, vaultID, userID uuid.UUID, path string, permission domain.Permission) (*domain.VaultMember, error) {
	member, err := s.authz.RequirePath(ctx, vaultID, userID, path, permission)
	if err != nil {
		return nil, err
	}
	if agent, ok := AgentAccessFrom(ctx); ok {
		if agent.VaultID != vaultID || !agent.Reaches(path) {
			return nil, domain.ErrAgentNotAllowed
		}
		if permission == domain.PermFileWrite && !agent.CanWrite(path) {
			return nil, domain.ErrAgentNotAllowed
		}
	}
	return member, nil
}

func checkAgentUpload(ctx context.Context, input UploadSnapshotInput) error {
	agent, ok := AgentAccessFrom(ctx)
	if !ok {
		return nil
	}
	if input.BaseVersion == nil {
		return domain.ErrInvalidInput
	}
	limit := int64(maxAgentMemoryBytes)
	if agent.Mode == domain.AgentModeEdit {
		limit = maxAgentNoteBytes
	}
	if input.SizeBytes > limit {
		return domain.ErrFileTooLarge
	}
	return nil
}

func checkAgentMutation(ctx context.Context, baseVersion *int) error {
	agent, ok := AgentAccessFrom(ctx)
	if !ok {
		return nil
	}
	if agent.Mode != domain.AgentModeEdit {
		return domain.ErrAgentNotAllowed
	}
	if baseVersion == nil {
		return domain.ErrInvalidInput
	}
	return nil
}

func (s *Service) checkAgentNewPath(ctx context.Context, vaultID uuid.UUID, path, exclude string) error {
	if _, ok := AgentAccessFrom(ctx); !ok {
		return nil
	}
	exists, err := s.latest.CaseVariantExists(ctx, vaultID, path, exclude)
	if err != nil {
		return err
	}
	if exists {
		return domain.ErrAlreadyExists
	}
	return nil
}

func (s *Service) checkAgentRename(ctx context.Context, input RenameFileInput, target *domain.FileLatest) error {
	if _, ok := AgentAccessFrom(ctx); !ok {
		return nil
	}
	if s.access != nil {
		for _, paths := range [][2]string{
			{input.OldPath, input.NewPath},
			{commentsPath(input.OldPath), commentsPath(input.NewPath)},
		} {
			same, err := s.access.SameFolderRules(ctx, input.VaultID, paths[0], paths[1])
			if err != nil {
				return err
			}
			if !same {
				return domain.ErrAgentNotAllowed
			}
		}
	}
	if target != nil && target.Deleted {
		left, err := s.snapshots.GetLatest(ctx, input.VaultID, input.NewPath)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if err == nil && !left.Purged() {
			return domain.ErrAlreadyExists
		}
	}
	return s.checkAgentNewPath(ctx, input.VaultID, input.NewPath, input.OldPath)
}

func (s *Service) movesAgentComments(ctx context.Context, input RenameFileInput) (bool, error) {
	if _, ok := AgentAccessFrom(ctx); !ok {
		return false, nil
	}
	access, err := s.authz.Access(ctx, input.VaultID, input.UserID, domain.PermFileRead)
	if err != nil {
		return false, err
	}
	return access.Scope.CanWrite(commentsPath(input.OldPath)) && access.Scope.CanWrite(commentsPath(input.NewPath)), nil
}

func commentsPath(note string) string {
	return ".pitaya/comments/" + note + ".json"
}

func rewriteAgentEvent(scope domain.Scope, event domain.SyncEvent) (domain.SyncEvent, bool) {
	newVisible := scope.CanRead(event.FilePath)
	oldPath, _ := event.Metadata["old_path"].(string)
	oldVisible := oldPath != "" && scope.CanRead(oldPath)
	switch {
	case event.EventType == domain.EventFileRenamed && oldVisible && !newVisible:
		event.EventType = domain.EventFileDeleted
		event.FilePath = oldPath
		event.Metadata = map[string]any{}
		return event, true
	case event.EventType == domain.EventFileRenamed && !oldVisible && newVisible:
		event.EventType = domain.EventFileCreated
		event.Metadata = map[string]any{}
		return event, true
	default:
		return event, newVisible
	}
}
