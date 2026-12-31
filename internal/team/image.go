package team

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"strings"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

func (s *Service) SetImage(ctx context.Context, actorID, teamID uuid.UUID, image io.Reader) (*Info, error) {
	if err := s.RequireManager(ctx, teamID, actorID); err != nil {
		return nil, err
	}
	if s.images == nil || s.blobs == nil {
		return nil, domain.ErrInvalidInput
	}
	team, err := s.teams.GetByID(ctx, teamID)
	if err != nil {
		return nil, err
	}
	encoded, err := s.images.Process(image)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(encoded)
	key := domain.TeamImageKeyPrefix + teamID.String() + "/" + hex.EncodeToString(sum[:8]) + ".jpg"
	if key == team.ImageKey {
		return s.Get(ctx, actorID, teamID)
	}
	if err := s.checkImageQuota(ctx, team, int64(len(encoded))); err != nil {
		return nil, err
	}
	if _, err := s.blobs.Upload(ctx, key, bytes.NewReader(encoded), int64(len(encoded)), "image/jpeg"); err != nil {
		return nil, err
	}
	previous := team.ImageKey
	if err := s.teams.UpdateImage(ctx, teamID, key, int64(len(encoded))); err != nil {
		_ = s.blobs.Delete(context.WithoutCancel(ctx), key)
		return nil, err
	}
	s.releaseBlob(ctx, previous)
	s.Changed(ctx, teamID)
	return s.Get(ctx, actorID, teamID)
}

func (s *Service) DeleteImage(ctx context.Context, actorID, teamID uuid.UUID) error {
	if err := s.RequireManager(ctx, teamID, actorID); err != nil {
		return err
	}
	team, err := s.teams.GetByID(ctx, teamID)
	if err != nil {
		return err
	}
	if team.ImageKey == "" {
		return nil
	}
	previous := team.ImageKey
	if err := s.teams.UpdateImage(ctx, teamID, "", 0); err != nil {
		return err
	}
	s.releaseBlob(ctx, previous)
	s.Changed(ctx, teamID)
	return nil
}

func (s *Service) OpenImage(ctx context.Context, teamID uuid.UUID, file string) (io.ReadCloser, error) {
	if !validImageFile(file) {
		return nil, domain.ErrNotFound
	}
	team, err := s.teams.GetByID(ctx, teamID)
	if err != nil {
		return nil, err
	}
	want := domain.TeamImageKeyPrefix + teamID.String() + "/" + file
	if team.ImageKey != want {
		return nil, domain.ErrNotFound
	}
	return s.blobs.Download(ctx, want)
}

func (s *Service) checkImageQuota(ctx context.Context, team *domain.Team, nextBytes int64) error {
	if s.ownerStorageLimit == nil || s.vaults == nil {
		return nil
	}
	limit, err := s.ownerStorageLimit(ctx, team.OwnerID)
	if err != nil {
		return err
	}
	if limit <= 0 {
		return nil
	}
	used, err := s.vaults.SumOwnedStorage(ctx, team.OwnerID)
	if err != nil {
		return err
	}
	if used-team.ImageBytes+nextBytes > limit {
		return domain.ErrQuotaExceeded
	}
	return nil
}

func (s *Service) releaseBlob(ctx context.Context, key string) {
	if key == "" {
		return
	}
	if s.blobQueue != nil && s.blobQueue.EnqueueDeletion(ctx, key) == nil {
		return
	}
	if s.blobs != nil {
		_ = s.blobs.Delete(context.WithoutCancel(ctx), key)
	}
}

func validImageFile(file string) bool {
	name, ok := strings.CutSuffix(file, ".jpg")
	if !ok || len(name) != 16 {
		return false
	}
	_, err := hex.DecodeString(name)
	return err == nil
}
