package s3

import (
	"context"
	"errors"
	"testing"

	"github.com/minio/minio-go/v7"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBucketCreatedElsewhereIsNotAFailure(t *testing.T) {
	assert.True(t, bucketCreatedElsewhere(minio.ErrorResponse{Code: "BucketAlreadyOwnedByYou"}))
	assert.True(t, bucketCreatedElsewhere(minio.ErrorResponse{Code: "BucketAlreadyExists"}))
	assert.False(t, bucketCreatedElsewhere(minio.ErrorResponse{Code: "AccessDenied"}))
	assert.False(t, bucketCreatedElsewhere(errors.New("network")))
}

func TestAcquireLimitsConcurrentRequests(t *testing.T) {
	storage := &BlobStorage{slots: make(chan struct{}, 1)}
	release, err := storage.acquire(context.Background())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = storage.acquire(ctx)
	assert.ErrorIs(t, err, context.Canceled)

	release()
	release()
	again, err := storage.acquire(context.Background())
	require.NoError(t, err)
	again()
}

func TestAcquireWithoutLimitNeverBlocks(t *testing.T) {
	storage := &BlobStorage{}
	for range 100 {
		release, err := storage.acquire(context.Background())
		require.NoError(t, err)
		release()
	}
}
