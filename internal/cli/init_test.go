package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitWritesEnvAndRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	code := initCommand([]string{"--public-url", "https://sync.example.com"}, strings.NewReader(""), &stdout, &stderr)
	require.Equal(t, 0, code, stderr.String())
	data, err := os.ReadFile(filepath.Join(dir, ".env"))
	require.NoError(t, err)
	text := string(data)
	assert.Contains(t, text, "PITAYA_SERVER_PUBLIC_URL=https://sync.example.com")
	assert.Contains(t, text, "PITAYA_AUTH_ACCESS_TOKEN_SECRET=")
	assert.Regexp(t, `(?m)^PITAYA_VAULT_KEY_SECRET=[0-9a-f]{64}$`, text)
	assert.Contains(t, text, "POSTGRES_PASSWORD=")
	assert.Contains(t, text, "PITAYA_STORAGE_ACCESS_KEY=")
	assert.NotContains(t, text, "PITAYA_AUTH_ACCESS_TOKEN_SECRET=\n")

	stderr.Reset()
	code = initCommand([]string{"--public-url", "https://sync.example.com"}, strings.NewReader(""), &stdout, &stderr)
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr.String(), "--force")

	code = initCommand([]string{"--public-url", "https://sync.example.com", "--force"}, strings.NewReader(""), &stdout, &stderr)
	assert.Equal(t, 0, code)
}
