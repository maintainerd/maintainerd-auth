package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/maintainerd/maintainerd-auth/internal/platform/logging"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
)

// RecoveryMiddleware turns a handler panic into a logged stack trace and a
// JSON 500. It must run after SecurityContextMiddleware so the request ID is
// in the context. Only the path is logged: query strings carry codes and tokens.
func RecoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		defer func() {
			if rvr := recover(); rvr != nil {
				requestID, _ := ctx.Value(RequestIDKey).(string)
				slog.ErrorContext(ctx, "panic recovered",
					"panic", rvr,
					"stack", string(debug.Stack()),
					"method", logging.Sanitize(r.Method),
					"path", logging.Sanitize(r.URL.Path),
					"request_id", requestID,
				)
				resp.Error(w, http.StatusInternalServerError, "Internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
