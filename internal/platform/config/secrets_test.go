package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeSecret(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestSecretFileSetsTheVariable(t *testing.T) {
	t.Setenv("PITAYA_DATABASE_URL", "")
	require.NoError(t, os.Unsetenv("PITAYA_DATABASE_URL"))
	t.Setenv("PITAYA_DATABASE_URL_FILE", writeSecret(t, "postgres://from-file\n"))
	require.NoError(t, expandSecretFiles(os.LookupEnv, os.Setenv))
	assert.Equal(t, "postgres://from-file", os.Getenv("PITAYA_DATABASE_URL"))
}

func TestSecretFileKeepsInnerWhitespaceAndTrimsOneLineEnding(t *testing.T) {
	t.Setenv("PITAYA_MAIL_PASSWORD_FILE", writeSecret(t, "a b\r\n"))
	require.NoError(t, expandSecretFiles(os.LookupEnv, os.Setenv))
	assert.Equal(t, "a b", os.Getenv("PITAYA_MAIL_PASSWORD"))
}

func TestSecretValueAndFileTogetherFail(t *testing.T) {
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "direct")
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET_FILE", writeSecret(t, "from-file"))
	err := expandSecretFiles(os.LookupEnv, os.Setenv)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "PITAYA_AUTH_ACCESS_TOKEN_SECRET and PITAYA_AUTH_ACCESS_TOKEN_SECRET_FILE are both set")
}

func TestSecretFileMissingFails(t *testing.T) {
	t.Setenv("PITAYA_STORAGE_SECRET_KEY_FILE", filepath.Join(t.TempDir(), "absent"))
	err := expandSecretFiles(os.LookupEnv, os.Setenv)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading PITAYA_STORAGE_SECRET_KEY_FILE")
}

func TestSecretFileEmptyFails(t *testing.T) {
	t.Setenv("PITAYA_STORAGE_ACCESS_KEY_FILE", writeSecret(t, "\n"))
	err := expandSecretFiles(os.LookupEnv, os.Setenv)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is empty")
}

func TestLoadReadsSecretsFromFiles(t *testing.T) {
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET_FILE", writeSecret(t, "file-secret-that-is-at-least-32-characters\n"))
	t.Setenv("PITAYA_SERVER_ENV", "development")
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, "file-secret-that-is-at-least-32-characters", cfg.Auth.AccessTokenSecret)
}
