package logging

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
)

// PLT-014: redaction by key alone missed PII under keys like user_id and to.
// String values and the message are scrubbed for emails, phones and tokens.
func TestPIIRedactHandler_ScrubsValuesAndGenericKeys(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(NewPIIRedactHandler(slog.NewJSONHandler(&buf, nil)))

	log.InfoContext(context.Background(), "login failed for alice@example.com",
		"user_id", "alice@example.com",
		"to", "+15551234567",
		"identifier", "tenant:bob",
		"jti", "abc123",
		"detail", "call +442071838750 with Bearer abc.def",
		"request_id", "req-1",
	)
	out := buf.String()
	for _, leaked := range []string{"alice@example.com", "+15551234567", "tenant:bob", "abc123", "+442071838750", "abc.def"} {
		assert.NotContains(t, out, leaked)
	}
	assert.Contains(t, out, "req-1", "non-PII values stay")
}
