package security

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// PLT-014: spans are exported unredacted, so the raw identifier (an email, a
// phone, or a password-reset token) must never be a span attribute.
func TestCheckRateLimit_SpanCarriesNoIdentifier(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	orig := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	t.Cleanup(func() { otel.SetTracerProvider(orig) })

	_ = CheckRateLimit(context.Background(), "alice@example.com")

	spans := rec.Ended()
	if assert.NotEmpty(t, spans) {
		for _, kv := range spans[0].Attributes() {
			assert.NotContains(t, kv.Value.String(), "alice@example.com", "attribute %s", kv.Key)
		}
	}
}
