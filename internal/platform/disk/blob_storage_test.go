package disk

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const key = "vaults/a/blobs/b"

func upload(t *testing.T, storage *BlobStorage, content string) {
	t.Helper()
	_, err := storage.Upload(context.Background(), key, strings.NewReader(content), int64(len(content)), "")
	require.NoError(t, err)
}

func read(t *testing.T, storage *BlobStorage) string {
	t.Helper()
	body, err := storage.Download(context.Background(), key)
	require.NoError(t, err)
	defer body.Close()
	content, err := io.ReadAll(body)
	require.NoError(t, err)
	return string(content)
}

func TestABlobSurvivesARestartAndGoesAwayWhenDeleted(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	first, err := NewBlobStorage(dir)
	require.NoError(t, err)
	upload(t, first, "encrypted")

	second, err := NewBlobStorage(dir)
	require.NoError(t, err)
	assert.Equal(t, "encrypted", read(t, second))

	require.NoError(t, second.Delete(ctx, key))
	require.NoError(t, second.Delete(ctx, key))
	_, err = second.Download(ctx, key)
	assert.ErrorIs(t, err, domain.ErrNotFound)
	found, err := second.Exists(ctx, key)
	require.NoError(t, err)
	assert.False(t, found)
}

func TestAnUploadThatStopsHalfwayKeepsTheStoredBlob(t *testing.T) {
	dir := t.TempDir()
	storage, err := NewBlobStorage(dir)
	require.NoError(t, err)
	upload(t, storage, "encrypted")

	_, err = storage.Upload(context.Background(), key, strings.NewReader("half"), 10, "")
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	assert.Equal(t, "encrypted", read(t, storage))
	left, err := os.ReadDir(filepath.Join(dir, unfinishedDir))
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestAKeyNeverLeavesTheFolder(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	outside := filepath.Join(dir, "outside")
	require.NoError(t, os.WriteFile(outside, []byte("private"), 0o600))
	storage, err := NewBlobStorage(filepath.Join(dir, "blobs"))
	require.NoError(t, err)

	_, err = storage.Download(ctx, "../outside")
	require.Error(t, err)
	_, err = storage.Upload(ctx, "../outside", strings.NewReader("x"), 1, "")
	require.Error(t, err)
	require.Error(t, storage.Delete(ctx, "../outside"))
	content, err := os.ReadFile(outside)
	require.NoError(t, err)
	assert.Equal(t, "private", string(content))
}

func TestOnlyAbandonedUploadsAreRemoved(t *testing.T) {
	dir := t.TempDir()
	_, err := NewBlobStorage(dir)
	require.NoError(t, err)
	running := filepath.Join(dir, unfinishedDir, "running")
	abandoned := filepath.Join(dir, unfinishedDir, "abandoned")
	require.NoError(t, os.WriteFile(running, nil, 0o600))
	require.NoError(t, os.WriteFile(abandoned, nil, 0o600))
	old := time.Now().Add(-2 * unfinishedMaxAge)
	require.NoError(t, os.Chtimes(abandoned, old, old))

	_, err = NewBlobStorage(dir)
	require.NoError(t, err)
	assert.FileExists(t, running)
	assert.NoFileExists(t, abandoned)
}
