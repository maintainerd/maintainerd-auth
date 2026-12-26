package security

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestLogSecurityEvent_StripsLineBreaks proves request-derived fields cannot
// forge a log line even on a handler without PIIRedactHandler (CWE-117).
func TestLogSecurityEvent_StripsLineBreaks(t *testing.T) {
	var buf strings.Builder
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(slog.New(slog.NewJSONHandler(io.Discard, nil))) })

	LogSecurityEvent(context.Background(), SecurityEvent{
		EventType: "login_failure",
		ClientIP:  "10.0.0.1\r\nfake",
		UserID:    "u\nfake",
		RequestID: "r\rfake",
		Endpoint:  "/login\r\nlevel=ERROR",
		Method:    "POST\n",
		Details:   "bad\r\npassword",
		Timestamp: time.Now(),
	})

	var rec map[string]any
	require.NoError(t, json.Unmarshal([]byte(buf.String()), &rec))
	for _, k := range []string{"event_type", "client_ip", "user_id", "request_id", "endpoint", "method", "details"} {
		v, _ := rec[k].(string)
		require.False(t, strings.ContainsAny(v, "\r\n"), "%s kept a line break: %q", k, v)
	}
	require.Equal(t, "/loginlevel=ERROR", rec["endpoint"])
}
