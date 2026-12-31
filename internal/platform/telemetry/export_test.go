package telemetry

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExportDisabledWithoutEndpoint(t *testing.T) {
	t.Setenv("OTEL_SDK_DISABLED", "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", "")
	require.False(t, ExportEnabled())

	provider, err := Start(t.Context(), Options{ServiceVersion: "test", Environment: "development", Deployment: "single"})
	require.NoError(t, err)
	require.False(t, provider.Enabled())
	require.NoError(t, provider.Shutdown(t.Context()))
}

func TestExportDisabledBySDKFlag(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_SDK_DISABLED", "true")
	require.False(t, ExportEnabled())
}
