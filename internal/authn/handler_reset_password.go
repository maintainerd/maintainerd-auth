package authn

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/signedurl"
)

type ResetPasswordHandler struct {
	resetPasswordService ResetPasswordService
	// loginService signs the user in after a forced change (PasswordChangeLoginPublic).
	loginService LoginService
}

// NewResetPasswordHandler builds the handler. loginService is optional; without
// it /login/password-change is not served.
func NewResetPasswordHandler(resetPasswordService ResetPasswordService, loginService ...LoginService) *ResetPasswordHandler {
	h := &ResetPasswordHandler{resetPasswordService: resetPasswordService}
	if len(loginService) > 0 {
		h.loginService = loginService[0]
	}
	return h
}

func (h *ResetPasswordHandler) ResetPasswordPublic(w http.ResponseWriter, r *http.Request) {
	response, _, ok := h.resetFromSignedURL(w, r, "/reset-password", false)
	if ok {
		resp.Success(w, response, "Password reset successfully")
	}
}

// ResetPasswordContextPublic names the account a signed reset link resets
// (username and email), so the reset form can fill its hidden username field
// for password managers and check the new password against it (UIX-113). The
// token is read, never spent; a bad signature, a dead token, a spent token or
// an inactive account all answer alike.
func (h *ResetPasswordHandler) ResetPasswordContextPublic(w http.ResponseWriter, r *http.Request) {
	signedParams, err := signedurl.ValidateSignedURL(signedurl.PurposeResetPassword, r.URL.Query())
	clientID, token := signedParams["client_id"], signedParams["token"]
	if err != nil || clientID == "" || signedParams["tenant_id"] != "" || token == "" {
		resp.Error(w, http.StatusBadRequest, resetLinkInvalidMessage)
		return
	}
	// Same per-token lockout as the reset itself, so the read is no faster probe.
	if err := security.CheckRateLimit(token); err != nil {
		resp.Error(w, http.StatusTooManyRequests, "Too many requests. Please try again later.")
		return
	}
	account, err := h.resetPasswordService.ResetPasswordContext(r.Context(), token, &clientID) // nosemgrep
	if err != nil {
		security.RecordFailedAttempt(token)
		resp.HandleServiceError(w, r, resetLinkInvalidMessage, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	resp.Success(w, account, "Reset link is valid")
}

// PasswordChangeLoginPublic finishes a forced password change that login
// answered with require_password_change (AUN-022, UIX-101): it sets the new
// password exactly as /reset-password does, then issues the session with the
// factors the login already proved, so the user is not asked for MFA twice.
// Only a login-issued ticket (signed amr) is accepted; an emailed reset link
// is not a sign-in.
func (h *ResetPasswordHandler) PasswordChangeLoginPublic(w http.ResponseWriter, r *http.Request) {
	if h.loginService == nil {
		resp.Error(w, http.StatusNotFound, "Not found")
		return
	}
	response, signedParams, ok := h.resetFromSignedURL(w, r, "/login/password-change", true)
	if !ok {
		return
	}
	tokenResponse, err := h.loginService.IssuePasswordChangeSession(
		r.Context(), response.UserUUID, signedParams["client_id"], strings.Split(signedParams[passwordChangeTicketAMRParam], ","),
	)
	if err != nil {
		resp.HandleServiceError(w, r, "Password changed; sign in with the new password", err)
		return
	}
	resp.SuccessWithCookies(w, r, tokenResponse, "Password changed")
}

// resetFromSignedURL validates the signed ticket and body and sets the new
// password, writing the error response itself when it fails. loginTicket
// requires the amr parameter only a login-issued ticket carries.
func (h *ResetPasswordHandler) resetFromSignedURL(w http.ResponseWriter, r *http.Request, endpoint string, loginTicket bool) (*ResetPasswordResponseDTO, map[string]string, bool) {
	startTime := time.Now()

	// Extract security context
	clientIP := r.Context().Value(middleware.ClientIPKey)
	userAgent := r.Context().Value(middleware.UserAgentKey)
	requestID := r.Context().Value(middleware.RequestIDKey)

	// Convert context values to strings safely
	clientIPStr := ""
	userAgentStr := ""
	requestIDStr := ""

	if clientIP != nil {
		clientIPStr = clientIP.(string)
	}
	if userAgent != nil {
		userAgentStr = userAgent.(string)
	}
	if requestID != nil {
		requestIDStr = requestID.(string)
	}

	// Validate signed URL parameters first (security critical)
	signedParams, err := signedurl.ValidateSignedURL(signedurl.PurposeResetPassword, r.URL.Query())
	if err != nil {
		security.LogSecurityEvent(security.SecurityEvent{
			EventType: "reset_password_invalid_signature",
			ClientIP:  clientIPStr,
			UserAgent: userAgentStr,
			RequestID: requestIDStr,
			Endpoint:  endpoint,
			Method:    r.Method,
			Timestamp: startTime,
			Details:   "Invalid signed URL",
			Severity:  "HIGH",
		})
		resp.Error(w, http.StatusBadRequest, "Invalid or expired reset link")
		return nil, nil, false
	}

	// Extract validated parameters from signed URL
	clientID := signedParams["client_id"]
	tenantID := signedParams["tenant_id"]
	urlToken := signedParams["token"]

	if clientID == "" || tenantID != "" || urlToken == "" || (loginTicket && signedParams[passwordChangeTicketAMRParam] == "") {
		security.LogSecurityEvent(security.SecurityEvent{
			EventType: "reset_password_missing_signed_params",
			ClientIP:  clientIPStr,
			UserAgent: userAgentStr,
			RequestID: requestIDStr,
			Endpoint:  endpoint,
			Method:    r.Method,
			Timestamp: startTime,
			Details:   "Missing required parameters in signed URL",
			Severity:  "HIGH",
		})
		resp.Error(w, http.StatusBadRequest, "Invalid reset link parameters")
		return nil, nil, false
	}

	// Parse request body
	var req ResetPasswordRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		security.LogSecurityEvent(security.SecurityEvent{
			EventType: "reset_password_invalid_json",
			ClientIP:  clientIPStr,
			UserAgent: userAgentStr,
			RequestID: requestIDStr,
			Endpoint:  endpoint,
			Method:    r.Method,
			Timestamp: startTime,
			Details:   "Invalid request body",
			Severity:  "MEDIUM",
		})
		resp.BadRequestBody(w)
		return nil, nil, false
	}

	// Validate request
	if err := req.Validate(); err != nil {
		security.LogSecurityEvent(security.SecurityEvent{
			EventType: "reset_password_validation_failure",
			UserID:    resetTokenLogRef(urlToken),
			ClientIP:  clientIPStr,
			UserAgent: userAgentStr,
			RequestID: requestIDStr,
			Endpoint:  endpoint,
			Method:    r.Method,
			Timestamp: startTime,
			Details:   "Request validation failed",
			Severity:  "MEDIUM",
		})
		resp.ValidationError(w, err)
		return nil, nil, false
	}

	// Use token from signed URL (more secure) - no fallback needed for public route
	token := urlToken

	// Rate limiting check to prevent abuse
	if err := security.CheckRateLimit(token); err != nil {
		security.LogSecurityEvent(security.SecurityEvent{
			EventType: "reset_password_rate_limited",
			UserID:    resetTokenLogRef(token),
			ClientIP:  clientIPStr,
			UserAgent: userAgentStr,
			RequestID: requestIDStr,
			Endpoint:  endpoint,
			Method:    r.Method,
			Timestamp: startTime,
			Details:   "Rate limit exceeded for password reset",
			Severity:  "HIGH",
		})
		resp.Error(w, http.StatusTooManyRequests, "Too many requests. Please try again later.")
		return nil, nil, false
	}

	// Process reset password request
	response, err := h.resetPasswordService.ResetPassword(r.Context(), token, req.NewPassword, stringPtrOrNil(clientID), nil) // nosemgrep
	if err != nil {
		security.LogSecurityEvent(security.SecurityEvent{
			EventType: "reset_password_service_error",
			UserID:    resetTokenLogRef(token),
			ClientIP:  clientIPStr,
			UserAgent: userAgentStr,
			RequestID: requestIDStr,
			Endpoint:  endpoint,
			Method:    r.Method,
			Timestamp: startTime,
			Details:   "Password reset failed",
			Severity:  "HIGH",
		})
		security.RecordFailedAttempt(token)
		resp.HandleServiceError(w, r, "Failed to reset password", err)
		return nil, nil, false
	}

	// authevent.Log successful password reset
	security.LogSecurityEvent(security.SecurityEvent{
		EventType: "reset_password_success",
		UserID:    resetTokenLogRef(token),
		ClientIP:  clientIPStr,
		UserAgent: userAgentStr,
		RequestID: requestIDStr,
		Endpoint:  endpoint,
		Method:    r.Method,
		Timestamp: startTime,
		Details:   "Password reset completed successfully",
		Severity:  "INFO",
	})

	return response, signedParams, true
}

// resetTokenLogRef returns a short, non-reversible reference for a reset token.
//
// The raw token is a BEARER CREDENTIAL. Logging it — as this file did in four
// places — hands anyone with log or SIEM access a working account-takeover token
// while it is still valid. A truncated hash keeps log lines correlatable for a
// single attempt without being usable to perform the reset.
func resetTokenLogRef(token string) string {
	if token == "" {
		return "none"
	}
	// Not a password hash: the token is 32 random bytes (generateSecureToken), so a truncated SHA-256 cannot be brute-forced back.
	sum := sha256.Sum256([]byte(token))
	return "reset:" + hex.EncodeToString(sum[:4])
}
