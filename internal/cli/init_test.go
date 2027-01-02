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
	assert.NotContains(t, text, "PITAYA_AUTH_ACCESS_TOKEN_SECRET=\n")

	stderr.Reset()
	code = initCommand([]string{"--public-url", "https://sync.example.com"}, strings.NewReader(""), &stdout, &stderr)
	assert.Equal(t, 2, code)
	assert.Contains(t, stderr.String(), "--update")

	require.NoError(t, os.WriteFile("compose.yml", []byte("old"), 0o600))
	code = initCommand([]string{"--update"}, strings.NewReader(""), &stdout, &stderr)
	require.Equal(t, 0, code, stderr.String())
	kept, err := os.ReadFile(".env")
	require.NoError(t, err)
	assert.Equal(t, text, string(kept))
	compose, err := os.ReadFile("compose.yml")
	require.NoError(t, err)
	assert.Contains(t, string(compose), "ghcr.io/pitaya-md/sync")

	code = initCommand([]string{"--public-url", "https://sync.example.com", "--force"}, strings.NewReader(""), &stdout, &stderr)
	assert.Equal(t, 0, code)
}

func TestTheAddressDecidesWhoProvidesHTTPS(t *testing.T) {
	for _, tt := range []struct {
		address     string
		behindProxy bool
		want        access
	}{
		{"https://sync.example.com/", false, access{"https://sync.example.com", "https", "hops:1", "127.0.0.1:0"}},
		{"https://sync.example.com", true, access{"https://sync.example.com", "", "hops:1", "127.0.0.1:8080"}},
		{"http://192.168.1.10:8080", false, access{"http://192.168.1.10:8080", "", "none", "0.0.0.0:8080"}},
		{"http://nas.local", false, access{"http://nas.local", "", "none", "0.0.0.0:80"}},
	} {
		got, err := accessFor(tt.address, tt.behindProxy)
		require.NoError(t, err, tt.address)
		assert.Equal(t, tt.want, got)
	}
	for _, refused := range []string{"sync.example.com", "ftp://x", "http://localhost:8080", "https://nas.local", "https://sync.example.com:8443", "https://sync.example.com/notes"} {
		_, err := accessFor(refused, false)
		assert.Error(t, err, refused)
	}
}
