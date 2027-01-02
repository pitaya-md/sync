package doctor

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pitaya-md/sync/internal/platform/config"
	"github.com/pitaya-md/sync/internal/platform/vaultkey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExposureWarnsOnOpenPublicRegistration(t *testing.T) {
	cfg := &config.Config{}
	cfg.Server.PublicURL = "https://sync.example.com"
	cfg.Auth.RegistrationMode = "open"
	cfg.Protection.Level = config.ProtectionStandard
	result := checkExposure(context.Background(), cfg)
	assert.Equal(t, StatusWarn, result.Status)
}

func TestExposureAcceptsLocalURL(t *testing.T) {
	cfg := &config.Config{}
	cfg.Server.PublicURL = "http://localhost:8080"
	cfg.Auth.RegistrationMode = "open"
	cfg.Protection.Level = config.ProtectionOff
	result := checkExposure(context.Background(), cfg)
	assert.Equal(t, StatusOK, result.Status)
}

func TestFailedDetectsFailStatus(t *testing.T) {
	assert.True(t, Failed([]Result{{Status: StatusOK}, {Status: StatusFail}}))
	assert.False(t, Failed([]Result{{Status: StatusWarn}}))
}

func TestVaultKeyTellsAnotherSecret(t *testing.T) {
	first, second := make([]byte, 32), append(make([]byte, 31), 1)
	key, err := vaultkey.New()
	require.NoError(t, err)
	sealed, err := vaultkey.Seal(first, key)
	require.NoError(t, err)
	assert.Equal(t, StatusOK, vaultKeyResult(first, [][]byte{sealed}).Status)
	assert.Equal(t, StatusFail, vaultKeyResult(second, [][]byte{sealed}).Status)
}

func TestPublicURLMustReachThisServer(t *testing.T) {
	for _, tt := range []struct{ name, answer, status string }{
		{"this server", `{"product":"pitaya-sync","version":"1.0.0"}`, StatusOK},
		{"an older server", `{"product":"pitaya-sync","version":"0.9.0"}`, StatusFail},
		{"another program", `<html>Welcome to nginx</html>`, StatusFail},
	} {
		t.Run(tt.name, func(t *testing.T) {
			public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, tt.answer)
			}))
			defer public.Close()
			cfg := &config.Config{}
			cfg.Server.PublicURL = public.URL
			assert.Equal(t, tt.status, publicURLCheck("1.0.0")(context.Background(), cfg).Status)
		})
	}
}
