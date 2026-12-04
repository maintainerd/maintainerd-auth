package authn

import (
	"bytes"
	"encoding/json"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/platform/signedurl"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validSignedQuery(t *testing.T, params map[string]string) string {
	t.Helper()
	signed, err := signedurl.GenerateSignedURL(signedurl.PurposeResetPassword, "http://x", params, 10*time.Minute)
	require.NoError(t, err)
	parsed, err := url.Parse(signed)
	require.NoError(t, err)
	return parsed.RawQuery
}

// ---------------------------------------------------------------------------
// ResetPasswordPublic
// ---------------------------------------------------------------------------

func TestResetPasswordHandler_ResetPasswordPublic_MissingSignature(t *testing.T) {
	h := NewResetPasswordHandler(&mockResetPasswordService{})
	r := httptest.NewRequest(http.MethodPost, "/public/reset-password", nil)
	r = withSecurityCtx(r)
	w := httptest.NewRecorder()
	h.ResetPasswordPublic(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestResetPasswordHandler_ResetPasswordPublic_MissingRequiredSignedParams(t *testing.T) {
	// sig+expires valid but client_id/provider_id/token missing
	q := validSignedQuery(t, map[string]string{})
	h := NewResetPasswordHandler(&mockResetPasswordService{})
	r := httptest.NewRequest(http.MethodPost, "/public/reset-password?"+q, nil)
	r = withSecurityCtx(r)
	w := httptest.NewRecorder()
	h.ResetPasswordPublic(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestResetPasswordHandler_ResetPasswordPublic_InvalidBody(t *testing.T) {
	q := validSignedQuery(t, map[string]string{
		"client_id": "c1", "provider_id": "p1", "token": "tok123",
	})
	h := NewResetPasswordHandler(&mockResetPasswordService{})
	r := httptest.NewRequest(http.MethodPost, "/public/reset-password?"+q,
		bytes.NewBufferString(`bad`))
	r.Header.Set("Content-Type", "application/json")
	r = withSecurityCtx(r)
	w := httptest.NewRecorder()
	h.ResetPasswordPublic(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestResetPasswordHandler_ResetPasswordPublic_ServiceError(t *testing.T) {
	q := validSignedQuery(t, map[string]string{
		"client_id": "c1", "provider_id": "p1", "token": "tok123",
	})
	body, _ := json.Marshal(map[string]string{
		"new_password": "NewPass@1234", "confirm_password": "NewPass@1234",
	})
	svc := &mockResetPasswordService{
		resetPasswordFn: func(token, pw string, c, p *string) (*ResetPasswordResponseDTO, error) {
			return nil, errValidation
		},
	}
	h := NewResetPasswordHandler(svc)
	r := httptest.NewRequest(http.MethodPost, "/public/reset-password?"+q, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r = withSecurityCtx(r)
	w := httptest.NewRecorder()
	h.ResetPasswordPublic(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestResetPasswordHandler_ResetPasswordPublic_Success(t *testing.T) {
	q := validSignedQuery(t, map[string]string{
		"client_id": "c1", "provider_id": "p1", "token": "tok123",
	})
	body, _ := json.Marshal(map[string]string{
		"new_password": "NewPass@1234", "confirm_password": "NewPass@1234",
	})
	svc := &mockResetPasswordService{
		resetPasswordFn: func(token, pw string, c, p *string) (*ResetPasswordResponseDTO, error) {
			return &ResetPasswordResponseDTO{}, nil
		},
	}
	h := NewResetPasswordHandler(svc)
	r := httptest.NewRequest(http.MethodPost, "/public/reset-password?"+q, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r = withSecurityCtx(r)
	w := httptest.NewRecorder()
	h.ResetPasswordPublic(w, r)
	assert.Equal(t, http.StatusOK, w.Code)
}

// ---------------------------------------------------------------------------
// ResetPassword (internal) — also requires a signed URL
// ---------------------------------------------------------------------------

// ── ResetPasswordPublic: missing branches ────────────────────────────────────

// ValidationError: valid signed URL + body that passes decode but fails Validate()
// (new_password is required) → covers lines 105-120.
func TestResetPasswordHandler_ResetPasswordPublic_ValidationError(t *testing.T) {
	q := validSignedQuery(t, map[string]string{
		"client_id": "c1", "provider_id": "p1", "token": "tok123",
	})
	body, _ := json.Marshal(map[string]string{}) // missing new_password
	h := NewResetPasswordHandler(&mockResetPasswordService{})
	r := httptest.NewRequest(http.MethodPost, "/public/reset-password?"+q, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r = withSecurityCtx(r)
	w := httptest.NewRecorder()
	h.ResetPasswordPublic(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

// RateLimit: pre-locks the token key in miniredis → covers lines 126-141 → 429.
func TestResetPasswordHandler_ResetPasswordPublic_RateLimit(t *testing.T) {
	token := "tok-rate-pub"
	cleanup := lockedRateLimiter(t, token)
	defer cleanup()

	q := validSignedQuery(t, map[string]string{
		"client_id": "c1", "provider_id": "p1", "token": token,
	})
	body, _ := json.Marshal(map[string]string{"new_password": "NewPass@1234"})
	h := NewResetPasswordHandler(&mockResetPasswordService{})
	r := httptest.NewRequest(http.MethodPost, "/public/reset-password?"+q, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r = withSecurityCtx(r)
	w := httptest.NewRecorder()
	h.ResetPasswordPublic(w, r)
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
}

// UIX-113: /reset-password/context names the account a signed link resets.
func TestResetPasswordHandler_ResetPasswordContextPublic(t *testing.T) {
	call := func(t *testing.T, svc *mockResetPasswordService, query string) *httptest.ResponseRecorder {
		t.Helper()
		r := withSecurityCtx(httptest.NewRequest(http.MethodPost, "/reset-password/context?"+query, nil))
		w := httptest.NewRecorder()
		NewResetPasswordHandler(svc).ResetPasswordContextPublic(w, r)
		return w
	}
	signed := func(token string) string {
		return validSignedQuery(t, map[string]string{"client_id": "c1", "token": token})
	}

	t.Run("unsigned or incomplete link is refused before the service", func(t *testing.T) {
		svc := &mockResetPasswordService{contextFn: func(string, *string) (*ResetPasswordContextResponseDTO, error) {
			t.Fatal("service must not run")
			return nil, nil
		}}
		for _, q := range []string{
			"client_id=c1&token=t&expires=1&sig=x",
			validSignedQuery(t, map[string]string{"client_id": "c1"}),
			validSignedQuery(t, map[string]string{"token": "t"}),
			validSignedQuery(t, map[string]string{"client_id": "c1", "tenant_id": "x", "token": "t"}),
		} {
			w := call(t, svc, q)
			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Contains(t, w.Body.String(), resetLinkInvalidMessage)
		}
	})

	t.Run("token locked out answers 429", func(t *testing.T) {
		defer lockedRateLimiter(t, "tok-ctx-locked")()
		assert.Equal(t, http.StatusTooManyRequests, call(t, &mockResetPasswordService{}, signed("tok-ctx-locked")).Code)
	})

	t.Run("dead link answers the generic error", func(t *testing.T) {
		svc := &mockResetPasswordService{contextFn: func(string, *string) (*ResetPasswordContextResponseDTO, error) {
			return nil, apperror.NewUnauthorized(resetLinkInvalidMessage)
		}}
		w := call(t, svc, signed("tok-ctx-dead"))
		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.Contains(t, w.Body.String(), resetLinkInvalidMessage)
	})

	t.Run("live link returns the account, uncached", func(t *testing.T) {
		var gotToken, gotClient string
		svc := &mockResetPasswordService{contextFn: func(token string, clientID *string) (*ResetPasswordContextResponseDTO, error) {
			gotToken, gotClient = token, *clientID
			return &ResetPasswordContextResponseDTO{Username: "jdoe", Email: "jdoe@example.com"}, nil
		}}
		w := call(t, svc, signed("tok-ctx-live"))
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		assert.Equal(t, "tok-ctx-live", gotToken)
		assert.Equal(t, "c1", gotClient)
		var body struct {
			Data ResetPasswordContextResponseDTO `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, ResetPasswordContextResponseDTO{Username: "jdoe", Email: "jdoe@example.com"}, body.Data)
	})
}

// ── ResetPassword (internal): missing branches ───────────────────────────────

// A reset token is a bearer credential. It was logged verbatim in four places,
// including on failure paths that leave the token STILL VALID — handing anyone with
// log or SIEM access a working account-takeover token for the rest of its TTL.
func TestResetTokenLogRef_NeverExposesTheToken(t *testing.T) {
	const token = "5f4dcc3b5aa765d61d8327deb882cf99deadbeefcafebabe"

	ref := resetTokenLogRef(token)
	assert.NotContains(t, ref, token, "the raw token must never appear in a log field")
	assert.NotEqual(t, token, ref)
	assert.True(t, strings.HasPrefix(ref, "reset:"), "refs are namespaced so they read as non-credentials")

	// Stable, so the lines of one attempt still correlate.
	assert.Equal(t, ref, resetTokenLogRef(token))
	// Distinct per token, so two attempts do not merge.
	assert.NotEqual(t, ref, resetTokenLogRef(token+"x"))
	// Short enough to be non-reversible by lookup, long enough not to collide.
	assert.Len(t, ref, len("reset:")+8)

	assert.Equal(t, "none", resetTokenLogRef(""))
}

// UIX-101: /login/password-change sets the password and signs the user in with
// cookies, carrying the factors the login ticket recorded.
func TestResetPasswordHandler_PasswordChangeLoginPublic(t *testing.T) {
	body := func() *bytes.Reader {
		b, _ := json.Marshal(map[string]string{"new_password": "NewPass@1234"})
		return bytes.NewReader(b)
	}
	userUUID := uuid.New()

	t.Run("an emailed reset link (no amr) is not a sign-in", func(t *testing.T) {
		q := validSignedQuery(t, map[string]string{"client_id": "c1", "token": "tok123"})
		called := false
		h := NewResetPasswordHandler(&mockResetPasswordService{resetPasswordFn: func(string, string, *string, *string) (*ResetPasswordResponseDTO, error) {
			called = true
			return &ResetPasswordResponseDTO{}, nil
		}}, &mockLoginService{})
		r := withSecurityCtx(httptest.NewRequest(http.MethodPost, "/login/password-change?"+q, body()))
		w := httptest.NewRecorder()
		h.PasswordChangeLoginPublic(w, r)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.False(t, called, "the password must not change")
	})

	t.Run("login ticket: password set, session cookies issued", func(t *testing.T) {
		q := validSignedQuery(t, map[string]string{"client_id": "c1", "token": "tok123", "amr": "pwd,otp"})
		var gotAMR []string
		var gotUser uuid.UUID
		reset := &mockResetPasswordService{resetPasswordFn: func(string, string, *string, *string) (*ResetPasswordResponseDTO, error) {
			return &ResetPasswordResponseDTO{Success: true, UserUUID: userUUID}, nil
		}}
		h := NewResetPasswordHandler(reset, &mockLoginService{issuePwChangeFn: func(u uuid.UUID, clientID string, amr []string) (*LoginResponseDTO, error) {
			gotUser, gotAMR = u, amr
			assert.Equal(t, "c1", clientID)
			return &LoginResponseDTO{AccessToken: "at", RefreshToken: "rt", ExpiresIn: 60}, nil
		}})
		r := withSecurityCtx(httptest.NewRequest(http.MethodPost, "/login/password-change?"+q, body()))
		r.Header.Set("X-Token-Delivery", "cookie")
		w := httptest.NewRecorder()
		h.PasswordChangeLoginPublic(w, r)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, userUUID, gotUser)
		assert.Equal(t, []string{"pwd", "otp"}, gotAMR)
		assert.NotEmpty(t, w.Result().Cookies(), "cookie mode sets the session cookies")
		assert.NotContains(t, w.Body.String(), `"rt"`, "no bearer values in the body")
	})
}
