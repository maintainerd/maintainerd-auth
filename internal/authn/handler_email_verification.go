package authn

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

type EmailVerificationHandler struct {
	emailVerificationService EmailVerificationService
}

func NewEmailVerificationHandler(emailVerificationService EmailVerificationService) *EmailVerificationHandler {
	return &EmailVerificationHandler{
		emailVerificationService: emailVerificationService,
	}
}

// SendVerificationEmailPublic handles client-scoped public resend requests.
func (h *EmailVerificationHandler) SendVerificationEmailPublic(w http.ResponseWriter, r *http.Request) {
	startTime := time.Now()
	sc := extractSecurityContext(r)
	clientIPStr, userAgentStr, requestIDStr := sc.clientIP, sc.userAgent, sc.requestID

	clientID, tenantID, ok := authenticationContextQuery(r)
	if !ok {
		security.LogSecurityEvent(r.Context(), security.SecurityEvent{
			EventType: "email_verification_missing_params",
			ClientIP:  clientIPStr,
			UserAgent: userAgentStr,
			RequestID: requestIDStr,
			Endpoint:  "/email-verification/send",
			Method:    r.Method,
			Timestamp: startTime,
			Details:   "Missing or ambiguous authentication context",
			Severity:  "MEDIUM",
		})
		resp.Error(w, http.StatusBadRequest, "Public email verification requires client_id and does not accept tenant_id")
		return
	}

	h.handleSendVerification(w, r, clientID, tenantID, startTime, sc)
}

func (h *EmailVerificationHandler) handleSendVerification(
	w http.ResponseWriter,
	r *http.Request,
	clientID, providerID *string,
	startTime time.Time,
	sc securityContext,
) {
	clientIPStr, userAgentStr, requestIDStr := sc.clientIP, sc.userAgent, sc.requestID

	var req SendEmailVerificationRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		security.LogSecurityEvent(r.Context(), security.SecurityEvent{
			EventType: "email_verification_invalid_json",
			ClientIP:  clientIPStr,
			UserAgent: userAgentStr,
			RequestID: requestIDStr,
			Endpoint:  "/email-verification/send",
			Method:    r.Method,
			Timestamp: startTime,
			Details:   "Invalid request body",
			Severity:  "MEDIUM",
		})
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		security.LogSecurityEvent(r.Context(), security.SecurityEvent{
			EventType: "email_verification_validation_failure",
			UserID:    req.Email,
			ClientIP:  clientIPStr,
			UserAgent: userAgentStr,
			RequestID: requestIDStr,
			Endpoint:  "/email-verification/send",
			Method:    r.Method,
			Timestamp: startTime,
			Details:   "Request validation failed",
			Severity:  "MEDIUM",
		})
		resp.ValidationError(w, err)
		return
	}

	// The send is the metered side effect, so every request counts.
	throttleKey := emailThrottleKey(publicClientTenant(r.Context(), clientID), "email-verification:send", req.Email)
	if err := security.CountSend(r.Context(), throttleKey); err != nil {
		security.LogSecurityEvent(r.Context(), security.SecurityEvent{
			EventType: "email_verification_rate_limited",
			UserID:    req.Email,
			ClientIP:  clientIPStr,
			UserAgent: userAgentStr,
			RequestID: requestIDStr,
			Endpoint:  "/email-verification/send",
			Method:    r.Method,
			Timestamp: startTime,
			Details:   "Rate limit exceeded for email verification send",
			Severity:  "HIGH",
		})
		resp.Error(w, http.StatusTooManyRequests, "Too many requests. Please try again later.")
		return
	}
	response, err := h.emailVerificationService.SendVerificationEmail(r.Context(), req.Email, clientID, providerID) // nosemgrep
	if err != nil {
		security.LogSecurityEvent(r.Context(), security.SecurityEvent{
			EventType: "email_verification_service_error",
			UserID:    req.Email,
			ClientIP:  clientIPStr,
			UserAgent: userAgentStr,
			RequestID: requestIDStr,
			Endpoint:  "/email-verification/send",
			Method:    r.Method,
			Timestamp: startTime,
			Details:   "Email verification send failed",
			Severity:  "HIGH",
		})
		resp.HandleServiceError(w, r, "Failed to send verification email", err)
		return
	}

	security.LogSecurityEvent(r.Context(), security.SecurityEvent{
		EventType: "email_verification_request",
		UserID:    req.Email,
		ClientIP:  clientIPStr,
		UserAgent: userAgentStr,
		RequestID: requestIDStr,
		Endpoint:  "/email-verification/send",
		Method:    r.Method,
		Timestamp: startTime,
		Details:   "Email verification send processed",
		Severity:  "INFO",
	})

	resp.Success(w, response, "Verification email sent")
}

func (h *EmailVerificationHandler) VerifyEmailPublic(w http.ResponseWriter, r *http.Request) {
	clientID, tenantID, ok := authenticationContextQuery(r)
	if !ok {
		resp.Error(w, http.StatusBadRequest, "Public email verification requires client_id and does not accept tenant_id")
		return
	}
	h.verifyEmail(w, r, clientID, tenantID)
}

func (h *EmailVerificationHandler) verifyEmail(w http.ResponseWriter, r *http.Request, clientID, tenantID *string) {
	startTime := time.Now()
	sc := extractSecurityContext(r)
	clientIPStr, userAgentStr, requestIDStr := sc.clientIP, sc.userAgent, sc.requestID

	var req VerifyEmailRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		security.LogSecurityEvent(r.Context(), security.SecurityEvent{
			EventType: "email_verification_invalid_json",
			ClientIP:  clientIPStr,
			UserAgent: userAgentStr,
			RequestID: requestIDStr,
			Endpoint:  "/email-verification/verify",
			Method:    r.Method,
			Timestamp: startTime,
			Details:   "Invalid request body",
			Severity:  "MEDIUM",
		})
		resp.BadRequestBody(w)
		return
	}

	if err := req.Validate(); err != nil {
		security.LogSecurityEvent(r.Context(), security.SecurityEvent{
			EventType: "email_verification_validation_failure",
			UserID:    req.Email,
			ClientIP:  clientIPStr,
			UserAgent: userAgentStr,
			RequestID: requestIDStr,
			Endpoint:  "/email-verification/verify",
			Method:    r.Method,
			Timestamp: startTime,
			Details:   "Request validation failed",
			Severity:  "MEDIUM",
		})
		resp.ValidationError(w, err)
		return
	}

	throttleKey := emailThrottleKey(publicClientTenant(r.Context(), clientID), "email-verification:verify", req.Email)
	release, err := security.BeginAttempt(r.Context(), throttleKey, security.MaxLoginAttempts)
	if err != nil {
		resp.Error(w, http.StatusTooManyRequests, "Too many requests. Please try again later.")
		return
	}
	defer release()
	if err := security.CheckRateLimit(r.Context(), throttleKey); err != nil {
		security.LogSecurityEvent(r.Context(), security.SecurityEvent{
			EventType: "email_verification_rate_limited",
			UserID:    req.Email,
			ClientIP:  clientIPStr,
			UserAgent: userAgentStr,
			RequestID: requestIDStr,
			Endpoint:  "/email-verification/verify",
			Method:    r.Method,
			Timestamp: startTime,
			Details:   "Rate limit exceeded for email verification consume",
			Severity:  "HIGH",
		})
		resp.Error(w, http.StatusTooManyRequests, "Too many requests. Please try again later.")
		return
	}

	response, err := h.emailVerificationService.VerifyEmail(r.Context(), req.Email, req.OTP, req.Phone, clientID, tenantID) // nosemgrep
	if err != nil {
		security.RecordFailedAttempt(r.Context(), throttleKey)
		resp.HandleServiceError(w, r, "Failed to verify email", err)
		return
	}

	security.ResetFailedAttempts(r.Context(), throttleKey)
	resp.Success(w, response, "Email verified")
}

// emailThrottleKey names the per-address send/verify throttle for one flow in
// one tenant. The address is lower-cased so casing variants share one budget.
func emailThrottleKey(tenantID int64, flow, email string) string {
	return identifierThrottleKey(tenantID, flow, strings.ToLower(strings.TrimSpace(email)))
}

// identifierThrottleKey names a per-identifier abuse throttle (SMS, email
// sends, registration). Phones, emails and usernames are unique only within a
// tenant, so the key starts with the tenant: keyed without it, requests through
// any tenant, the attacker's own included, locked the identifier out of the
// same flow in every tenant (MTN-015). Password login keys the same way.
func identifierThrottleKey(tenantID int64, flow, identifier string) string {
	return fmt.Sprintf("%d:%s:%s", tenantID, flow, identifier)
}

// publicClientTenant is the tenant of the client a public credential request
// names: the request's scope, which the pre-auth gates write from that client
// (MTN-005). 0 when unresolved.
func publicClientTenant(ctx context.Context, clientID *string) int64 {
	scope := tenancy.FromContext(ctx)
	if clientID == nil || scope == nil {
		return 0
	}
	return scope.TenantID
}
