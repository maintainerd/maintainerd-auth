package telemetry

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	lognoop "go.opentelemetry.io/otel/log/noop"
	"go.opentelemetry.io/otel/metric"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestInit_Disabled(t *testing.T) {
	t.Setenv("OTEL_ENABLED", "false")

	shutdown, err := Init(context.Background())
	require.NoError(t, err)
	require.NotNil(t, shutdown)

	tp := otel.GetTracerProvider()
	assert.IsType(t, noop.NewTracerProvider(), tp)

	assert.NoError(t, shutdown(context.Background()))
}

func TestInit_Enabled(t *testing.T) {
	t.Setenv("OTEL_ENABLED", "true")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:0")
	t.Setenv("OTEL_SERVICE_NAME", "test-service")

	shutdown, err := Init(context.Background())
	require.NoError(t, err)
	require.NotNil(t, shutdown)

	tp := otel.GetTracerProvider()
	assert.IsType(t, &sdktrace.TracerProvider{}, tp)

	assert.NoError(t, shutdown(context.Background()))
}

func TestTraceIDFromContext_WithActiveSpan(t *testing.T) {
	tp := sdktrace.NewTracerProvider()
	defer func() { _ = tp.Shutdown(context.Background()) }()

	tracer := tp.Tracer("test")
	ctx, span := tracer.Start(context.Background(), "test-op")
	defer span.End()

	traceID, spanID := TraceIDFromContext(ctx)
	assert.NotEmpty(t, traceID)
	assert.NotEmpty(t, spanID)
	assert.Len(t, traceID, 32)
	assert.Len(t, spanID, 16)
}

func TestTraceIDFromContext_WithoutSpan(t *testing.T) {
	traceID, spanID := TraceIDFromContext(context.Background())
	assert.Empty(t, traceID)
	assert.Empty(t, spanID)
}

func TestTraceIDFromContext_NoopSpan(t *testing.T) {
	ctx := trace.ContextWithSpan(context.Background(), noop.Span{})
	traceID, spanID := TraceIDFromContext(ctx)
	assert.Empty(t, traceID)
	assert.Empty(t, spanID)
}

func TestNoopShutdown(t *testing.T) {
	assert.NoError(t, noopShutdown(context.Background()))
}

// ---------------------------------------------------------------------------
// InitMetrics
// ---------------------------------------------------------------------------

func TestInitMetrics_Success(t *testing.T) {
	t.Setenv("OTEL_ENABLED", "true")
	t.Setenv("OTEL_SERVICE_NAME", "test-metrics")

	shutdown, err := InitMetrics(context.Background())
	require.NoError(t, err)
	require.NotNil(t, shutdown)

	assert.NoError(t, shutdown(context.Background()))
}

// ---------------------------------------------------------------------------
// readBuildInfo
// ---------------------------------------------------------------------------

func TestReadBuildInfo(t *testing.T) {
	commit, date := readBuildInfo()
	// In a test environment, build info may or may not be available.
	// Just verify it doesn't panic.
	assert.NotPanics(t, func() { readBuildInfo() })
	_ = commit
	_ = date
}

// ---------------------------------------------------------------------------
// Init — resource merge error (via empty OTEL_SERVICE_NAME)
// ---------------------------------------------------------------------------

func TestInit_Enabled_DefaultServiceName(t *testing.T) {
	t.Setenv("OTEL_ENABLED", "true")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:0")

	shutdown, err := Init(context.Background())
	require.NoError(t, err)
	require.NotNil(t, shutdown)

	assert.NoError(t, shutdown(context.Background()))
}

func TestInitLogs_Disabled(t *testing.T) {
	t.Setenv("OTEL_ENABLED", "false")

	shutdown, err := InitLogs(context.Background())
	require.NoError(t, err)
	require.NotNil(t, shutdown)

	assert.IsType(t, lognoop.NewLoggerProvider(), otel.GetLoggerProvider())
	assert.NoError(t, shutdown(context.Background()))
}

func TestInitLogs_Enabled(t *testing.T) {
	t.Setenv("OTEL_ENABLED", "true")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:0")
	t.Setenv("OTEL_SERVICE_NAME", "test-logs")

	shutdown, err := InitLogs(context.Background())
	require.NoError(t, err)
	require.NotNil(t, shutdown)

	// The SDK provider is installed globally, so the slog bridge ships over OTLP.
	assert.IsType(t, &sdklog.LoggerProvider{}, otel.GetLoggerProvider())
	assert.NoError(t, shutdown(context.Background()))
}

// The fallback counter is a no-op before InitMetrics and counts after it.
func TestRecordJTIDenylistFallback(t *testing.T) {
	jtiDenylistFallbackCounter = nil
	assert.NotPanics(t, func() { RecordJTIDenylistFallback(context.Background()) })

	t.Setenv("OTEL_ENABLED", "true")
	shutdown, err := InitMetrics(context.Background())
	require.NoError(t, err)
	t.Cleanup(func() { _ = shutdown(context.Background()) })
	require.NotNil(t, jtiDenylistFallbackCounter)
	assert.NotPanics(t, func() { RecordJTIDenylistFallback(context.Background()) })
}

// A counter the SDK refuses (an invalid instrument name) stops registration
// with an error naming it.
func TestRegisterCounters_InvalidName(t *testing.T) {
	var c metric.Int64Counter
	meter := sdkmetric.NewMeterProvider().Meter("test")
	err := registerCounters(meter, []counterSpec{{&c, "not a valid name!", "bad"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a valid name!")
}
