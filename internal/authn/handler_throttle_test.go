package authn

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// freshRateLimiter wires an empty miniredis into the security limiter.
func freshRateLimiter(t *testing.T) *miniredis.Miniredis {
	t.Helper()
	mr, err := miniredis.Run()
	require.NoError(t, err)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	security.InitRateLimiter(rdb)
	t.Cleanup(func() {
		security.InitRateLimiter(nil)
		_ = rdb.Close()
		mr.Close()
	})
	return mr
}

// The send endpoints must book every send, so the request after the budget is
// 429 and does not reach the service, whatever casing the address is typed in.
func TestSendEndpoints_ThrottlePerAddress(t *testing.T) {
	emails := []string{"a@x.com", "A@x.com", "a@X.COM", " a@x.com", "a@x.COM"}

	cases := map[string]func(email string, calls *int) int{
		"forgot password": func(email string, calls *int) int {
			h := NewForgotPasswordHandler(&mockForgotPasswordService{sendPasswordResetEmailFn: func(string, *string, *string, bool) (*ForgotPasswordResponseDTO, error) {
				*calls++
				return &ForgotPasswordResponseDTO{Success: true}, nil
			}})
			w := httptest.NewRecorder()
			h.ForgotPasswordPublic(w, fpRequest(t, "/public/forgot-password?client_id=c1", map[string]string{"email": email}))
			return w.Code
		},
		"magic link": func(email string, calls *int) int {
			h := NewMagicLinkHandler(&mockMagicLinkService{sendMagicLinkFn: func(string, *string, *string, bool) (*SendMagicLinkResponseDTO, error) {
				*calls++
				return &SendMagicLinkResponseDTO{}, nil
			}})
			w := httptest.NewRecorder()
			h.SendMagicLinkPublic(w, withSecurityCtx(magicLinkJSONReq(t, http.MethodPost, "/magic-link/send?client_id=app&provider_id=idp", map[string]string{"email": email})))
			return w.Code
		},
		"email verification": func(email string, calls *int) int {
			h := NewEmailVerificationHandler(&mockEmailVerificationService{sendVerificationEmailFn: func(context.Context, string, *string, *string) (*SendEmailVerificationResponseDTO, error) {
				*calls++
				return &SendEmailVerificationResponseDTO{Success: true}, nil
			}})
			w := httptest.NewRecorder()
			h.SendVerificationEmailPublic(w, withSecurityCtx(evJSONReq(t, http.MethodPost, "/email-verification/send?client_id=app&provider_id=idp", map[string]string{"email": email})))
			return w.Code
		},
	}
	for name, send := range cases {
		t.Run(name, func(t *testing.T) {
			freshRateLimiter(t)
			calls := 0
			for _, e := range emails {
				require.Equal(t, http.StatusOK, send(e, &calls))
			}
			assert.Equal(t, http.StatusTooManyRequests, send("a@x.com", &calls))
			assert.Equal(t, len(emails), calls)
		})
	}
}

// MTN-015: emails are unique only within a tenant. Exhausting an address's
// send budget through tenant 1's client must leave tenant 2's budget for the
// same address untouched; the key used to carry no tenant at all.
func TestSendEndpoints_ThrottleIsPerTenant(t *testing.T) {
	inTenant := func(r *http.Request, tenantID int64) *http.Request {
		return r.WithContext(tenancy.With(r.Context(), &tenancy.Scope{TenantID: tenantID}))
	}
	cases := map[string]func(tenantID int64) int{
		"forgot password": func(tenantID int64) int {
			h := NewForgotPasswordHandler(&mockForgotPasswordService{sendPasswordResetEmailFn: func(string, *string, *string, bool) (*ForgotPasswordResponseDTO, error) {
				return &ForgotPasswordResponseDTO{Success: true}, nil
			}})
			w := httptest.NewRecorder()
			h.ForgotPasswordPublic(w, inTenant(fpRequest(t, "/public/forgot-password?client_id=app", map[string]string{"email": "a@x.com"}), tenantID))
			return w.Code
		},
		"magic link": func(tenantID int64) int {
			h := NewMagicLinkHandler(&mockMagicLinkService{sendMagicLinkFn: func(string, *string, *string, bool) (*SendMagicLinkResponseDTO, error) {
				return &SendMagicLinkResponseDTO{}, nil
			}})
			w := httptest.NewRecorder()
			h.SendMagicLinkPublic(w, inTenant(withSecurityCtx(magicLinkJSONReq(t, http.MethodPost, "/magic-link/send?client_id=app", map[string]string{"email": "a@x.com"})), tenantID))
			return w.Code
		},
		"email verification": func(tenantID int64) int {
			h := NewEmailVerificationHandler(&mockEmailVerificationService{sendVerificationEmailFn: func(context.Context, string, *string, *string) (*SendEmailVerificationResponseDTO, error) {
				return &SendEmailVerificationResponseDTO{Success: true}, nil
			}})
			w := httptest.NewRecorder()
			h.SendVerificationEmailPublic(w, inTenant(withSecurityCtx(evJSONReq(t, http.MethodPost, "/email-verification/send?client_id=app", map[string]string{"email": "a@x.com"})), tenantID))
			return w.Code
		},
	}
	for name, send := range cases {
		t.Run(name, func(t *testing.T) {
			freshRateLimiter(t)
			for i := 0; i < 20 && send(1) != http.StatusTooManyRequests; i++ {
			}
			require.Equal(t, http.StatusTooManyRequests, send(1), "tenant 1 exhausted its budget")
			assert.Equal(t, http.StatusOK, send(2), "tenant 2's budget for the address is its own")
			assert.Equal(t, http.StatusTooManyRequests, send(1), "and tenant 1 is still throttled")
		})
	}
}

func TestVerifyEmail_ThrottlesWrongCodesAndResetsOnSuccess(t *testing.T) {
	mr := freshRateLimiter(t)
	fail := true
	h := NewEmailVerificationHandler(&mockEmailVerificationService{verifyEmailFn: func(context.Context, string, string) (*VerifyEmailResponseDTO, error) {
		if fail {
			return nil, errors.New("invalid code")
		}
		return &VerifyEmailResponseDTO{Success: true}, nil
	}})
	verify := func() int {
		w := httptest.NewRecorder()
		h.VerifyEmailPublic(w, withSecurityCtx(evJSONReq(t, http.MethodPost, "/email-verification/verify?client_id=app", map[string]string{"email": "a@x.com", "otp": "123456"})))
		return w.Code
	}

	fail = false
	for i := 0; i < security.MaxLoginAttempts-1; i++ {
		_, err := mr.Incr("rl:count:"+emailThrottleKey(0, "email-verification:verify", "a@x.com"), 1)
		require.NoError(t, err)
	}
	require.Equal(t, http.StatusOK, verify())
	assert.False(t, mr.Exists("rl:count:"+emailThrottleKey(0, "email-verification:verify", "a@x.com")), "success resets the counter")

	fail = true
	for i := 0; i < security.MaxLoginAttempts; i++ {
		require.NotEqual(t, http.StatusTooManyRequests, verify())
	}
	assert.Equal(t, http.StatusTooManyRequests, verify())
}

func TestRecordFailedLogin_WritesTheRedisCounter(t *testing.T) {
	mr := freshRateLimiter(t)
	s := &loginService{authEventService: &mockAuthEventService{}}
	s.recordFailedLogin(context.Background(), "7:bob", "", nil, time.Now(), nil)
	got, err := mr.Get("rl:count:7:bob")
	require.NoError(t, err)
	assert.Equal(t, "1", got)
}
