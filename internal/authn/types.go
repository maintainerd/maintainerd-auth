package authn

import (
	"encoding/json"

	"github.com/google/uuid"
)

// MFALoginVerifyRequestDTO completes the login MFA second step. `code` carries
// the typed proof (totp/sms/backup_code); `assertion` carries the raw WebAuthn
// assertion JSON (passkey). The challenge token comes from the login response.
type MFALoginVerifyRequestDTO struct {
	ChallengeToken string          `json:"mfa_challenge_token"`
	Method         string          `json:"method"`
	Code           string          `json:"code,omitempty"`
	Assertion      json.RawMessage `json:"assertion,omitempty"`
	RememberDevice bool            `json:"remember_device,omitempty"`
}

// MFALoginChallengeRequestDTO carries just the login MFA challenge token, used
// by the send-SMS and WebAuthn-begin steps.
type MFALoginChallengeRequestDTO struct {
	ChallengeToken string `json:"mfa_challenge_token"`
}

// SendEmailVerificationRequestDTO represents the request payload to (re)send an email verification code.
type SendEmailVerificationRequestDTO struct {
	Email string `json:"email"`
}

// SendEmailVerificationResponseDTO represents the response for a send-verification request.
type SendEmailVerificationResponseDTO struct {
	Message string `json:"message"`
	Success bool   `json:"success"`
}

// VerifyEmailRequestDTO represents the request payload to consume a verification code.
type VerifyEmailRequestDTO struct {
	Email string `json:"email"`
	OTP   string `json:"otp"`
	// Phone is the number given at sign-up, when the same person verifies: it
	// is kept only if it is repeated here (IDP-055).
	Phone string `json:"phone,omitempty"`
}

// VerifyEmailResponseDTO represents the response after a successful verification.
type VerifyEmailResponseDTO struct {
	Message string `json:"message"`
	Success bool   `json:"success"`
}

// ForgotPasswordRequestDTO represents the request payload for forgot password
type ForgotPasswordRequestDTO struct {
	Email string `json:"email"`
	// RequestID is the pending authorize request the user left to reset their
	// password. It rides in the signed reset link so signing in afterwards
	// resumes the relying party's request (UIX-106). Optional.
	RequestID string `json:"request_id,omitempty"`
}

// ForgotPasswordResponseDTO represents the response for forgot password request
type ForgotPasswordResponseDTO struct {
	Message string `json:"message"`
	Success bool   `json:"success"`
}

// Login request payload structure
type LoginRequestDTO struct {
	Username           string `json:"username"`
	Password           string `json:"password"`
	TrustedDeviceToken string `json:"trusted_device_token,omitempty"`
}

// LoginQueryDTO holds login query parameters.
type LoginQueryDTO struct {
	ClientID string `json:"client_id"`
	TenantID string `json:"tenant_id"`
}

// RefreshTokenRequestDTO is the request body for the token refresh endpoint.
// The refresh token may instead be supplied via the refresh-token cookie, in
// which case the body is optional.
type RefreshTokenRequestDTO struct {
	RefreshToken string `json:"refresh_token"`
}

// LoginResponseDTO is the response structure for login operations
type LoginResponseDTO struct {
	AccessToken           string `json:"access_token,omitempty"`
	IDToken               string `json:"id_token,omitempty"`
	RefreshToken          string `json:"refresh_token,omitempty"`
	ExpiresIn             int64  `json:"expires_in,omitempty"`
	TokenType             string `json:"token_type,omitempty"`
	IssuedAt              int64  `json:"issued_at,omitempty"`
	RequirePasswordChange bool   `json:"require_password_change,omitempty"`
	// PasswordChangeParams is the signed query (client_id, token, expires, sig)
	// for the public /reset-password endpoint, sent with RequirePasswordChange
	// so the user can set a new password and sign in again. Not a session.
	PasswordChangeParams map[string]string `json:"password_change_params,omitempty"`
	SessionID            *string           `json:"session_id,omitempty"`
	MFARequired          bool              `json:"mfa_required,omitempty"`
	MFAChallengeToken    *string           `json:"mfa_challenge_token,omitempty"`
	MFAAllowedMethods    []string          `json:"mfa_allowed_methods,omitempty"`
	// MFATOTPDigits is the authenticator code length this tenant uses, 6 or 8.
	//
	// The second login step has to size its code input, and at that point the
	// user is not authenticated, so it cannot read the MFA policy any other way.
	// A client that assumes 6 leaves a totp_digits=8 tenant unable to log in at
	// all: the input caps below the code length. Not sensitive — the user's own
	// authenticator already displays it.
	MFATOTPDigits           int    `json:"mfa_totp_digits,omitempty"`
	TrustedDeviceToken      string `json:"trusted_device_token,omitempty"`
	TrustedDeviceMaxAge     int    `json:"-"`
	CookieSecure            *bool  `json:"-"`
	CookieHTTPOnly          *bool  `json:"-"`
	CookieSameSite          string `json:"-"`
	RefreshTokenMaxAge      int    `json:"-"`
	AccessTokenCookieMaxAge int64  `json:"-"`
}

// SendMagicLinkRequestDTO represents the request payload to send a passwordless
// magic-link login email.
type SendMagicLinkRequestDTO struct {
	Email string `json:"email"`
}

// SendMagicLinkResponseDTO represents the response for a send-magic-link request.
type SendMagicLinkResponseDTO struct {
	Message string `json:"message"`
	Success bool   `json:"success"`
}

// Register request payload structure
type RegisterRequestDTO struct {
	Username     string  `json:"username"`
	Fullname     string  `json:"fullname"`
	Email        *string `json:"email,omitempty"`
	Phone        *string `json:"phone,omitempty"`
	Password     string  `json:"password"`
	CaptchaToken string  `json:"captcha_token,omitempty"`
}

// RegisterInviteRequestDTO is the body of POST /register/invite. The invited
// email is signed into the invite and is the account's email; the username is
// optional and, when omitted, derived from that email (AUN-023).
type RegisterInviteRequestDTO struct {
	Username string `json:"username,omitempty"`
	Password string `json:"password"`
}

// Register query parameters structure
type RegisterQueryDTO struct {
	ClientID         string `json:"client_id"`
	TenantID         string `json:"tenant_id"`
	RegistrationFlow string `json:"registration_flow"`
}

// RegisterInviteQueryDTO holds signed invite registration query parameters.
type RegisterInviteQueryDTO struct {
	ClientID    string `json:"client_id"`
	TenantID    string `json:"tenant_id"`
	InviteToken string `json:"invite_token"`
	Expires     string `json:"expires"`
	Sig         string `json:"sig"`
}

// RegisterResponseDTO is the response structure for registration operations
type RegisterResponseDTO struct {
	AccessToken  string `json:"access_token,omitempty"`
	IDToken      string `json:"id_token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	// EmailVerificationRequired: the account was created pending; no session or
	// tokens were issued. The user verifies the address, then signs in.
	EmailVerificationRequired bool `json:"email_verification_required,omitempty"`
	// SessionID mirrors LoginResponseDTO. Registration signs the user in and now
	// creates a real session, so it reports the same thing login does.
	SessionID               *string `json:"session_id,omitempty"`
	ExpiresIn               int64   `json:"expires_in,omitempty"`
	TokenType               string  `json:"token_type,omitempty"`
	IssuedAt                int64   `json:"issued_at,omitempty"`
	CookieSecure            *bool   `json:"-"`
	CookieHTTPOnly          *bool   `json:"-"`
	CookieSameSite          string  `json:"-"`
	RefreshTokenMaxAge      int     `json:"-"`
	AccessTokenCookieMaxAge int64   `json:"-"`
}

// ResetPasswordRequestDTO represents the request to reset a password
// Token is always extracted from the signed URL, not from request body
type ResetPasswordRequestDTO struct {
	NewPassword string `json:"new_password" example:"NewSecurePassword123!"`
}

// ResetPasswordResponseDTO represents the response after password reset.
type ResetPasswordResponseDTO struct {
	Message string `json:"message" example:"Password has been reset successfully"`
	Success bool   `json:"success" example:"true"`
	// UserUUID is the account whose password changed, for the forced-change
	// sign-in; never serialized.
	UserUUID uuid.UUID `json:"-"`
}

// ResetPasswordContextResponseDTO names the account a live reset link resets,
// so the form can fill its username field and run the password context check.
type ResetPasswordContextResponseDTO struct {
	Username string `json:"username" example:"jdoe"`
	Email    string `json:"email" example:"jdoe@example.com"`
}

// ResetPasswordQueryDTO represents query parameters for signed URL validation.
type ResetPasswordQueryDTO struct {
	Token      string `json:"token"`
	ClientID   string `json:"client_id"`
	ProviderID string `json:"provider_id"`
	Expires    string `json:"expires"`
	Sig        string `json:"sig"`
}

// SMSLoginSendDTO is the request to send a one-time SMS code.
// client_id/tenant_id are passed as query parameters, not in the body.
type SMSLoginSendDTO struct {
	Phone string `json:"phone"`
}

// SMSLoginVerifyDTO is the request to verify an SMS OTP and obtain tokens.
// client_id/tenant_id are passed as query parameters, not in the body.
type SMSLoginVerifyDTO struct {
	Phone string `json:"phone"`
	OTP   string `json:"otp"`
}

// RegistrationContextQueryDTO is the query contract for the public
// signup-requirements read.
type RegistrationContextQueryDTO struct {
	ClientID         string `json:"client_id"`
	TenantID         string `json:"tenant_id"`
	RegistrationFlow string `json:"registration_flow"`
}

// RegistrationContextResponseDTO tells a signup form what to collect.
//
// Intentionally minimal — see RegistrationContextHandler.GetPublic for why roles,
// description, status, is_system, ids and timestamps are all withheld.
type RegistrationContextResponseDTO struct {
	RegistrationFlow     string   `json:"registration_flow"`
	RequiredFields       []string `json:"required_fields"`
	VerificationRequired bool     `json:"verification_required"`
}
