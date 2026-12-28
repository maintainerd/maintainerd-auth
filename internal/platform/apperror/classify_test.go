package apperror

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"
)

func TestClassify(t *testing.T) {
	oauth := func(status int, code string) *OAuthError {
		return &OAuthError{Code: code, Description: "d", StatusCode: status}
	}
	tests := []struct {
		name string
		err  error
		want Classified
	}{
		{"not found", NewNotFound("role"), Classified{Kind: KindNotFound, Message: "role not found"}},
		{"conflict carries its code", NewConflictWithCode("phone_in_use", "phone taken"),
			Classified{Kind: KindConflict, Message: "phone taken", Code: "phone_in_use"}},
		{"forbidden", NewForbidden("no"), Classified{Kind: KindForbidden, Message: "no"}},
		{"unauthorized carries its code", NewUnauthorizedWithCode("email_not_verified", "verify first"),
			Classified{Kind: KindUnauthorized, Message: "verify first", Code: "email_not_verified"}},
		{"validation", NewValidation("bad"), Classified{Kind: KindValidation, Message: "bad"}},
		{"service unavailable", NewServiceUnavailable("lockout store down"),
			Classified{Kind: KindUnavailable, Message: "lockout store down"}},
		{"service unavailable default message", NewServiceUnavailable(""),
			Classified{Kind: KindUnavailable, Message: "service temporarily unavailable"}},
		{"too many requests keeps retry hint", NewTooManyRequestsAfter("slow", time.Minute),
			Classified{Kind: KindTooManyRequests, Message: "slow", RetryAfter: time.Minute}},
		{"wrapped typed error is unwrapped", fmt.Errorf("ctx: %w", NewNotFound("user")),
			Classified{Kind: KindNotFound, Message: "user not found"}},
		{"oauth 400 is validation", NewOAuthInvalidTarget("unknown audience"),
			Classified{Kind: KindValidation, Message: "invalid_target: unknown audience", Code: "invalid_target"}},
		{"oauth use_dpop_nonce is validation", NewOAuthUseDPoPNonce("nonce required"),
			Classified{Kind: KindValidation, Message: "use_dpop_nonce: nonce required", Code: "use_dpop_nonce"}},
		{"oauth 401 is unauthorized", oauth(http.StatusUnauthorized, "invalid_client"),
			Classified{Kind: KindUnauthorized, Message: "invalid_client: d", Code: "invalid_client"}},
		{"oauth 403 is forbidden", oauth(http.StatusForbidden, "access_denied"),
			Classified{Kind: KindForbidden, Message: "access_denied: d", Code: "access_denied"}},
		{"oauth 404 is not found", oauth(http.StatusNotFound, "x"),
			Classified{Kind: KindNotFound, Message: "x: d", Code: "x"}},
		{"oauth 409 is conflict", oauth(http.StatusConflict, "x"),
			Classified{Kind: KindConflict, Message: "x: d", Code: "x"}},
		{"oauth 429 is too many requests", oauth(http.StatusTooManyRequests, "slow_down"),
			Classified{Kind: KindTooManyRequests, Message: "slow_down: d", Code: "slow_down"}},
		{"oauth 503 is unavailable", oauth(http.StatusServiceUnavailable, "temporarily_unavailable"),
			Classified{Kind: KindUnavailable, Message: "temporarily_unavailable: d", Code: "temporarily_unavailable"}},
		{"oauth 500 is internal and hides its description", NewOAuthServerError("db down"),
			Classified{Kind: KindInternal}},
		{"duplicate key wrapped in internal is conflict", NewInternal("create", gorm.ErrDuplicatedKey),
			Classified{Kind: KindConflict, Message: "A record with these values already exists"}},
		{"a row that is gone is not found", NewInternal("delete", ErrGone),
			Classified{Kind: KindNotFound, Message: "The record no longer exists"}},
		{"foreign key violation is validation", NewInternal("create", gorm.ErrForeignKeyViolated),
			Classified{Kind: KindValidation, Message: "A referenced record does not exist"}},
		{"plain error is internal with no message", errors.New("secret detail"), Classified{Kind: KindInternal}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, Classify(tc.err))
		})
	}
}

func TestNewOAuthConstructors_InvalidTargetAndDPoPNonce(t *testing.T) {
	tests := []struct {
		name string
		ctor func(string) *OAuthError
		code string
	}{
		{"invalid_target (RFC 8693)", NewOAuthInvalidTarget, "invalid_target"},
		{"use_dpop_nonce (RFC 9449)", NewOAuthUseDPoPNonce, "use_dpop_nonce"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.ctor("desc")
			assert.Equal(t, tc.code, err.Code)
			assert.Equal(t, "desc", err.Description)
			assert.Equal(t, http.StatusBadRequest, err.StatusCode)
		})
	}
}

func TestOAuthError_RedirectURI_UnparseableFallsBack(t *testing.T) {
	e := NewOAuthAccessDenied("no")
	bad := "http://[::1"
	assert.Equal(t, bad, e.RedirectURI(bad, "s", "https://op.example"), "an unparseable URI is returned unchanged, never half-built")
}

type sqlState string

func (s sqlState) Error() string    { return "ERROR (SQLSTATE " + string(s) + ")" }
func (s sqlState) SQLState() string { return string(s) }

// PLT-066: a value the database cannot store is the caller's mistake.
func TestClassify_RefusedValues(t *testing.T) {
	for state, want := range map[string]string{"22021": "character", "22P05": "character", "22001": "too long", "22003": "out of range"} {
		c := Classify(NewInternal("save failed", sqlState(state)))
		assert.Equal(t, KindValidation, c.Kind, state)
		assert.Contains(t, c.Message, want)
	}
	assert.Equal(t, KindInternal, Classify(NewInternal("save failed", sqlState("40001"))).Kind)

	tooLarge := errors.New("failed to encode args[3]: unable to encode 99999999999 into binary format for int4 (OID 23): 99999999999 is greater than maximum value for int4")
	c := Classify(NewInternal("save failed", tooLarge))
	assert.Equal(t, KindValidation, c.Kind)
	assert.Equal(t, "A number is out of range", c.Message)
}
