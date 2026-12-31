package authkey

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pitaya-md/sync/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const assets = "../pages/assets"

func TestDeriveMatchesTheApps(t *testing.T) {
	salt, err := base64.StdEncoding.DecodeString("Bb+NwVnrjFmxnYYnNCbonA==")
	require.NoError(t, err)
	key, err := Derive("correct horse batería 🔋", salt)
	require.NoError(t, err)
	assert.Equal(t, "FHvGhm03MobAaFRfbD1HzKC-zWMBGV3YmXjJeoZB_No", key)
	assert.Equal(t, []int{domain.KDFMemoryKiB, domain.KDFIterations, domain.KDFParallelism}, []int{memoryKiB, iterations, parallelism})
}

func TestBrowserBuildsMatchTheSource(t *testing.T) {
	gomod, err := os.ReadFile("../../../go.mod")
	require.NoError(t, err)
	if version := strings.TrimPrefix(runtime.Version(), "go"); !strings.Contains(string(gomod), "\ngo "+version+"\n") {
		t.Skipf("the files are built with the Go version of go.mod, not %s", version)
	}
	for source, served := range map[string]string{
		"./wasm":           "sign-in/authkey.wasm.gz",
		"../identity/wasm": "account/identity.wasm.gz",
	} {
		built := filepath.Join(t.TempDir(), "keys.wasm")
		build := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w -buildid=", "-o", built, source)
		build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
		output, err := build.CombinedOutput()
		require.NoError(t, err, string(output))
		want, err := os.ReadFile(built)
		require.NoError(t, err)
		assert.True(t, bytes.Equal(want, gunzip(t, filepath.Join(assets, served))), "%s: run make browser-keys", served)
	}

	support, err := os.ReadFile(filepath.Join(runtime.GOROOT(), "lib/wasm/wasm_exec.js"))
	require.NoError(t, err)
	served, err := os.ReadFile(filepath.Join(assets, "sign-in/wasm_exec.js"))
	require.NoError(t, err)
	assert.True(t, bytes.Equal(support, served), "run make browser-keys")
}

func gunzip(t *testing.T, path string) []byte {
	t.Helper()
	file, err := os.Open(path)
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	reader, err := gzip.NewReader(file)
	require.NoError(t, err)
	content, err := io.ReadAll(reader)
	require.NoError(t, err)
	return content
}
