package user

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/maintainerd/maintainerd-auth/internal/platform/apperror"
	"github.com/maintainerd/maintainerd-auth/internal/shared"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// AnonymizeUser implements the GDPR Article 17 erasure cascade. Runs in a single
// transaction so the anonymization is all-or-nothing.
//
// Schema-reconciled deviations from the plan's field list:
//   - users.phone is VARCHAR(20) and cannot hold "deleted_{uuid}@erased"; the
//     PII is removed by setting it NULL instead.
//   - users.pending_email no longer exists (removed in section 1.4), so there is
//     nothing to null there.
//   - auth_events and management_audit_log carry only integer user-id FKs (no
//     PII) and are immutable (BEFORE UPDATE triggers raise). They are left as-is;
//     the referenced user row is already scrubbed, so no PII is reachable.
func (s *userService) AnonymizeUser(ctx context.Context, userID int64) error {
	ctx, span := tracer.Start(ctx, "user.anonymize")
	defer span.End()
	span.SetAttributes(attribute.Int64("user.id", userID))

	erasedID := uuid.NewString()
	placeholder := fmt.Sprintf("deleted_%s@erased", erasedID)

	// The cached user context is keyed by identity sub; read the subs before the
	// identities are deleted so the cache can be dropped after commit (IDP-019).
	var identities []UserIdentity
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Where("user_id = ?", userID).Find(&identities).Error; e != nil {
			return e
		}
		// The identifiers as they were, to find them in the audit trail below.
		var original User
		if e := tx.Unscoped().Select("user_id", "user_uuid", "username", "email", "phone").
			Where("user_id = ?", userID).Take(&original).Error; e != nil {
			return e
		}
		// users: scrub the sign-in identity + credential, clear the MFA /
		// verification flags so nothing implies a usable factor survives, and
		// deactivate the account so it no longer lists as active. Unscoped: an
		// admin soft-delete keeps every column, so a soft-deleted account is
		// erased too (IDP-019).
		if e := tx.Unscoped().Model(&User{}).Where("user_id = ?", userID).Updates(map[string]any{
			"status":              shared.StatusInactive,
			"email":               placeholder,
			"username":            "deleted_" + erasedID, // no '@': chk_users_username_no_at
			"phone":               nil,
			"password":            nil,
			"is_email_verified":   false,
			"is_phone_verified":   false,
			"is_totp_enabled":     false,
			"is_webauthn_enabled": false,
			"metadata":            datatypes.JSON(`{}`),
			"external_id":         nil,
			"last_login_at":       nil,
			// Erased: nothing is pending any more (D1).
			"deletion_requested_at":  nil,
			"deletion_scheduled_for": nil,
		}).Error; e != nil {
			return e
		}

		// profiles (including soft-deleted ones): scrub names, avatar and the
		// remaining personal fields.
		if e := tx.Unscoped().Model(&Profile{}).Where("user_id = ?", userID).Updates(map[string]any{
			"first_name":   "Erased",
			"middle_name":  nil,
			"last_name":    nil,
			"display_name": nil,
			"profile_url":  nil,
			"birthdate":    nil,
			"gender":       nil,
			"metadata":     datatypes.JSON(`{}`),
		}).Error; e != nil {
			return e
		}

		// Pending account links (the upstream email and claims of a provider the
		// user was asked to link) and lockout records (IP addresses) carry PII too.
		if e := tx.Exec("DELETE FROM account_link_requests WHERE existing_user_id = ?", userID).Error; e != nil {
			return e
		}
		if e := tx.Exec("DELETE FROM user_lockouts WHERE user_id = ?", userID).Error; e != nil {
			return e
		}

		// profile_pictures: remove stored avatar blobs (keyed by profile, not user).
		if e := tx.Exec(
			"DELETE FROM profile_pictures WHERE profile_id IN (SELECT profile_id FROM profiles WHERE user_id = ?)",
			userID,
		).Error; e != nil {
			return e
		}

		// Federated linkages, MFA factors, trusted devices and one-time
		// credentials all carry PII (external subject ids, phone numbers, emails,
		// public keys, device names, OTP codes) and must be removed outright.
		// Deleting user_identities also stops a federated re-login from resolving
		// the erased user — it re-provisions a fresh account instead — and frees
		// the (tenant, sub) uniqueness so re-provisioning can't collide.
		for _, table := range []string{
			"user_identities",
			"user_mfa_emails",
			"user_mfa_phones",
			"user_mfa_totp_secrets",
			"user_mfa_webauthn_credentials",
			"user_mfa_backup_codes",
			"webauthn_challenges",
			"user_trusted_devices",
			"user_tokens",
			"user_otps",
			"user_password_history",
			"user_settings",
		} {
			if e := tx.Exec("DELETE FROM "+table+" WHERE user_id = ?", userID).Error; e != nil {
				return e
			}
		}

		s.notifyLogout(ctx, userID)
		// user_sessions: scrub network PII AND revoke every active session, so no
		// login survives erasure. COALESCE preserves an existing revocation.
		if e := tx.Exec(
			"UPDATE user_sessions SET ip_address = NULL, user_agent = NULL, "+
				"revoked_at = COALESCE(revoked_at, now()), revoked_reason = COALESCE(revoked_reason, ?) "+
				"WHERE user_id = ?",
			shared.SessionRevokeUserRevoke, userID,
		).Error; e != nil {
			return e
		}

		// oauth_refresh_tokens: revoke every outstanding refresh token.
		if e := tx.Exec(
			"UPDATE oauth_refresh_tokens SET is_revoked = true, revoked_at = now() WHERE user_id = ? AND is_revoked = false",
			userID,
		).Error; e != nil {
			return e
		}

		// user_consents: keep the consent ledger (legal proof of consent) but
		// scrub the network PII recorded alongside it.
		if e := tx.Table("user_consents").Where("user_id = ?", userID).Updates(map[string]any{
			"ip_address": nil,
			"user_agent": nil,
		}).Error; e != nil {
			return e
		}

		return pseudonymiseAuditTrail(tx, &original)
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "anonymize failed")
		return apperror.NewInternal("failed to anonymize user", err)
	}
	s.invalidateUserCache(ctx, identities)

	span.SetStatus(codes.Ok, "")
	return nil
}

// auditIdentifierBoundary keeps a match to a whole identifier: "bob" must not
// hit "bobby" or "bob@example.com" (PostgreSQL ARE lookarounds).
const auditIdentifierBoundary = `[[:alnum:]_.@+-]`

// pseudonymiseAuditTrail removes the erased user's personal data from the
// audit trail while keeping every row (IDP-019, GDPR Art. 17(3)(b)/(e) and
// Art. 4(5)): the rows still prove what happened, but no longer say who.
//
//   - The user's own network data (IP, user agent) on rows they acted in is
//     cleared (auth_events.ip_address is NOT NULL, so it becomes 0.0.0.0).
//   - Their username, email and phone are replaced by "[erased]" in the free
//     text and JSON of every row about them (as actor, target or subject).
//   - actor/target ids stay: they now point at the anonymised account, which
//     is pseudonymous on its own.
//
// auth_events and management_audit_log are immutable; the transaction-local
// 'erasure' setting is the one exemption their triggers allow for this.
func pseudonymiseAuditTrail(tx *gorm.DB, u *User) error {
	var ids []string
	for _, v := range []string{u.Username, u.Email, u.Phone} {
		if v = strings.TrimSpace(v); v != "" {
			ids = append(ids, regexp.QuoteMeta(v))
		}
	}
	pattern := ""
	if len(ids) > 0 {
		pattern = "(?<!" + auditIdentifierBoundary + ")(" + strings.Join(ids, "|") + ")(?!" + auditIdentifierBoundary + ")"
	}
	// scrub(col) replaces the identifiers in a text column; a no-op without any.
	scrub := func(col string) string {
		if pattern == "" {
			return col
		}
		return "regexp_replace(" + col + ", @pattern, '[erased]', 'gi')"
	}
	scrubJSON := func(col string) string {
		if pattern == "" {
			return col
		}
		return "regexp_replace(" + col + "::text, @pattern, '[erased]', 'gi')::jsonb"
	}
	args := map[string]any{"uid": u.UserID, "uuid": u.UserUUID, "pattern": pattern}
	for _, stmt := range []string{
		`SELECT set_config('maintainerd.allow_auth_event_delete', 'erasure', true),
		        set_config('maintainerd.allow_management_audit_log_delete', 'erasure', true)`,
		`UPDATE auth_events SET
		    ip_address = CASE WHEN actor_user_id = @uid THEN '0.0.0.0'::inet ELSE ip_address END,
		    user_agent = CASE WHEN actor_user_id = @uid THEN NULL ELSE user_agent END,
		    description = ` + scrub("description") + `,
		    error_reason = ` + scrub("error_reason") + `,
		    metadata = ` + scrubJSON("metadata") + `
		 WHERE actor_user_id = @uid OR target_user_id = @uid`,
		`UPDATE management_audit_log SET
		    ip_address = CASE WHEN actor_user_id = @uid THEN NULL ELSE ip_address END,
		    user_agent = CASE WHEN actor_user_id = @uid THEN NULL ELSE user_agent END,
		    changes = ` + scrubJSON("changes") + `,
		    error_message = ` + scrub("error_message") + `
		 WHERE actor_user_id = @uid OR (resource_type = 'user' AND resource_uuid = @uuid)`,
		`UPDATE security_settings_audit SET ip_address = NULL, user_agent = NULL WHERE created_by = @uid`,
		`UPDATE integration_event_outbox SET payload = ` + scrubJSON("payload") + `
		 WHERE actor_user_id = @uid OR subject_uuid = @uuid`,
		`SELECT set_config('maintainerd.allow_auth_event_delete', '', true),
		        set_config('maintainerd.allow_management_audit_log_delete', '', true)`,
	} {
		var vars []any
		if strings.Contains(stmt, "@") {
			vars = append(vars, args)
		}
		if err := tx.Exec(stmt, vars...).Error; err != nil {
			return err
		}
	}
	return nil
}
