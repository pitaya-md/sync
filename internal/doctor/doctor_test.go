package doctor

import (
	"context"
	"testing"

	"github.com/pitaya-md/sync/internal/platform/config"
	"github.com/stretchr/testify/assert"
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
