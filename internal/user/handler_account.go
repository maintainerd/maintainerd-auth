package user

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/cookie"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
)

// AccountHandler handles self-service account management operations.
type AccountHandler struct {
	accountService AccountService
	sessionService SessionLister
}

func NewAccountHandler(accountService AccountService, sessionService SessionLister) *AccountHandler {
	return &AccountHandler{accountService: accountService, sessionService: sessionService}
}

// accountPasswordThrottleKey is the shared counter for every /account endpoint
// that verifies current_password: change password, change email, change
// username, delete account.
//
// /account is mounted under the global per-IP limiter only, not the strict auth
// rate-limit group, so without this each of those endpoints is an unmetered
// password-verification oracle for anyone holding a stolen access token. Only
// ChangePassword had a throttle; the other three called security.ComparePassword
// with nothing counting the misses, which made the one throttle pointless — an
// attacker simply guessed against DELETE /account instead. One key for all four
// so the budget cannot be multiplied by rotating endpoints.
//
// The key is deliberately NOT the login lockout key. Feeding this into login
// lockout would let a stolen token lock the victim out of signing in at all,
// turning a confidentiality problem into a denial of service.
func accountPasswordThrottleKey(userUUID uuid.UUID) string {
	return "account-pwd-verify:" + userUUID.String()
}

// checkAccountPasswordThrottle reports whether the caller may attempt another
// password verification, writing the 429 itself when they may not. release is
// called once the outcome is recorded.
func checkAccountPasswordThrottle(w http.ResponseWriter, r *http.Request, userUUID uuid.UUID) (release func(), ok bool) {
	key := accountPasswordThrottleKey(userUUID)
	release, err := security.BeginAttempt(r.Context(), key, security.MaxLoginAttempts)
	if err == nil {
		err = security.CheckRateLimit(r.Context(), key)
	}
	if err != nil {
		release()
		resp.Error(w, http.StatusTooManyRequests, "Too many attempts. Please try again later.")
		return nil, false
	}
	return release, true
}

// GetAccount returns consolidated user information: profile, roles, permissions, tenant.
//
// GET /account
func (h *AccountHandler) GetAccount(w http.ResponseWriter, r *http.Request) {
	auth := middleware.AuthFromRequest(r)
	if auth.User == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var roleNames []string
	permSet := map[string]bool{}

	for _, role := range auth.User.Roles {
		roleNames = append(roleNames, role.Name)
		for _, perm := range role.Permissions {
			permSet[perm.Name] = true
		}
	}

	permissions := make([]string, 0, len(permSet))
	for name := range permSet {
		permissions = append(permissions, name)
	}

	tenant := AccountTenantDTO{}
	graceDays := 0
	if auth.Tenant != nil {
		var err error
		if graceDays, err = h.accountService.DeletionGraceDays(r.Context(), auth.Tenant.TenantID); err != nil {
			resp.HandleServiceError(w, r, "Failed to read the account", err)
			return
		}
		tenant = AccountTenantDTO{
			UUID:        auth.Tenant.TenantUUID.String(),
			Name:        auth.Tenant.Name,
			DisplayName: auth.Tenant.DisplayName,
			// Tenant identifier was dropped; the DNS-safe name is the slug.
			Identifier: auth.Tenant.Name,
		}
	}

	var profiles []AccountProfileDTO
	for _, p := range h.accountService.Profiles(r.Context(), auth.User.UserID) {
		profiles = append(profiles, AccountProfileDTO{
			ProfileID:   p.ProfileUUID.String(),
			FirstName:   p.FirstName,
			LastName:    p.LastName,
			DisplayName: p.DisplayName,
			// The row's real flag: this was hardcoded true, so every profile of
			// a user with several was marked default.
			Default: p.IsDefault,
		})
	}

	resp.Success(w, AccountResponseDTO{
		UserID:        auth.User.UserUUID.String(),
		Username:      auth.User.Username,
		Email:         auth.User.Email,
		Phone:         auth.User.Phone,
		EmailVerified: auth.User.IsEmailVerified,
		PhoneVerified: auth.User.IsPhoneVerified,
		Profiles:      profiles,
		Roles:         roleNames,
		Permissions:   permissions,
		Tenant:        tenant,

		AccountDeletionGraceDays: graceDays,
	}, "Account retrieved")
}

type AccountResponseDTO struct {
	UserID        string              `json:"user_id"`
	Username      string              `json:"username"`
	Email         string              `json:"email"`
	Phone         string              `json:"phone"`
	EmailVerified bool                `json:"email_verified"`
	PhoneVerified bool                `json:"phone_verified"`
	Profiles      []AccountProfileDTO `json:"profiles"`
	Roles         []string            `json:"roles"`
	Permissions   []string            `json:"permissions"`
	Tenant        AccountTenantDTO    `json:"tenant"`
	// AccountDeletionGraceDays is how long DELETE /account waits before the
	// erasure (0 = immediately), so the account page can say so (D1).
	AccountDeletionGraceDays int `json:"account_deletion_grace_days"`
}

type AccountProfileDTO struct {
	ProfileID   string  `json:"profile_id"`
	FirstName   string  `json:"first_name"`
	LastName    *string `json:"last_name,omitempty"`
	DisplayName *string `json:"display_name,omitempty"`
	Default     bool    `json:"default"`
}

type AccountTenantDTO struct {
	UUID        string `json:"tenant_id"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Identifier  string `json:"identifier"`
}

// InitiateEmailChange starts the email change flow by sending an OTP to the new address.
//
// POST /account/email/change
func (h *AccountHandler) InitiateEmailChange(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req ChangeEmailRequestDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	release, ok := checkAccountPasswordThrottle(w, r, user.UserUUID)
	if !ok {
		return
	}
	defer release()

	if err := h.accountService.InitiateEmailChange(r.Context(), user.UserID, req.NewEmail, req.CurrentPassword); err != nil {
		security.RecordFailedAttempt(r.Context(), accountPasswordThrottleKey(user.UserUUID))
		resp.HandleServiceError(w, r, "Failed to initiate email change", err)
		return
	}
	security.ResetFailedAttempts(r.Context(), accountPasswordThrottleKey(user.UserUUID))

	resp.Success(w, nil, "Verification code sent to new email address")
}

// VerifyEmailChange confirms the OTP and applies the new email address.
//
// POST /account/email/verify
func (h *AccountHandler) VerifyEmailChange(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req VerifyEmailChangeDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	if err := h.accountService.VerifyEmailChange(r.Context(), user.UserID, req.OTP); err != nil {
		resp.HandleServiceError(w, r, "Failed to verify email change", err)
		return
	}

	resp.Success(w, nil, "Email address updated successfully")
}

// ChangeUsername updates the authenticated user's username.
//
// PUT /account/username
func (h *AccountHandler) ChangeUsername(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req ChangeUsernameDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	release, ok := checkAccountPasswordThrottle(w, r, user.UserUUID)
	if !ok {
		return
	}
	defer release()

	if err := h.accountService.ChangeUsername(r.Context(), user.UserID, req.NewUsername, req.CurrentPassword); err != nil {
		security.RecordFailedAttempt(r.Context(), accountPasswordThrottleKey(user.UserUUID))
		resp.HandleServiceError(w, r, "Failed to change username", err)
		return
	}
	security.ResetFailedAttempts(r.Context(), accountPasswordThrottleKey(user.UserUUID))

	resp.Success(w, nil, "Username updated successfully")
}

// ChangePassword rotates the authenticated user's own password.
//
// PUT /account/password
func (h *AccountHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req ChangePasswordDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	// Throttle wrong-current-password attempts per user — see
	// accountPasswordThrottleKey for why, and why the budget is shared with the
	// other three /account endpoints that verify a password.
	throttleKey := accountPasswordThrottleKey(user.UserUUID)
	release, ok := checkAccountPasswordThrottle(w, r, user.UserUUID)
	if !ok {
		return
	}
	defer release()

	// The caller's own session, so it can be spared when the others are revoked.
	// Absent (no sid claim) means everything gets revoked — see the service.
	var callerSession *uuid.UUID
	if claims := middleware.JWTClaimsFromRequest(r); claims != nil && claims.SessionID != "" {
		if parsed, err := uuid.Parse(claims.SessionID); err == nil {
			callerSession = &parsed
		}
	}

	result, err := h.accountService.ChangePassword(r.Context(), user.UserID, req.CurrentPassword, req.NewPassword, callerSession)
	if err != nil {
		security.RecordFailedAttempt(r.Context(), throttleKey)
		resp.HandleServiceError(w, r, "Failed to change password", err)
		return
	}
	security.ResetFailedAttempts(r.Context(), throttleKey)

	message := "Password changed successfully"
	if result.ReauthenticationRequired {
		message = "Password changed successfully. Please sign in again."
	}
	resp.Success(w, result, message)
}

// DeleteAccount schedules the authenticated user's account for erasure after
// the tenant's grace period, or erases it now when the period is 0 (D1).
//
// DELETE /account
func (h *AccountHandler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req AccountDeleteDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	release, ok := checkAccountPasswordThrottle(w, r, user.UserUUID)
	if !ok {
		return
	}
	defer release()

	result, err := h.accountService.DeleteAccount(r.Context(), user.UserID, req.CurrentPassword)
	if err != nil {
		security.RecordFailedAttempt(r.Context(), accountPasswordThrottleKey(user.UserUUID))
		resp.HandleServiceError(w, r, "Failed to delete account", err)
		return
	}
	security.ResetFailedAttempts(r.Context(), accountPasswordThrottleKey(user.UserUUID))

	message := "Account deletion scheduled"
	if result.Erased {
		message = "Account deleted"
	}
	resp.Success(w, AccountDeletionResponseDTO{ScheduledFor: result.ScheduledFor, Erased: result.Erased}, message)
}

// CancelAccountDeletion cancels a pending deletion with the emailed token. It
// is unauthenticated (the account is disabled), rate-limited like reset
// password, and every failure answers the same generic error.
//
// POST /account/deletion/cancel
func (h *AccountHandler) CancelAccountDeletion(w http.ResponseWriter, r *http.Request) {
	var req AccountDeletionCancelDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}
	if err := h.accountService.CancelAccountDeletion(r.Context(), req.Token); err != nil {
		resp.Error(w, http.StatusBadRequest, "This cancellation link is invalid or has expired")
		return
	}
	resp.Success(w, nil, "Account deletion cancelled. You can sign in again.")
}

// CancelAccountDeletionAdmin cancels a user's pending deletion (D1).
//
// POST /users/{user_uuid}/deletion/cancel
func (h *AccountHandler) CancelAccountDeletionAdmin(w http.ResponseWriter, r *http.Request) {
	userUUID, err := uuid.Parse(chi.URLParam(r, "user_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid user UUID")
		return
	}
	tenant := tenancy.FromContext(r.Context())
	if tenant == nil {
		resp.TenantNotInContext(w)
		return
	}
	actor := middleware.AuthFromRequest(r).User
	if actor == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	if err := h.accountService.CancelAccountDeletionByAdmin(r.Context(), userUUID, tenant.TenantID, actor.UserID); err != nil {
		resp.HandleServiceError(w, r, "Failed to cancel account deletion", err)
		return
	}
	resp.Success(w, nil, "Account deletion cancelled")
}

// ExportAccountData returns all personal data for the authenticated user.
//
// GET /account/export
func (h *AccountHandler) ExportAccountData(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	data, err := h.accountService.ExportAccountData(r.Context(), user.UserID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to export account data", err)
		return
	}

	resp.Success(w, data, "Account data exported successfully")
}

// Backup-code GENERATION deliberately does not live here — see the note on
// POST /mfa/backup-codes/regenerate in routes.go. Only VerifyBackupCode, the
// unauthenticated recovery half, remains on this handler.

// VerifyBackupCode recovers account access using a backup code (unauthenticated).
//
// POST /recovery/backup-code
func (h *AccountHandler) VerifyBackupCode(w http.ResponseWriter, r *http.Request) {
	var req VerifyBackupCodeDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	tokens, err := h.accountService.VerifyBackupCode(cookie.ContextWithDelivery(r.Context(), r.Header), req)
	if err != nil {
		resp.HandleServiceError(w, r, "Backup code verification failed", err)
		return
	}

	// Cookie mode like every other sign-in (AUN-008, UIX-102).
	resp.SuccessWithCookies(w, r, tokens, "Account recovered successfully")
}

// SendPhoneVerification sends an SMS OTP to the given phone so the authenticated
// user can verify ownership of the number.
//
// POST /account/phone/send-verification
func (h *AccountHandler) SendPhoneVerification(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req SendPhoneVerificationDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	if err := h.accountService.SendPhoneVerification(r.Context(), user.UserID, req.Phone); err != nil {
		resp.HandleServiceError(w, r, "Failed to send phone verification code", err)
		return
	}

	resp.Success(w, nil, "Verification code sent to phone number")
}

// VerifyPhone confirms an SMS OTP and marks the authenticated user's phone verified.
//
// POST /account/phone/verify
func (h *AccountHandler) VerifyPhone(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	var req VerifyPhoneDTO
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		resp.BadRequestBody(w)
		return
	}
	if err := req.Validate(); err != nil {
		resp.ValidationError(w, err)
		return
	}

	if err := h.accountService.VerifyPhone(r.Context(), user.UserID, req.Phone, req.Code); err != nil {
		resp.HandleServiceError(w, r, "Failed to verify phone number", err)
		return
	}

	resp.Success(w, nil, "Phone number verified successfully")
}

// ListSessions returns all active sessions for the authenticated user.
//
// GET /account/sessions
func (h *AccountHandler) ListSessions(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	sessions, err := h.sessionService.ListSessions(r.Context(), user.UserID)
	if err != nil {
		resp.HandleServiceError(w, r, "Failed to list sessions", err)
		return
	}

	if caller := callerSession(r); caller != uuid.Nil {
		for _, s := range sessions {
			s.IsCurrent = s.SessionID == caller.String()
		}
	}

	resp.Success(w, sessions, "Sessions retrieved successfully")
}

// callerSession is the session this request arrived on, read from the SIGNED
// `sid` claim rather than any request-supplied value, or uuid.Nil.
func callerSession(r *http.Request) uuid.UUID {
	claims := middleware.JWTClaimsFromRequest(r)
	if claims == nil {
		return uuid.Nil
	}
	id, err := uuid.Parse(claims.SessionID)
	if err != nil {
		return uuid.Nil
	}
	return id
}

// RevokeSession revokes a single session by UUID for the authenticated user.
//
// DELETE /account/sessions/{session_uuid}
func (h *AccountHandler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	sessionUUID, err := uuid.Parse(chi.URLParam(r, "session_uuid"))
	if err != nil {
		resp.Error(w, http.StatusBadRequest, "Invalid session UUID")
		return
	}

	if err := h.accountService.RevokeSession(r.Context(), user.UserID, sessionUUID); err != nil {
		resp.HandleServiceError(w, r, "Failed to revoke session", err)
		return
	}

	resp.Success(w, nil, "Session revoked successfully")
}

// RevokeAllSessions revokes every active session for the authenticated user.
//
// DELETE /account/sessions
func (h *AccountHandler) RevokeAllSessions(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	if err := h.accountService.RevokeAllSessions(r.Context(), user.UserID); err != nil {
		resp.HandleServiceError(w, r, "Failed to revoke all sessions", err)
		return
	}

	resp.Success(w, nil, "All sessions revoked successfully")
}

// RevokeOtherSessions revokes every session for the authenticated user except
// the one this request arrived on.
//
// DELETE /account/sessions/others
//
// A separate endpoint rather than a flag on DELETE /account/sessions: the two
// have genuinely different blast radii, and a flag makes the destructive
// variant the behaviour you get whenever the flag is dropped, mistyped, or
// stripped by a proxy. A distinct path cannot be reached by accident, and it
// leaves the existing sign-out-everywhere contract byte-for-byte unchanged for
// the credential-change flows that depend on it.
func (h *AccountHandler) RevokeOtherSessions(w http.ResponseWriter, r *http.Request) {
	user := middleware.AuthFromRequest(r).User
	if user == nil {
		resp.Error(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	if err := h.accountService.RevokeOtherSessions(r.Context(), user.UserID, callerSession(r)); err != nil {
		resp.HandleServiceError(w, r, "Failed to revoke other sessions", err)
		return
	}

	resp.Success(w, nil, "Other sessions revoked successfully")
}
