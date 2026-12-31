package server_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/pitaya-md/sync/internal/platform/telemetry"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestMetricsRouteIsGone(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	rec := stack.do(http.MethodGet, "/metrics", nil, nil)
	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestLoginFailureIncrementsAuthMetric(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	meterProvider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	otel.SetMeterProvider(meterProvider)
	telemetry.BindInstruments()
	t.Cleanup(func() { _ = meterProvider.Shutdown(context.Background()) })

	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	rec := stack.json(http.MethodPost, "/auth/v1/login", map[string]string{
		"email": "missing@example.com", "password": "password123",
		"device_id": "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "device_name": "Test", "device_type": "desktop",
	}, nil)
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	var collected metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &collected))
	require.True(t, counterPositive(collected, "pitaya_auth_attempts_total"))
}

func TestRateLimitIncrementsLimitMetric(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	meterProvider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	otel.SetMeterProvider(meterProvider)
	telemetry.BindInstruments()
	t.Cleanup(func() { _ = meterProvider.Shutdown(context.Background()) })

	stack := newProtectedStack(t, map[string]string{
		"PITAYA_PROTECTION":                     "standard",
		"PITAYA_RATE_LIMIT_REQUESTS_PER_SECOND": "1",
		"PITAYA_RATE_LIMIT_BURST":               "1",
	})
	_ = stack.do(http.MethodGet, "/health", nil, nil)
	limited := false
	for i := 0; i < 8; i++ {
		rec := stack.do(http.MethodGet, "/health", nil, nil)
		if rec.Code == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	require.True(t, limited)

	var collected metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &collected))
	require.True(t, counterPositive(collected, "pitaya_limit_rejections_total"))
}

func counterPositive(collected metricdata.ResourceMetrics, name string) bool {
	for _, scope := range collected.ScopeMetrics {
		for _, metric := range scope.Metrics {
			if metric.Name != name {
				continue
			}
			sum, ok := metric.Data.(metricdata.Sum[int64])
			if !ok {
				return false
			}
			for _, point := range sum.DataPoints {
				if point.Value > 0 {
					return true
				}
			}
		}
	}
	return false
}
