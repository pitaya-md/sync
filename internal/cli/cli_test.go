package cli

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigCheckPrintsOK(t *testing.T) {
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "cli-secret-that-is-at-least-32-characters")
	t.Setenv("PITAYA_SERVER_ENV", "development")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"config", "--check"}, &stdout, &stderr)
	require.Equal(t, 0, code, stderr.String())
	assert.Equal(t, "ok\n", stdout.String())
}

func TestConfigJSONRedactsSecret(t *testing.T) {
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "cli-secret-that-is-at-least-32-characters")
	t.Setenv("PITAYA_SERVER_ENV", "development")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"config", "--json"}, &stdout, &stderr)
	require.Equal(t, 0, code, stderr.String())
	assert.Contains(t, stdout.String(), `"name":"PITAYA_AUTH_ACCESS_TOKEN_SECRET"`)
	assert.Contains(t, stdout.String(), `"value":"***"`)
	assert.NotContains(t, stdout.String(), "cli-secret-that-is-at-least-32-characters")
}

func TestUnknownCommandIsUsageError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"nope"}, &stdout, &stderr)
	assert.Equal(t, 2, code)
}

func TestHelpListsVaultCheck(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"help"}, &stdout, &stderr)
	require.Equal(t, 0, code, stderr.String())
	assert.Contains(t, stdout.String(), "vault-check <vault-id> [--json]")
}

func TestVaultCheckRequiresVaultID(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"vault-check"}, &stdout, &stderr)
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr.String(), "vault id")
}

func TestVaultCheckRejectsInvalidID(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"vault-check", "not-a-uuid"}, &stdout, &stderr)
	assert.Equal(t, 2, code)
}

func TestVaultCheckUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"vault-check", "--nope"}, &stdout, &stderr)
	assert.Equal(t, 2, code)
}

func TestConfigCheckInvalidSecret(t *testing.T) {
	t.Setenv("PITAYA_AUTH_ACCESS_TOKEN_SECRET", "short")
	t.Setenv("PITAYA_SERVER_ENV", "production")
	t.Setenv("PITAYA_SERVER_PUBLIC_URL", "https://sync.example.com")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"config", "--check"}, &stdout, &stderr)
	assert.Equal(t, 2, code)
	assert.NotEmpty(t, stdout.String())
}
