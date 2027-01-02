package disk

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
)

const (
	unfinishedDir    = ".unfinished"
	unfinishedMaxAge = 24 * time.Hour
)

type BlobStorage struct {
	root *os.Root
}

func NewBlobStorage(dir string) (*BlobStorage, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("creating storage folder: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("opening storage folder: %w", err)
	}
	storage := &BlobStorage{root: root}
	if err := storage.prepare(); err != nil {
		root.Close()
		return nil, fmt.Errorf("writing in storage folder %s: %w", dir, err)
	}
	return storage, nil
}

func (s *BlobStorage) prepare() error {
	if err := s.root.MkdirAll(unfinishedDir, 0o700); err != nil {
		return err
	}
	probe := path.Join(unfinishedDir, uuid.NewString())
	if err := s.root.WriteFile(probe, nil, 0o600); err != nil {
		return err
	}
	if err := s.root.Remove(probe); err != nil {
		return err
	}
	return s.removeAbandoned()
}

func (s *BlobStorage) removeAbandoned() error {
	entries, err := fs.ReadDir(s.root.FS(), unfinishedDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if time.Since(info.ModTime()) < unfinishedMaxAge {
			continue
		}
		if err := s.remove(path.Join(unfinishedDir, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func (s *BlobStorage) Check(_ context.Context) error {
	if _, err := s.root.Stat(unfinishedDir); err != nil {
		return fmt.Errorf("checking storage folder: %w", err)
	}
	return nil
}

func (s *BlobStorage) Upload(_ context.Context, key string, reader io.Reader, size int64, _ string) (int64, error) {
	if size < 0 {
		return 0, fmt.Errorf("blob upload requires a known size")
	}
	unfinished := path.Join(unfinishedDir, uuid.NewString())
	if err := s.write(unfinished, reader, size); err != nil {
		return 0, errors.Join(storageError(err), s.remove(unfinished))
	}
	if err := s.publish(unfinished, key); err != nil {
		return 0, errors.Join(storageError(err), s.remove(unfinished))
	}
	return size, nil
}

func storageError(err error) error {
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) {
		return fmt.Errorf("%w: %w", domain.ErrStorageFull, err)
	}
	return err
}

func (s *BlobStorage) write(name string, reader io.Reader, size int64) error {
	file, err := s.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.CopyN(file, reader, size); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return errors.Join(err, file.Close())
	}
	return errors.Join(file.Sync(), file.Close())
}

func (s *BlobStorage) publish(unfinished, key string) error {
	folder := path.Dir(key)
	if err := s.root.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	if err := s.root.Rename(unfinished, key); err != nil {
		return err
	}
	for ; ; folder = path.Dir(folder) {
		if err := s.syncFolder(folder); err != nil {
			return err
		}
		if folder == "." {
			return nil
		}
	}
}

func (s *BlobStorage) syncFolder(name string) error {
	folder, err := s.root.Open(name)
	if err != nil {
		return err
	}
	return errors.Join(folder.Sync(), folder.Close())
}

func (s *BlobStorage) Download(_ context.Context, key string) (io.ReadCloser, error) {
	file, err := s.root.Open(key)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return file, nil
}

func (s *BlobStorage) Delete(_ context.Context, key string) error {
	return s.remove(key)
}

func (s *BlobStorage) remove(name string) error {
	if err := s.root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (s *BlobStorage) Exists(_ context.Context, key string) (bool, error) {
	_, err := s.root.Stat(key)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
