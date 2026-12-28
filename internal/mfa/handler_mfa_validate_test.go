package mfa

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// PLT-030: a malformed SMS or email destination is refused at the boundary,
// before the service books and sends a code to it.
func TestMFAHandler_EnrollRejectsMalformedDestination(t *testing.T) {
	svc := &mockMFAService{
		enrollSMSFn: func(context.Context, int64, string) error {
			t.Fatal("EnrollSMS must not be called with an invalid phone")
			return nil
		},
		enrollEmailOTPFn: func(context.Context, int64, string) error {
			t.Fatal("EnrollEmailOTP must not be called with an invalid email")
			return nil
		},
	}
	h := NewMFAHandler(svc, &mockWebAuthnService{}, manageAnyone{})

	cases := []struct {
		name string
		body string
		call func(http.ResponseWriter, *http.Request)
	}{
		{"sms phone", `{"phone":"call-me-maybe"}`, h.EnrollSMS},
		{"email address", `{"email":"not-an-email"}`, h.EnrollEmailOTP},
		{"empty phone", `{"phone":""}`, h.EnrollSMS},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c.call(rec, authenticatedRawMFARequest(http.MethodPost, "/mfa/enroll", c.body))
			assert.Equal(t, http.StatusBadRequest, rec.Code)
		})
	}
}

// One sub-test per rule of the new MFA DTO validators.
func TestMFARequestDTOs_Validate(t *testing.T) {
	long := strings.Repeat("x", 65)
	cases := []struct {
		name string
		err  error
		ok   bool
	}{
		{"totp ok", TOTPVerifyRequestDTO{Code: "123456"}.Validate(), true},
		{"totp eight digits ok", TOTPVerifyRequestDTO{Code: "12345678"}.Validate(), true},
		{"totp required", TOTPVerifyRequestDTO{}.Validate(), false},
		{"totp non-digit", TOTPVerifyRequestDTO{Code: "12345a"}.Validate(), false},
		{"totp too short", TOTPVerifyRequestDTO{Code: "123"}.Validate(), false},
		{"sms enroll ok", (&SMSEnrollRequestDTO{Phone: "+15551234567"}).Validate(), true},
		{"sms enroll bad phone", (&SMSEnrollRequestDTO{Phone: "abc"}).Validate(), false},
		{"sms verify ok", (&SMSVerifyRequestDTO{Phone: "+15551234567", Code: "123456"}).Validate(), true},
		{"sms verify missing code", (&SMSVerifyRequestDTO{Phone: "+15551234567"}).Validate(), false},
		{"email enroll ok", EmailOTPEnrollRequestDTO{Email: "a@example.com"}.Validate(), true},
		{"email enroll bad", EmailOTPEnrollRequestDTO{Email: "a@"}.Validate(), false},
		{"email verify missing code", EmailOTPVerifyRequestDTO{Email: "a@example.com"}.Validate(), false},
		{"step-up ok", StepUpVerifyRequestDTO{ChallengeToken: "t", Method: "totp", Code: "123456"}.Validate(), true},
		{"step-up missing method", StepUpVerifyRequestDTO{ChallengeToken: "t"}.Validate(), false},
		{"step-up code too long", StepUpVerifyRequestDTO{ChallengeToken: "t", Method: "totp", Code: long}.Validate(), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.ok {
				assert.NoError(t, c.err)
			} else {
				assert.Error(t, c.err)
			}
		})
	}
}
