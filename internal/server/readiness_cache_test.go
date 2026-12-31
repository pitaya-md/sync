package server_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pitaya-md/sync/internal/platform/fake"
	"github.com/pitaya-md/sync/internal/server"
	"github.com/stretchr/testify/assert"
)

type flakyStorage struct {
	*fake.BlobStorage
	down bool
}

func (s *flakyStorage) Check(ctx context.Context) error {
	if s.down {
		return errors.New("storage down")
	}
	return s.BlobStorage.Check(ctx)
}

func (s *flakyStorage) Upload(ctx context.Context, key string, reader io.Reader, size int64, contentType string) (int64, error) {
	return s.BlobStorage.Upload(ctx, key, reader, size, contentType)
}

func TestReadinessReportsStorageFailureAfterReady(t *testing.T) {
	storage := &flakyStorage{BlobStorage: fake.NewBlobStorage()}
	handler := server.NewReadinessHandler(nil, storage, nil)

	rec := httptest.NewRecorder()
	handler.Check(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))
	assert.Equal(t, http.StatusOK, rec.Code)

	storage.down = true
	rec = httptest.NewRecorder()
	handler.Check(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
}
