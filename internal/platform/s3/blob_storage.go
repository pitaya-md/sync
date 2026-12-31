package s3

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/pitaya-md/sync/internal/platform/config"
	"github.com/pitaya-md/sync/internal/platform/telemetry"
	"go.opentelemetry.io/otel/trace"
)

type BlobStorage struct {
	client *minio.Client
	bucket string
	slots  chan struct{}
}

func NewBlobStorage(ctx context.Context, cfg config.S3Config) (*BlobStorage, error) {
	client, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.UseSSL,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("creating minio client: %w", err)
	}

	exists, err := client.BucketExists(ctx, cfg.Bucket)
	if err != nil {
		return nil, fmt.Errorf("checking bucket existence: %w", err)
	}
	if !exists {
		if !cfg.CreateBucket {
			return nil, fmt.Errorf("bucket %q does not exist", cfg.Bucket)
		}
		if err := client.MakeBucket(ctx, cfg.Bucket, minio.MakeBucketOptions{Region: cfg.Region}); err != nil && !bucketCreatedElsewhere(err) {
			return nil, fmt.Errorf("creating bucket: %w", err)
		}
	}

	storage := &BlobStorage{
		client: client,
		bucket: cfg.Bucket,
	}
	if cfg.MaxConcurrentRequests > 0 {
		storage.slots = make(chan struct{}, cfg.MaxConcurrentRequests)
	}
	return storage, nil
}

func bucketCreatedElsewhere(err error) bool {
	switch minio.ToErrorResponse(err).Code {
	case "BucketAlreadyOwnedByYou", "BucketAlreadyExists":
		return true
	}
	return false
}

func (s *BlobStorage) acquire(ctx context.Context) (func(), error) {
	if s.slots == nil {
		return func() {}, nil
	}
	select {
	case s.slots <- struct{}{}:
		var once sync.Once
		return func() { once.Do(func() { <-s.slots }) }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *BlobStorage) Check(ctx context.Context) (err error) {
	ctx, span := telemetry.StartSpan(ctx, "s3.check", trace.WithSpanKind(trace.SpanKindClient))
	defer func() { telemetry.End(span, err) }()
	release, err := s.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("checking bucket existence: %w", err)
	}
	if !exists {
		return fmt.Errorf("bucket %q does not exist", s.bucket)
	}
	return nil
}

const uploadPartSize = 8 << 20

func (s *BlobStorage) Upload(ctx context.Context, key string, reader io.Reader, size int64, contentType string) (uploaded int64, err error) {
	ctx, span := telemetry.StartSpan(ctx, "s3.upload", trace.WithSpanKind(trace.SpanKindClient))
	defer func() { telemetry.End(span, err) }()
	if size < 0 {
		return 0, fmt.Errorf("blob upload requires a known size")
	}
	release, err := s.acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	opts := minio.PutObjectOptions{ContentType: contentType, PartSize: uploadPartSize}
	info, err := s.client.PutObject(ctx, s.bucket, key, io.LimitReader(reader, size), size, opts)
	if err != nil {
		return 0, err
	}
	return info.Size, nil
}

func (s *BlobStorage) Download(ctx context.Context, key string) (reader io.ReadCloser, err error) {
	ctx, span := telemetry.StartSpan(ctx, "s3.download", trace.WithSpanKind(trace.SpanKindClient))
	defer func() { telemetry.End(span, err) }()
	release, err := s.acquire(ctx)
	if err != nil {
		return nil, err
	}
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		release()
		return nil, err
	}

	checked := &checkedReader{obj: obj, release: release}
	if err := checked.check(); err != nil {
		checked.Close()
		return nil, err
	}
	return checked, nil
}

type checkedReader struct {
	obj     *minio.Object
	release func()
	checked bool
	pending []byte
	err     error
}

func (r *checkedReader) check() error {
	if r.checked {
		return nil
	}
	r.checked = true
	buf := make([]byte, 32*1024)
	n, err := r.obj.Read(buf)
	r.pending = buf[:n]
	if err != nil && err != io.EOF {
		r.err = mapObjectError(err)
		return r.err
	}
	if err == io.EOF {
		r.err = io.EOF
	}
	return nil
}

func (r *checkedReader) Read(p []byte) (int, error) {
	if err := r.check(); err != nil {
		return 0, err
	}
	if len(r.pending) > 0 {
		n := copy(p, r.pending)
		r.pending = r.pending[n:]
		return n, nil
	}
	if r.err != nil {
		return 0, r.err
	}
	n, err := r.obj.Read(p)
	if err != nil && err != io.EOF {
		err = mapObjectError(err)
	}
	return n, err
}

func (r *checkedReader) Close() error {
	err := r.obj.Close()
	r.release()
	return err
}

func mapObjectError(err error) error {
	if minio.ToErrorResponse(err).Code == "NoSuchKey" {
		return domain.ErrNotFound
	}
	return err
}

func (s *BlobStorage) Delete(ctx context.Context, key string) (err error) {
	ctx, span := telemetry.StartSpan(ctx, "s3.delete", trace.WithSpanKind(trace.SpanKindClient))
	defer func() { telemetry.End(span, err) }()
	release, err := s.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

func (s *BlobStorage) Exists(ctx context.Context, key string) (found bool, err error) {
	ctx, span := telemetry.StartSpan(ctx, "s3.exists", trace.WithSpanKind(trace.SpanKindClient))
	defer func() { telemetry.End(span, err) }()
	release, err := s.acquire(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	_, err = s.client.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		resp := minio.ToErrorResponse(err)
		if resp.Code == "NoSuchKey" {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
