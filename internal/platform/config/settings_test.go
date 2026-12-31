package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func settingNamed(t *testing.T, settings []Setting, name string) Setting {
	t.Helper()
	for _, setting := range settings {
		if setting.Name == name {
			return setting
		}
	}
	t.Fatalf("missing setting %s", name)
	return Setting{}
}

func TestLoadWithSourcesReportsEnvPresetAndDefault(t *testing.T) {
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "settings-secret-that-is-at-least-32-chars")
	t.Setenv("PITAYA_DEPLOYMENT", "cluster")
	t.Setenv("PITAYA_SERVER_ENV", "development")

	_, settings, err := LoadWithSources()
	require.NoError(t, err)

	secret := settingNamed(t, settings, "PITAYA_AUTH_ACCESS_TOKEN_SECRET")
	assert.Equal(t, "***", secret.Value)
	assert.Equal(t, "env", secret.Source)

	pool := settingNamed(t, settings, "PITAYA_DATABASE_MAX_CONNS")
	assert.Equal(t, "10", pool.Value)
	assert.Equal(t, "preset:cluster", pool.Source)

	issuer := settingNamed(t, settings, "PITAYA_AUTH_ISSUER")
	assert.Equal(t, "pitaya-sync", issuer.Value)
	assert.Equal(t, "default", issuer.Source)
}

func TestLoadWithSourcesReportsFileSource(t *testing.T) {
	t.Setenv("PITAYA_DATABASE_URL", "")
	require.NoError(t, os.Unsetenv("PITAYA_DATABASE_URL"))
	t.Setenv("PITAYA_DATABASE_URL_FILE", writeSecret(t, "postgres://pitaya:pitaya@localhost:5432/pitaya_sync?sslmode=disable\n"))
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "settings-secret-that-is-at-least-32-chars")
	t.Setenv("PITAYA_SERVER_ENV", "development")

	_, settings, err := LoadWithSources()
	require.NoError(t, err)
	database := settingNamed(t, settings, "PITAYA_DATABASE_URL")
	assert.Equal(t, "file", database.Source)
	assert.Equal(t, "***", database.Value)
}
