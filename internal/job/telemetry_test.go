package job

import (
	"context"
	"testing"

	"github.com/pitaya-md/sync/internal/platform/telemetry"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestCleanerRecordsJobMetric(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	meterProvider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	otel.SetMeterProvider(meterProvider)
	telemetry.BindInstruments()
	t.Cleanup(func() { _ = meterProvider.Shutdown(context.Background()) })

	cleaner := NewCleaner(CleanerConfig{
		Tasks: []CleanupTask{{
			Name: "refresh_tokens",
			Run:  func(context.Context) (int64, error) { return 2, nil },
		}},
	})
	cleaner.RunOnce(context.Background())

	var collected metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &collected))
	found := false
	for _, scope := range collected.ScopeMetrics {
		for _, metric := range scope.Metrics {
			if metric.Name == "pitaya_job_runs_total" {
				found = true
			}
		}
	}
	require.True(t, found)
}
