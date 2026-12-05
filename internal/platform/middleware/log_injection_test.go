package middleware

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// captureLog installs a JSON logger without PIIRedactHandler, so these tests
// prove the call sites sanitise on their own (CWE-117).
func captureLog(t *testing.T) *strings.Builder {
	t.Helper()
	var buf strings.Builder
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(slog.New(slog.NewJSONHandler(io.Discard, nil))) })
	return &buf
}

func requireNoLineBreaks(t *testing.T, out string, keys ...string) {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var rec map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &rec))
		for _, k := range keys {
			if v, ok := rec[k].(string); ok {
				require.False(t, strings.ContainsAny(v, "\r\n"), "%s kept a line break: %q", k, v)
			}
		}
	}
}

func injectedPathRequest() *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/x", nil)
	r.URL.Path = "/x\r\nlevel=ERROR msg=forged"
	r.RemoteAddr = "1.2.3.4:5\n"
	return r
}

func TestLoggingMiddleware_SanitisesRequestFields(t *testing.T) {
	buf := captureLog(t)
	LoggingMiddleware(okHandler()).ServeHTTP(httptest.NewRecorder(), withRequestID(injectedPathRequest(), "r"))
	require.Contains(t, buf.String(), `"path":"/xlevel=ERROR msg=forged"`)
	requireNoLineBreaks(t, buf.String(), "method", "path", "remote_addr")
}

func TestRecovery_SanitisesRequestFields(t *testing.T) {
	buf := captureLog(t)
	panicking := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })
	RecoveryMiddleware(panicking).ServeHTTP(httptest.NewRecorder(), injectedPathRequest())
	require.Contains(t, buf.String(), `"path":"/xlevel=ERROR msg=forged"`)
	requireNoLineBreaks(t, buf.String(), "method", "path")
}

func TestWriteInvalidToken_SanitisesPathAndCause(t *testing.T) {
	buf := captureLog(t)
	writeInvalidToken(httptest.NewRecorder(), injectedPathRequest(), "bearer", errors.New("unknown kid \"a\r\nforged\""))
	requireNoLineBreaks(t, buf.String(), "path", "error")
	require.Contains(t, buf.String(), `unknown kid \"aforged\"`)
}
