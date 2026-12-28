package response

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"reflect"
	"strconv"

	validation "github.com/go-ozzo/ozzo-validation/v4"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cookie"
)

// loggerContextKey is the context key used to store a request-scoped slog.Logger.
type loggerContextKey struct{}

// WithLogger returns a copy of ctx carrying the given logger.
// Called by LoggingMiddleware to propagate a request_id-seeded logger.
func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerContextKey{}, logger)
}

// LoggerFromContext returns the request-scoped logger stored in ctx.
// Falls back to slog.Default() when no logger has been set.
func LoggerFromContext(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(loggerContextKey{}).(*slog.Logger); ok && l != nil {
		return l
	}
	return slog.Default()
}

type response struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Message string      `json:"message,omitempty"`
	Error   string      `json:"error,omitempty"`
	Code    string      `json:"code,omitempty"`
	Details interface{} `json:"details,omitempty"`
}

// Success sends a successful response with HTTP 200 status
func Success(w http.ResponseWriter, data interface{}, message string) {
	writeJSON(w, http.StatusOK, response{
		Success: true,
		Data:    data,
		Message: message,
	})
}

// SuccessWithCookies sends a successful response with optional cookie delivery
func SuccessWithCookies(w http.ResponseWriter, r *http.Request, data interface{}, message string) {
	// Check if cookies should be set based on X-Token-Delivery header
	if r.Header.Get("X-Token-Delivery") == "cookie" {
		cookie.SetAuthCookies(w, data)
		data = WithoutBearerTokens(data)
	}

	writeJSON(w, http.StatusOK, response{
		Success: true,
		Data:    data,
		Message: message,
	})
}

// WithoutBearerTokens returns a copy of a token DTO (pointer to struct) with
// AccessToken, IDToken and RefreshToken blanked. Once the tokens went out as
// httpOnly cookies, echoing them in the body would hand them to page script
// anyway (AUN-008). Anything that is not a pointer to a struct is returned as is.
func WithoutBearerTokens(data interface{}) interface{} {
	v := reflect.ValueOf(data)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return data
	}
	cp := reflect.New(v.Elem().Type())
	cp.Elem().Set(v.Elem())
	for _, name := range []string{"AccessToken", "IDToken", "RefreshToken"} {
		if f := cp.Elem().FieldByName(name); f.IsValid() && f.Kind() == reflect.String && f.CanSet() {
			f.SetString("")
		}
	}
	return cp.Interface()
}

// Created sends a successful response with HTTP 201 status
func Created(w http.ResponseWriter, data interface{}, message string) {
	writeJSON(w, http.StatusCreated, response{
		Success: true,
		Data:    data,
		Message: message,
	})
}

// CreatedWithCookies sends a created response with optional cookie delivery
func CreatedWithCookies(w http.ResponseWriter, r *http.Request, data interface{}, message string) {
	// Check if cookies should be set based on X-Token-Delivery header
	if r.Header.Get("X-Token-Delivery") == "cookie" {
		cookie.SetAuthCookies(w, data)
		data = WithoutBearerTokens(data)
	}

	writeJSON(w, http.StatusCreated, response{
		Success: true,
		Data:    data,
		Message: message,
	})
}

// Messages for the request-context failures every authenticated handler
// shares, so the wording cannot drift between handlers.
const (
	msgTenantNotInContext = "Tenant not found in context"
	msgUserNotInContext   = "User not found in context"
)

// TenantNotInContext and UserNotInContext are the one answer a handler gives
// when the auth middleware left no tenant or user on the request (ARC-007).
// Every route that reaches such a handler mounts that middleware, so this is a
// wiring fault: it is logged so it surfaces. The status stays 401 as before.
func TenantNotInContext(w http.ResponseWriter) { notInContext(w, msgTenantNotInContext) }

// UserNotInContext: see TenantNotInContext.
func UserNotInContext(w http.ResponseWriter) { notInContext(w, msgUserNotInContext) }

func notInContext(w http.ResponseWriter, msg string) {
	slog.Error("handler reached without its auth context; is the middleware mounted?", "missing", msg)
	Error(w, http.StatusUnauthorized, msg)
}

// Error sends an error response with the specified status code
func Error(w http.ResponseWriter, status int, err string, details ...any) {
	resp := response{
		Success: false,
		Error:   err,
	}
	if len(details) > 0 {
		resp.Details = details[0]
	}
	writeJSON(w, status, resp)
}

// ErrorWithCode sends an error response carrying a stable, machine-readable
// code alongside the human-readable message, so clients can branch on the
// code (e.g. "step_up_required") without string-matching the message.
func ErrorWithCode(w http.ResponseWriter, status int, code, err string, details ...any) {
	resp := response{
		Success: false,
		Error:   err,
		Code:    code,
	}
	if len(details) > 0 {
		resp.Details = details[0]
	}
	writeJSON(w, status, resp)
}

// ValidationError sends a validation error response with HTTP 400 status
func ValidationError(w http.ResponseWriter, err error) {
	var ve validation.Errors
	if errors.As(err, &ve) {
		Error(w, http.StatusBadRequest, "Validation failed", ve)
		return
	}
	// A rule that failed to run (not a rule the input broke) carries internal
	// text; every other error here comes from a validator and is client-facing.
	var ie validation.InternalError
	if errors.As(err, &ie) {
		slog.Error("validation rule failed to run", "error", ie.Error())
		Error(w, http.StatusBadRequest, "Validation failed")
		return
	}
	Error(w, http.StatusBadRequest, "Validation failed", err.Error())
}

// BadRequest sends a 400 Bad Request response with the standard generic
// "Invalid request" message.
func BadRequest(w http.ResponseWriter) {
	Error(w, http.StatusBadRequest, "Invalid request")
}

// BadRequestBody sends a 400 Bad Request response with the standard
// "Invalid request body" message.
func BadRequestBody(w http.ResponseWriter) {
	Error(w, http.StatusBadRequest, "Invalid request body")
}

// JSON writes payload as-is (no success envelope) with the API's no-store
// headers, for responses with their own shape such as health probes.
func JSON(w http.ResponseWriter, status int, payload any) { writeJSON(w, status, payload) }

// writeJSON writes a JSON response with the specified status code
func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	// API JSON may carry tokens or personal data (RFC 6749 §5.1, ASVS 8.2.1);
	// a handler that set its own Cache-Control (e.g. the IAM policy bundle) keeps it.
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// httpStatus translates a Kind; the Kind itself comes from apperror.Classify,
// shared with the gRPC mapper.
var httpStatus = map[apperror.Kind]int{
	apperror.KindNotFound:        http.StatusNotFound,
	apperror.KindConflict:        http.StatusConflict,
	apperror.KindForbidden:       http.StatusForbidden,
	apperror.KindUnauthorized:    http.StatusUnauthorized,
	apperror.KindValidation:      http.StatusBadRequest,
	apperror.KindUnavailable:     http.StatusServiceUnavailable,
	apperror.KindTooManyRequests: http.StatusTooManyRequests,
	apperror.KindInternal:        http.StatusInternalServerError,
}

// HandleServiceError inspects the typed error returned by a service method and
// writes the appropriate HTTP response. Internal/unexpected errors are logged
// server-side (with the request-scoped logger so they carry request_id) and a
// generic message is sent to the client.
func HandleServiceError(w http.ResponseWriter, r *http.Request, fallbackMsg string, err error) {
	c := apperror.Classify(err)
	if c.Kind == apperror.KindInternal {
		LoggerFromContext(r.Context()).ErrorContext(r.Context(), "internal service error", "error", err.Error())
		Error(w, http.StatusInternalServerError, fallbackMsg)
		return
	}
	// Retry-After is seconds, rounded UP: rounding down hands back a delay
	// that is still inside the window, so the client's first retry is
	// guaranteed to be throttled again (RFC 9110 §10.2.3).
	if c.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(c.RetryAfter.Seconds()))))
	}
	ErrorWithCode(w, httpStatus[c.Kind], c.Code, c.Message)
}
