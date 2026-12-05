package user

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/auditlog"
	"github.com/maintainerd/maintainerd-auth/internal/platform/middleware"
	resp "github.com/maintainerd/maintainerd-auth/internal/platform/response"
	"github.com/maintainerd/maintainerd-auth/internal/platform/security"
	"github.com/maintainerd/maintainerd-auth/internal/platform/tenancy"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
)

// AccountHandler handles self-service account management operations.
type AccountHandler struct {
	accountService AccountService
	sessionService SessionService
	profileRepo    ProfileRepository
	auditLogger    auditlog.ManagementAuditLogger
}

func NewAccountHandler(accountService AccountService, sessionService SessionService, profileRepo ProfileRepository) *AccountHandler {
	return &AccountHandler{accountService: accountService, sessionService: sessionService, profileRepo: profileRepo}
}

// SetAuditLogger injects the audit logger (called by the wiring layer).
func (h *AccountHandler) SetAuditLogger(l auditlog.ManagementAuditLogger) { h.auditLogger = l }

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
// password verification, writing the 429 itself when they may not.
func checkAccountPasswordThrottle(w http.ResponseWriter, userUUID uuid.UUID) bool {
	if err := security.CheckRateLimit(accountPasswordThrottleKey(userUUID)); err != nil {
		resp.Error(w, http.StatusTooManyRequests, "Too many attempts. Please try again later.")
		return false
	}
	return true
}

func (h *AccountHandler) logAudit(r *http.Request, tenantID int64, actorUserID *int64, action, resourceType, resourceID string, resourceUUID *uuid.UUID, changes, outcome string) {
	auditlog.Record(r, h.auditLogger, tenantID, actorUserID, action, resourceType, resourceID, resourceUUID, changes, outcome)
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
		graceDays = h.accountService.DeletionGraceDays(r.Context(), auth.Tenant.TenantID)
		tenant = AccountTenantDTO{
			UUID:        auth.Tenant.TenantUUID.String(),
			Name:        auth.Tenant.Name,
			DisplayName: auth.Tenant.DisplayName,
			// Tenant identifier was dropped; the DNS-safe name is the slug.
			Identifier: auth.Tenant.Name,
		}
	}

	var profiles []AccountProfileDTO
	if h.profileRepo != nil {
		if result, err := h.profileRepo.FindAllByUserID(r.Context(), ProfileRepositoryGetFilter{UserID: auth.User.UserID}); err == nil {
			for _, p := range result.Data {
				profiles = append(profiles, AccountProfileDTO{
					ProfileID:   p.ProfileUUID.String(),
					FirstName:   p.FirstName,
					LastName:    p.LastName,
					DisplayName: p.DisplayName,
					// Report the row's real flag. This was hardcoded true, so a
					// user with several profiles had every one of them marked
					// default — the field was unusable for the one thing it exists
					// to say.
					Default: p.IsDefault,
				})
			}
		}
	}

	resp.Success(w, AccountResponseDTO{
		UserID:        auth.User.UserUUID.String(),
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

	if !checkAccountPasswordThrottle(w, user.UserUUID) {
		return
	}

	if err := h.accountService.InitiateEmailChange(r.Context(), user.UserID, req.NewEmail, req.CurrentPassword); err != nil {
		security.RecordFailedAttempt(accountPasswordThrottleKey(user.UserUUID))
		resp.HandleServiceError(w, r, "Failed to initiate email change", err)
		return
	}
	security.ResetFailedAttempts(accountPasswordThrottleKey(user.UserUUID))

	tenantIDIEC := int64(0)
	if t := tenancy.FromContext(r.Context()); t != nil {
		tenantIDIEC = t.TenantID
	}
	actorUserIDIEC := &user.UserID
	changesJSONIEC, _ := json.Marshal(map[string]any{"update": map[string]any{"new_email": req.NewEmail}})
	userUUIDIEC := user.UserUUID
	h.logAudit(r, tenantIDIEC, actorUserIDIEC, "account.initiate_email_change", "account", userUUIDIEC.String(), &userUUIDIEC, string(changesJSONIEC), "success")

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

	tenantIDVEC := int64(0)
	if t := tenancy.FromContext(r.Context()); t != nil {
		tenantIDVEC = t.TenantID
	}
	actorUserIDVEC := &user.UserID
	changesJSONVEC, _ := json.Marshal(map[string]any{"update": map[string]any{"email_changed": true}})
	userUUIDVEC := user.UserUUID
	h.logAudit(r, tenantIDVEC, actorUserIDVEC, "account.verify_email_change", "account", userUUIDVEC.String(), &userUUIDVEC, string(changesJSONVEC), "success")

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

	if !checkAccountPasswordThrottle(w, user.UserUUID) {
		return
	}

	if err := h.accountService.ChangeUsername(r.Context(), user.UserID, req.NewUsername, req.CurrentPassword); err != nil {
		security.RecordFailedAttempt(accountPasswordThrottleKey(user.UserUUID))
		resp.HandleServiceError(w, r, "Failed to change username", err)
		return
	}
	security.ResetFailedAttempts(accountPasswordThrottleKey(user.UserUUID))

	tenantIDCU := int64(0)
	if t := tenancy.FromContext(r.Context()); t != nil {
		tenantIDCU = t.TenantID
	}
	actorUserIDCU := &user.UserID
	changesJSONCU, _ := json.Marshal(map[string]any{"update": map[string]any{"new_username": req.NewUsername}})
	userUUIDCU := user.UserUUID
	h.logAudit(r, tenantIDCU, actorUserIDCU, "account.change_username", "account", userUUIDCU.String(), &userUUIDCU, string(changesJSONCU), "success")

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
	if err := security.CheckRateLimit(throttleKey); err != nil {
		resp.Error(w, http.StatusTooManyRequests, "Too many password change attempts. Please try again later.")
		return
	}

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
		security.RecordFailedAttempt(throttleKey)
		resp.HandleServiceError(w, r, "Failed to change password", err)
		return
	}
	security.ResetFailedAttempts(throttleKey)

	tenantIDCP := int64(0)
	if t := tenancy.FromContext(r.Context()); t != nil {
		tenantIDCP = t.TenantID
	}
	actorUserIDCP := &user.UserID
	// The audit record carries no password material of any kind — not the value,
	// not its length, not a prefix.
	changesJSONCP, _ := json.Marshal(map[string]any{"update": map[string]any{"password_changed": true}})
	userUUIDCP := user.UserUUID
	h.logAudit(r, tenantIDCP, actorUserIDCP, "account.change_password", "account", userUUIDCP.String(), &userUUIDCP, string(changesJSONCP), "success")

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

	if !checkAccountPasswordThrottle(w, user.UserUUID) {
		return
	}

	result, err := h.accountService.DeleteAccount(r.Context(), user.UserID, req.CurrentPassword)
	if err != nil {
		security.RecordFailedAttempt(accountPasswordThrottleKey(user.UserUUID))
		resp.HandleServiceError(w, r, "Failed to delete account", err)
		return
	}
	security.ResetFailedAttempts(accountPasswordThrottleKey(user.UserUUID))

	tenantIDDA := int64(0)
	if t := tenancy.FromContext(r.Context()); t != nil {
		tenantIDDA = t.TenantID
	}
	actorUserIDDA := &user.UserID
	changesJSONDA, _ := json.Marshal(map[string]any{"update": map[string]any{
		"deletion_scheduled_for": result.ScheduledFor, "erased": result.Erased,
	}})
	userUUIDDA := user.UserUUID
	h.logAudit(r, tenantIDDA, actorUserIDDA, "account.delete", "account", userUUIDDA.String(), &userUUIDDA, string(changesJSONDA), "success")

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
	changesJSON, _ := json.Marshal(map[string]any{"update": map[string]any{"deletion": "cancelled"}})
	h.logAudit(r, tenant.TenantID, &actor.UserID, "user.deletion_cancel", "user", userUUID.String(), &userUUID, string(changesJSON), "success")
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

	tokens, err := h.accountService.VerifyBackupCode(r.Context(), req)
	if err != nil {
		resp.HandleServiceError(w, r, "Backup code verification failed", err)
		return
	}

	changesJSONVBC, _ := json.Marshal(map[string]any{"update": map[string]any{"backup_code_used": true}})
	h.logAudit(r, 0, nil, "account.verify_backup_code", "account", "", nil, string(changesJSONVBC), "success")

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

	tenantIDSPV := int64(0)
	if t := tenancy.FromContext(r.Context()); t != nil {
		tenantIDSPV = t.TenantID
	}
	actorUserIDSPV := &user.UserID
	changesJSONSPV, _ := json.Marshal(map[string]any{"update": map[string]any{"phone": req.Phone}})
	userUUIDSPV := user.UserUUID
	h.logAudit(r, tenantIDSPV, actorUserIDSPV, "account.send_phone_verification", "account", userUUIDSPV.String(), &userUUIDSPV, string(changesJSONSPV), "success")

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

	tenantIDVPh := int64(0)
	if t := tenancy.FromContext(r.Context()); t != nil {
		tenantIDVPh = t.TenantID
	}
	actorUserIDVPh := &user.UserID
	changesJSONVPh, _ := json.Marshal(map[string]any{"update": map[string]any{"phone": req.Phone, "is_phone_verified": true}})
	userUUIDVPh := user.UserUUID
	h.logAudit(r, tenantIDVPh, actorUserIDVPh, "account.verify_phone", "account", userUUIDVPh.String(), &userUUIDVPh, string(changesJSONVPh), "success")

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

	resp.Success(w, sessions, "Sessions retrieved successfully")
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

	if err := h.sessionService.RevokeSession(r.Context(), user.UserID, sessionUUID); err != nil {
		resp.HandleServiceError(w, r, "Failed to revoke session", err)
		return
	}

	tenantIDRS := int64(0)
	if t := tenancy.FromContext(r.Context()); t != nil {
		tenantIDRS = t.TenantID
	}
	actorUserIDRS := &user.UserID
	changesJSONRS, _ := json.Marshal(map[string]any{"update": map[string]any{"session_id": sessionUUID.String()}})
	sessionUUIDRef := sessionUUID
	h.logAudit(r, tenantIDRS, actorUserIDRS, "account.revoke_session", "session", sessionUUID.String(), &sessionUUIDRef, string(changesJSONRS), "success")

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

	if err := h.sessionService.RevokeAllSessions(r.Context(), user.UserID, shared.SessionRevokeUserRevoke); err != nil {
		resp.HandleServiceError(w, r, "Failed to revoke all sessions", err)
		return
	}

	tenantIDRAS := int64(0)
	if t := tenancy.FromContext(r.Context()); t != nil {
		tenantIDRAS = t.TenantID
	}
	actorUserIDRAS := &user.UserID
	changesJSONRAS, _ := json.Marshal(map[string]any{"update": map[string]any{"all_sessions_revoked": true}})
	userUUIDRAS := user.UserUUID
	h.logAudit(r, tenantIDRAS, actorUserIDRAS, "account.revoke_all_sessions", "account", userUUIDRAS.String(), &userUUIDRAS, string(changesJSONRAS), "success")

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

	// The caller's own session, read from the SIGNED `sid` claim rather than any
	// request-supplied value — otherwise a caller could nominate someone else's
	// session as the one to spare.
	var callerSession uuid.UUID
	if claims := middleware.JWTClaimsFromRequest(r); claims != nil && claims.SessionID != "" {
		if parsed, err := uuid.Parse(claims.SessionID); err == nil {
			callerSession = parsed
		}
	}

	if err := h.accountService.RevokeOtherSessions(r.Context(), user.UserID, callerSession); err != nil {
		resp.HandleServiceError(w, r, "Failed to revoke other sessions", err)
		return
	}

	tenantIDROS := int64(0)
	if t := tenancy.FromContext(r.Context()); t != nil {
		tenantIDROS = t.TenantID
	}
	actorUserIDROS := &user.UserID
	changesJSONROS, _ := json.Marshal(map[string]any{"update": map[string]any{"other_sessions_revoked": true}})
	userUUIDROS := user.UserUUID
	h.logAudit(r, tenantIDROS, actorUserIDROS, "account.revoke_other_sessions", "account", userUUIDROS.String(), &userUUIDROS, string(changesJSONROS), "success")

	resp.Success(w, nil, "Other sessions revoked successfully")
}
