package response

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
)

type responseBody struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data,omitempty"`
	Message string          `json:"message,omitempty"`
	Error   string          `json:"error,omitempty"`
	Details json.RawMessage `json:"details,omitempty"`
}

func decodeBody(t *testing.T, rr *httptest.ResponseRecorder) responseBody {
	t.Helper()
	var body responseBody
	require.NoError(t, json.NewDecoder(rr.Body).Decode(&body))
	return body
}

func TestSuccess(t *testing.T) {
	rr := httptest.NewRecorder()
	Success(rr, map[string]string{"token": "abc"}, "ok")

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "application/json", rr.Header().Get("Content-Type"))
	body := decodeBody(t, rr)
	assert.True(t, body.Success)
	assert.Equal(t, "ok", body.Message)
	assert.NotEmpty(t, body.Data)
}

func TestWriteJSON_CacheControl(t *testing.T) {
	t.Run("defaults to no-store on success, cookie and error responses", func(t *testing.T) {
		for name, write := range map[string]func(http.ResponseWriter){
			"Success": func(w http.ResponseWriter) { Success(w, nil, "ok") },
			"SuccessWithCookies": func(w http.ResponseWriter) {
				SuccessWithCookies(w, httptest.NewRequest(http.MethodPost, "/", nil), nil, "ok")
			},
			"Error": func(w http.ResponseWriter) { Error(w, http.StatusBadRequest, "bad") },
		} {
			rr := httptest.NewRecorder()
			write(rr)
			assert.Equal(t, "no-store", rr.Header().Get("Cache-Control"), name)
			assert.Equal(t, "no-cache", rr.Header().Get("Pragma"), name)
		}
	})
	t.Run("keeps a handler's own Cache-Control", func(t *testing.T) {
		rr := httptest.NewRecorder()
		rr.Header().Set("Cache-Control", "max-age=30")
		Success(rr, nil, "ok")
		assert.Equal(t, "max-age=30", rr.Header().Get("Cache-Control"))
		assert.Empty(t, rr.Header().Get("Pragma"))
	})
}

func TestCreated(t *testing.T) {
	rr := httptest.NewRecorder()
	Created(rr, map[string]string{"id": "1"}, "created")

	assert.Equal(t, http.StatusCreated, rr.Code)
	body := decodeBody(t, rr)
	assert.True(t, body.Success)
	assert.Equal(t, "created", body.Message)
}

func TestError(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		errMsg     string
		details    []any
		wantStatus int
	}{
		{"bad request no details", http.StatusBadRequest, "bad input", nil, http.StatusBadRequest},
		{"unauthorized", http.StatusUnauthorized, "unauthorized", nil, http.StatusUnauthorized},
		{"with details", http.StatusBadRequest, "validation failed", []any{"field required"}, http.StatusBadRequest},
		{"internal server error", http.StatusInternalServerError, "internal error", nil, http.StatusInternalServerError},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			Error(rr, tc.status, tc.errMsg, tc.details...)

			assert.Equal(t, tc.wantStatus, rr.Code)
			body := decodeBody(t, rr)
			assert.False(t, body.Success)
			assert.Equal(t, tc.errMsg, body.Error)
			if len(tc.details) > 0 {
				assert.NotEmpty(t, body.Details)
			}
		})
	}
}

func TestValidationError_WithOzzoErrors(t *testing.T) {
	rr := httptest.NewRecorder()
	ve := validation.Errors{"email": validation.ErrRequired}
	ValidationError(rr, ve)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	body := decodeBody(t, rr)
	assert.False(t, body.Success)
	assert.Equal(t, "Validation failed", body.Error)
	assert.NotEmpty(t, body.Details)
}

func TestValidationError_WithPlainError(t *testing.T) {
	rr := httptest.NewRecorder()
	ValidationError(rr, assert.AnError)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	body := decodeBody(t, rr)
	assert.False(t, body.Success)
	assert.Equal(t, "Validation failed", body.Error)
}

func TestSuccessWithCookies_NoCookieHeader(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	SuccessWithCookies(rr, req, map[string]interface{}{"access_token": "tok"}, "ok")

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Empty(t, rr.Result().Cookies(), "no cookies should be set without X-Token-Delivery: cookie")
}

func TestSuccessWithCookies_WithCookieHeader(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.Header.Set("X-Token-Delivery", "cookie")
	SuccessWithCookies(rr, req, map[string]interface{}{"access_token": "my-token"}, "ok")

	assert.Equal(t, http.StatusOK, rr.Code)
	var found bool
	for _, c := range rr.Result().Cookies() {
		if c.Name == "__Host-access_token" {
			found = true
			assert.Equal(t, "my-token", c.Value)
		}
	}
	assert.True(t, found, "access_token cookie should be set")
}

// AUN-008: in cookie mode the bearer tokens go out only as httpOnly cookies;
// the body keeps the other fields and the caller's DTO is not mutated.
func TestSuccessWithCookies_CookieModeOmitsTokensFromBody(t *testing.T) {
	type dto struct {
		AccessToken  string `json:"access_token,omitempty"`
		IDToken      string `json:"id_token,omitempty"`
		RefreshToken string `json:"refresh_token,omitempty"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	data := &dto{AccessToken: "at-secret", IDToken: "id-secret", RefreshToken: "rt-secret", ExpiresIn: 900}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.Header.Set("X-Token-Delivery", "cookie")
	SuccessWithCookies(rr, req, data, "ok")

	body := rr.Body.String()
	for _, secret := range []string{"at-secret", "id-secret", "rt-secret"} {
		assert.NotContains(t, body, secret)
	}
	assert.Contains(t, body, `"expires_in":900`)
	assert.NotEmpty(t, rr.Result().Cookies())
	assert.Equal(t, "at-secret", data.AccessToken, "caller's DTO is not mutated")
}

func TestCreatedWithCookies_WithCookieHeader(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/register", nil)
	req.Header.Set("X-Token-Delivery", "cookie")
	CreatedWithCookies(rr, req, map[string]interface{}{"access_token": "reg-token"}, "registered")

	assert.Equal(t, http.StatusCreated, rr.Code)
	var found bool
	for _, c := range rr.Result().Cookies() {
		if c.Name == "__Host-access_token" {
			found = true
		}
	}
	assert.True(t, found)
}

func TestWithLogger_and_LoggerFromContext(t *testing.T) {
	t.Run("stores and retrieves logger", func(t *testing.T) {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		ctx := WithLogger(context.Background(), logger)
		got := LoggerFromContext(ctx)
		assert.Same(t, logger, got)
	})

	t.Run("falls back to slog.Default when none set", func(t *testing.T) {
		got := LoggerFromContext(context.Background())
		assert.Same(t, slog.Default(), got)
	})

	t.Run("nil logger value falls back to default", func(t *testing.T) {
		ctx := context.WithValue(context.Background(), loggerContextKey{}, (*slog.Logger)(nil))
		got := LoggerFromContext(ctx)
		assert.Same(t, slog.Default(), got)
	})
}

func TestHandleServiceError(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantError  string
	}{
		{"not found", apperror.NewNotFound("tenant"), http.StatusNotFound, "tenant not found"},
		{"conflict", apperror.NewConflict("email already registered"), http.StatusConflict, "email already registered"},
		{"forbidden", apperror.NewForbidden("profile does not belong to user"), http.StatusForbidden, "profile does not belong to user"},
		{"unauthorized", apperror.NewUnauthorized("invalid credentials"), http.StatusUnauthorized, "invalid credentials"},
		{"validation", apperror.NewValidation("cannot delete system policy"), http.StatusBadRequest, "cannot delete system policy"},
		{"too many requests", apperror.NewTooManyRequests("too many verification attempts"), http.StatusTooManyRequests, "too many verification attempts"},
		{"internal", apperror.NewInternal("hash password", errors.New("bcrypt failed")), http.StatusInternalServerError, "fallback message"},
		{"untyped", errors.New("unexpected db error"), http.StatusInternalServerError, "fallback message"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			HandleServiceError(rr, req, "fallback message", tc.err)

			assert.Equal(t, tc.wantStatus, rr.Code)
			body := decodeBody(t, rr)
			assert.False(t, body.Success)
			assert.Equal(t, tc.wantError, body.Error)
		})
	}
}

// UIX-104: a refusal the client must route on carries a stable code next to the
// human message, so a copy edit cannot break sign-in routing.
func TestHandleServiceError_Code(t *testing.T) {
	for _, tc := range []struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		{apperror.NewUnauthorizedWithCode("email_not_verified", "email is not verified"), http.StatusUnauthorized, "email_not_verified"},
		{apperror.NewConflictWithCode("phone_in_use", "another account already uses this phone number"), http.StatusConflict, "phone_in_use"},
		{apperror.NewUnauthorized("invalid credentials"), http.StatusUnauthorized, ""},
	} {
		rr := httptest.NewRecorder()
		HandleServiceError(rr, httptest.NewRequest(http.MethodGet, "/", nil), "fallback", tc.err)
		assert.Equal(t, tc.wantStatus, rr.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
		if tc.wantCode == "" {
			assert.NotContains(t, body, "code")
		} else {
			assert.Equal(t, tc.wantCode, body["code"])
		}
	}
}

func TestHandleServiceError_RetryAfter(t *testing.T) {
	cases := []struct {
		name           string
		err            error
		wantRetryAfter string
	}{
		{"no hint omits the header", apperror.NewTooManyRequests("slow down"), ""},
		{"whole seconds", apperror.NewTooManyRequestsAfter("slow down", 30*time.Second), "30"},
		// Rounding down would land the retry back inside the window.
		{"partial seconds round up", apperror.NewTooManyRequestsAfter("slow down", 1500*time.Millisecond), "2"},
		{"sub-second still yields one", apperror.NewTooManyRequestsAfter("slow down", 200*time.Millisecond), "1"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			HandleServiceError(rr, req, "fallback message", tc.err)

			assert.Equal(t, http.StatusTooManyRequests, rr.Code)
			assert.Equal(t, tc.wantRetryAfter, rr.Header().Get("Retry-After"))
		})
	}
}

// The duplicate-key backstop only works if the gorm sentinels are matched
// before InternalError — services wrap driver errors in one, and InternalError
// unwraps, so the sentinel is always reachable through it.
func TestHandleServiceError_DuplicateKeyWrappedInInternal(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantError  string
	}{
		{
			"duplicate key wrapped in InternalError",
			apperror.NewInternal("create tenant", gorm.ErrDuplicatedKey),
			http.StatusConflict,
			"A record with these values already exists",
		},
		{
			"foreign key violation wrapped in InternalError",
			apperror.NewInternal("create membership", gorm.ErrForeignKeyViolated),
			http.StatusBadRequest,
			"A referenced record does not exist",
		},
		{
			"bare duplicate key",
			gorm.ErrDuplicatedKey,
			http.StatusConflict,
			"A record with these values already exists",
		},
		{
			"a domain conflict still wins over the backstop",
			apperror.NewConflict("email already registered"),
			http.StatusConflict,
			"email already registered",
		},
		{
			"an InternalError with no sentinel is still a 500",
			apperror.NewInternal("create tenant", errors.New("connection refused")),
			http.StatusInternalServerError,
			"fallback message",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/", nil)
			HandleServiceError(rr, req, "fallback message", tc.err)

			assert.Equal(t, tc.wantStatus, rr.Code)
			assert.Equal(t, tc.wantError, decodeBody(t, rr).Error)
		})
	}
}

func TestHandleServiceError_UsesContextLogger(t *testing.T) {
	var buf strings.Builder
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	ctx := WithLogger(req.Context(), logger)

	HandleServiceError(rr, req.WithContext(ctx), "oops", apperror.NewInternal("op", errors.New("boom")))

	assert.Equal(t, http.StatusInternalServerError, rr.Code)
	assert.Contains(t, buf.String(), "internal service error")
	assert.Contains(t, buf.String(), "boom")
}

// ARC-007: one classifier drives both transports, so REST and gRPC agree on the
// class of every error and neither shows a client internal text.
func TestErrorMappers_RESTAndGRPCAgree(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		status   int
		grpcCode codes.Code
	}{
		{"not found", apperror.NewNotFound("tenant"), http.StatusNotFound, codes.NotFound},
		{"conflict", apperror.NewConflict("taken"), http.StatusConflict, codes.AlreadyExists},
		{"forbidden", apperror.NewForbidden("no"), http.StatusForbidden, codes.PermissionDenied},
		{"unauthorized", apperror.NewUnauthorized("bad token"), http.StatusUnauthorized, codes.Unauthenticated},
		{"validation", apperror.NewValidation("bad"), http.StatusBadRequest, codes.InvalidArgument},
		{"unavailable", apperror.NewServiceUnavailable("down"), http.StatusServiceUnavailable, codes.Unavailable},
		{"throttled", apperror.NewTooManyRequests("slow"), http.StatusTooManyRequests, codes.ResourceExhausted},
		{"duplicate key in internal", apperror.NewInternal("insert row", gorm.ErrDuplicatedKey), http.StatusConflict, codes.AlreadyExists},
		{"foreign key in internal", apperror.NewInternal("insert row", gorm.ErrForeignKeyViolated), http.StatusBadRequest, codes.InvalidArgument},
		{"internal", apperror.NewInternal("query users table", errors.New("pq: relation users does not exist")), http.StatusInternalServerError, codes.Internal},
		{"untyped", errors.New("SELECT * FROM users failed"), http.StatusInternalServerError, codes.Internal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			HandleServiceError(rr, httptest.NewRequest(http.MethodGet, "/", nil), "fallback", tc.err)
			st, _ := status.FromError(apperror.ToGRPCError(tc.err))

			assert.Equal(t, tc.status, rr.Code)
			assert.Equal(t, tc.grpcCode, st.Code())
			if tc.status == http.StatusInternalServerError {
				assert.Equal(t, "fallback", decodeBody(t, rr).Error)
				assert.Equal(t, "internal server error", st.Message())
				return
			}
			assert.Equal(t, decodeBody(t, rr).Error, st.Message())
		})
	}
}

// A validator that failed to run must not echo its internal error.
func TestValidationError_InternalRuleErrorIsNotEchoed(t *testing.T) {
	rr := httptest.NewRecorder()
	ValidationError(rr, validation.NewInternalError(errors.New("pq: connection refused")))

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.NotContains(t, rr.Body.String(), "pq:")
}
