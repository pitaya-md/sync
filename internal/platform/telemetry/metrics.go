package telemetry

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type instruments struct {
	httpRequests       metric.Int64Counter
	httpDuration       metric.Float64Histogram
	httpReqBytes       metric.Int64Histogram
	httpRespBytes      metric.Int64Histogram
	authAttempts       metric.Int64Counter
	syncOps            metric.Int64Counter
	syncBytes          metric.Int64Histogram
	limitRejects       metric.Int64Counter
	sseDisconnects     metric.Int64Counter
	collabCloses       metric.Int64Counter
	jobRuns            metric.Int64Counter
	jobItems           metric.Int64Counter
	jobDuration        metric.Float64Histogram
	listenerReconnects metric.Int64Counter
}

var (
	instrumentOnce sync.Once
	bound          instruments
	sseActive      atomic.Int64
	collabActive   atomic.Int64
	ready          atomic.Int64
	listenerUp     atomic.Int64
	poolAcquired   atomic.Int64
	poolIdle       atomic.Int64
	poolMax        atomic.Int64
)

func BindInstruments() {
	instrumentOnce = sync.Once{}
	bindInstruments()
}

func bindInstruments() {
	instrumentOnce.Do(func() {
		meter := otel.Meter("pitaya-sync")
		bound.httpRequests, _ = meter.Int64Counter("pitaya_http_requests_total")
		bound.httpDuration, _ = meter.Float64Histogram("pitaya_http_request_duration_seconds", metric.WithUnit("s"))
		bound.httpReqBytes, _ = meter.Int64Histogram("pitaya_http_request_bytes", metric.WithUnit("By"))
		bound.httpRespBytes, _ = meter.Int64Histogram("pitaya_http_response_bytes", metric.WithUnit("By"))
		bound.authAttempts, _ = meter.Int64Counter("pitaya_auth_attempts_total")
		bound.syncOps, _ = meter.Int64Counter("pitaya_sync_operations_total")
		bound.syncBytes, _ = meter.Int64Histogram("pitaya_sync_bytes", metric.WithUnit("By"))
		bound.limitRejects, _ = meter.Int64Counter("pitaya_limit_rejections_total")
		bound.sseDisconnects, _ = meter.Int64Counter("pitaya_sse_disconnects_total")
		bound.collabCloses, _ = meter.Int64Counter("pitaya_collab_disconnects_total")
		bound.jobRuns, _ = meter.Int64Counter("pitaya_job_runs_total")
		bound.jobItems, _ = meter.Int64Counter("pitaya_job_items_total")
		bound.jobDuration, _ = meter.Float64Histogram("pitaya_job_duration_seconds", metric.WithUnit("s"))
		bound.listenerReconnects, _ = meter.Int64Counter("pitaya_pg_listener_reconnects_total")
		_, _ = meter.Int64ObservableGauge("pitaya_sse_active_connections", metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			o.Observe(sseActive.Load())
			return nil
		}))
		_, _ = meter.Int64ObservableGauge("pitaya_collab_active_connections", metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			o.Observe(collabActive.Load())
			return nil
		}))
		_, _ = meter.Int64ObservableGauge("pitaya_ready", metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			o.Observe(ready.Load())
			return nil
		}))
		_, _ = meter.Int64ObservableGauge("pitaya_pg_listener_connected", metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			o.Observe(listenerUp.Load())
			return nil
		}))
		_, _ = meter.Int64ObservableGauge("pitaya_db_pool_acquired", metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			o.Observe(poolAcquired.Load())
			return nil
		}))
		_, _ = meter.Int64ObservableGauge("pitaya_db_pool_idle", metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			o.Observe(poolIdle.Load())
			return nil
		}))
		_, _ = meter.Int64ObservableGauge("pitaya_db_pool_max", metric.WithInt64Callback(func(_ context.Context, o metric.Int64Observer) error {
			o.Observe(poolMax.Load())
			return nil
		}))
	})
}

func HTTPRequest(ctx context.Context, method, route string, status int, duration time.Duration, requestBytes, responseBytes int64) {
	bindInstruments()
	attrs := metric.WithAttributes(
		attribute.String("method", method),
		attribute.String("route", route),
		attribute.Int("status", status),
	)
	bound.httpRequests.Add(ctx, 1, attrs)
	routeAttrs := metric.WithAttributes(
		attribute.String("method", method),
		attribute.String("route", route),
	)
	bound.httpDuration.Record(ctx, duration.Seconds(), routeAttrs)
	if requestBytes > 0 {
		bound.httpReqBytes.Record(ctx, requestBytes, routeAttrs)
	}
	if responseBytes > 0 {
		bound.httpRespBytes.Record(ctx, responseBytes, routeAttrs)
	}
}

func AuthAttempt(ctx context.Context, operation, result string) {
	bindInstruments()
	bound.authAttempts.Add(ctx, 1, metric.WithAttributes(
		attribute.String("operation", operation),
		attribute.String("result", result),
	))
}

func SyncOperation(ctx context.Context, operation, result string, bytes int64) {
	bindInstruments()
	bound.syncOps.Add(ctx, 1, metric.WithAttributes(
		attribute.String("operation", operation),
		attribute.String("result", result),
	))
	if bytes > 0 {
		bound.syncBytes.Record(ctx, bytes, metric.WithAttributes(attribute.String("operation", operation)))
	}
}

func LimitRejection(ctx context.Context, reason string) {
	bindInstruments()
	bound.limitRejects.Add(ctx, 1, metric.WithAttributes(attribute.String("reason", reason)))
}

func SSEOpened() { sseActive.Add(1) }

func SSEClosed(ctx context.Context, reason string) {
	sseActive.Add(-1)
	bindInstruments()
	bound.sseDisconnects.Add(ctx, 1, metric.WithAttributes(attribute.String("reason", reason)))
}

func CollabOpened() { collabActive.Add(1) }

func CollabClosed(ctx context.Context, reason string) {
	collabActive.Add(-1)
	bindInstruments()
	if reason == "" {
		reason = "closed"
	}
	bound.collabCloses.Add(ctx, 1, metric.WithAttributes(attribute.String("reason", reason)))
}

func JobFinished(ctx context.Context, job, result string, items int64, duration time.Duration) {
	bindInstruments()
	bound.jobRuns.Add(ctx, 1, metric.WithAttributes(
		attribute.String("job", job),
		attribute.String("result", result),
	))
	if items > 0 {
		bound.jobItems.Add(ctx, items, metric.WithAttributes(attribute.String("job", job)))
	}
	bound.jobDuration.Record(ctx, duration.Seconds(), metric.WithAttributes(attribute.String("job", job)))
}

func SetReady(ok bool) {
	if ok {
		ready.Store(1)
		return
	}
	ready.Store(0)
}

func SetListenerConnected(ok bool) {
	if ok {
		listenerUp.Store(1)
		return
	}
	listenerUp.Store(0)
}

func ListenerReconnected(ctx context.Context) {
	bindInstruments()
	bound.listenerReconnects.Add(ctx, 1)
}

func SetPoolStats(acquired, idle, max int64) {
	poolAcquired.Store(acquired)
	poolIdle.Store(idle)
	poolMax.Store(max)
}
