package account

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

func (s *Service) SetAvatar(ctx context.Context, userID uuid.UUID, image io.Reader) (*domain.User, error) {
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	encoded, err := s.avatars.Process(image)
	if err != nil {
		return nil, err
	}

	sum := sha256.Sum256(encoded)
	key := domain.AvatarKeyPrefix + userID.String() + "/" + hex.EncodeToString(sum[:8]) + ".jpg"
	if key == user.AvatarKey {
		return user, nil
	}

	if _, err := s.blobs.Upload(ctx, key, bytes.NewReader(encoded), int64(len(encoded)), "image/jpeg"); err != nil {
		return nil, err
	}

	user, previous, err := s.replaceAvatar(ctx, userID, key)
	if err != nil {
		if !errors.Is(err, domain.ErrCommitUncertain) {
			_ = s.blobs.Delete(context.WithoutCancel(ctx), key)
		}
		return nil, err
	}
	if previous != key {
		s.releaseBlob(ctx, previous)
	}
	return user, nil
}

func (s *Service) DeleteAvatar(ctx context.Context, userID uuid.UUID) error {
	_, previous, err := s.replaceAvatar(ctx, userID, "")
	if err != nil {
		return err
	}
	if previous != "" {
		s.releaseBlob(ctx, previous)
	}
	return nil
}

func (s *Service) replaceAvatar(ctx context.Context, userID uuid.UUID, key string) (*domain.User, string, error) {
	var previous string
	user, err := s.users.Edit(ctx, userID, func(user *domain.User) error {
		previous = user.AvatarKey
		user.AvatarKey = key
		return nil
	})
	return user, previous, err
}

func (s *Service) OpenAvatar(ctx context.Context, userID uuid.UUID, file string) (io.ReadCloser, error) {
	if !validAvatarFile(file) {
		return nil, domain.ErrNotFound
	}
	return s.blobs.Download(ctx, domain.AvatarKeyPrefix+userID.String()+"/"+file)
}

func validAvatarFile(file string) bool {
	name, ok := strings.CutSuffix(file, ".jpg")
	if !ok || len(name) != 16 {
		return false
	}
	_, err := hex.DecodeString(name)
	return err == nil
}
