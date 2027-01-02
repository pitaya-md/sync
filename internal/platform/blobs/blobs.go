package blobs

import (
	"context"
	"io"

	"github.com/pitaya-md/sync/internal/platform/config"
	"github.com/pitaya-md/sync/internal/platform/disk"
	"github.com/pitaya-md/sync/internal/platform/s3"
)

type Storage interface {
	Check(ctx context.Context) error
	Upload(ctx context.Context, key string, reader io.Reader, size int64, contentType string) (int64, error)
	Download(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
}

func Open(ctx context.Context, cfg config.S3Config) (Storage, error) {
	if cfg.Backend == config.StorageDisk {
		return disk.NewBlobStorage(cfg.Path)
	}
	return s3.NewBlobStorage(ctx, cfg)
}
