package agent

import (
	"context"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

const (
	defaultChanges = 200
	maxChanges     = 500
)

type ChangesInput struct {
	VaultID  uuid.UUID
	UserID   uuid.UUID
	AccessID uuid.UUID
	After    string
	Limit    int
}

type ChangesPage struct {
	Changes    []domain.AgentChange
	NextCursor string
}

func (s *Service) Changes(ctx context.Context, input ChangesInput) (*ChangesPage, error) {
	scope, err := s.creatorScope(ctx, input.VaultID, input.UserID)
	if err != nil {
		return nil, err
	}
	if err := s.requireOverseer(ctx, input); err != nil {
		return nil, err
	}
	limit := input.Limit
	if limit <= 0 {
		limit = defaultChanges
	}
	limit = min(limit, maxChanges)

	files, err := s.changes.ListChangedFiles(ctx, input.VaultID, input.AccessID, input.After, limit)
	if err != nil {
		return nil, err
	}
	page := &ChangesPage{Changes: []domain.AgentChange{}}
	if len(files) == limit {
		page.NextCursor = files[limit-1].FilePath
	}
	files = slices.DeleteFunc(files, func(file domain.FileLatest) bool {
		return !scope.CanRead(file.FilePath)
	})
	if len(files) == 0 {
		return page, nil
	}

	paths := make([]string, len(files))
	for i, file := range files {
		paths[i] = file.FilePath
	}
	versions, err := s.changes.ListVersions(ctx, input.VaultID, paths)
	if err != nil {
		return nil, err
	}
	renames, err := s.changes.ListRenames(ctx, input.VaultID)
	if err != nil {
		return nil, err
	}
	events := newPathEvents(renames)
	var names []string
	for _, path := range paths {
		names = append(names, events.names(path)...)
	}
	slices.Sort(names)
	lives, err := s.changes.ListLifeEvents(ctx, input.VaultID, slices.Compact(names))
	if err != nil {
		return nil, err
	}
	events.add(lives)

	byPath := make(map[string][]domain.FileVersion, len(files))
	for _, version := range versions {
		byPath[version.FilePath] = append(byPath[version.FilePath], version)
	}
	for _, file := range files {
		change := describeChange(file, byPath[file.FilePath], events, input.AccessID)
		if len(change.Runs) == 0 && change.MovedFrom == "" && !change.DeletedByAgent {
			continue
		}
		if change.MovedFrom != "" && !scope.CanRead(change.MovedFrom) {
			change.MovedFrom = ""
		}
		page.Changes = append(page.Changes, change)
	}
	return page, nil
}

func (s *Service) requireOverseer(ctx context.Context, input ChangesInput) error {
	device, err := s.devices.GetByID(ctx, input.AccessID)
	if err != nil {
		return err
	}
	if !device.IsAgent {
		return domain.ErrNotFound
	}
	access, err := s.access.GetByID(ctx, input.AccessID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	if access != nil && access.VaultID != input.VaultID {
		return domain.ErrNotFound
	}
	if device.UserID == input.UserID {
		return nil
	}
	member, err := s.members.GetByVaultAndUser(ctx, input.VaultID, input.UserID)
	if err != nil {
		return err
	}
	if !domain.HasFullAccess(member.Role) {
		return domain.ErrNotFound
	}
	return nil
}

type pathEvents struct {
	arrivals map[string][]domain.SyncEvent
}

func newPathEvents(renames []domain.SyncEvent) *pathEvents {
	events := &pathEvents{arrivals: make(map[string][]domain.SyncEvent)}
	for _, rename := range renames {
		old := oldPath(rename)
		events.arrivals[rename.FilePath] = append(events.arrivals[rename.FilePath], rename)
		if old != rename.FilePath {
			events.arrivals[old] = append(events.arrivals[old], rename)
		}
	}
	return events
}

func (e *pathEvents) add(lives []domain.SyncEvent) {
	for _, event := range lives {
		e.arrivals[event.FilePath] = append(e.arrivals[event.FilePath], event)
	}
	for _, events := range e.arrivals {
		slices.SortFunc(events, func(a, b domain.SyncEvent) int {
			return int(min(max(a.ID-b.ID, -1), 1))
		})
	}
}

func (e *pathEvents) names(path string) []string {
	names := []string{path}
	e.walk(path, func(event domain.SyncEvent) {
		if event.EventType == domain.EventFileRenamed {
			names = append(names, oldPath(event))
		}
	})
	return names
}

func (e *pathEvents) walk(path string, visit func(domain.SyncEvent)) {
	before := int64(math.MaxInt64)
	for {
		next := ""
		events := e.arrivals[path]
		for i := len(events) - 1; i >= 0; i-- {
			event := events[i]
			if event.ID >= before {
				continue
			}
			if event.EventType == domain.EventFileRenamed {
				if event.FilePath != path {
					return
				}
				visit(event)
				next, before = oldPath(event), event.ID
				break
			}
			visit(event)
		}
		if next == "" {
			return
		}
		path = next
	}
}

func oldPath(rename domain.SyncEvent) string {
	old, _ := rename.Metadata["old_path"].(string)
	return old
}

func describeChange(file domain.FileLatest, versions []domain.FileVersion, events *pathEvents, agentID uuid.UUID) domain.AgentChange {
	change := domain.AgentChange{
		FilePath: file.FilePath, Version: file.CurrentVersion, Deleted: file.Deleted,
		DeletedByAgent: file.Deleted && file.LastDeviceID == agentID,
	}
	if change.DeletedByAgent {
		change.ChangedAt = file.UpdatedAt
	}
	texts := make(map[int]bool, len(versions))
	for _, version := range versions {
		texts[version.Version] = true
	}

	known := make(map[int]domain.EventType)
	follows := true
	events.walk(file.FilePath, func(event domain.SyncEvent) {
		known[event.Version] = event.EventType
		byAgent := event.DeviceID == agentID
		switch event.EventType {
		case domain.EventFileRenamed:
			if follows = follows && byAgent; follows {
				change.MovedFrom = oldPath(event)
				change.ChangedAt = latest(change.ChangedAt, event.CreatedAt)
			}
		case domain.EventFileDeleted:
			follows = follows && byAgent
		case domain.EventFileCreated:
			follows = follows && !texts[event.Version]
		}
	})
	if change.MovedFrom == file.FilePath {
		change.MovedFrom = ""
	}

	change.Runs = agentRuns(versions, known, agentID)
	for _, version := range versions {
		if version.DeviceID == agentID {
			change.ChangedAt = latest(change.ChangedAt, version.CreatedAt)
		}
	}
	return change
}

func agentRuns(versions []domain.FileVersion, known map[int]domain.EventType, agentID uuid.UUID) []domain.AgentRun {
	var runs []domain.AgentRun
	continues := false
	for i, version := range versions {
		if version.DeviceID != agentID {
			continues = false
			continue
		}
		before := 0
		if i > 0 {
			before = versions[i-1].Version
		}
		start := startOf(version, before, known)
		if continues && start == domain.RunStartChanged {
			runs[len(runs)-1].LastVersion = version.Version
			continue
		}
		if start == domain.RunStartChanged && versions[i-1].Purged {
			start = domain.RunStartUnknown
		}
		run := domain.AgentRun{Start: start, FirstVersion: version.Version, LastVersion: version.Version}
		if start == domain.RunStartChanged {
			run.BeforeVersion = before
		}
		runs = append(runs, run)
		continues = true
	}
	for _, version := range versions {
		for i := range runs {
			if version.Purged && runs[i].LastVersion == version.Version {
				runs[i].Start, runs[i].BeforeVersion = domain.RunStartUnknown, 0
			}
		}
	}
	slices.Reverse(runs)
	return runs
}

func startOf(version domain.FileVersion, before int, known map[int]domain.EventType) domain.RunStart {
	if version.Version == 1 || known[version.Version] == domain.EventFileCreated {
		return domain.RunStartCreated
	}
	if before == 0 {
		return domain.RunStartUnknown
	}
	for missing := before + 1; missing < version.Version; missing++ {
		if _, ok := known[missing]; !ok {
			return domain.RunStartUnknown
		}
	}
	return domain.RunStartChanged
}

func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
