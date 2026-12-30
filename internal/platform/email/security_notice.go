package email

import (
	"context"
	"html"
	"log/slog"
	"strings"
)

// SecurityNoticeTemplate is the seeded template for security-change notices.
const SecurityNoticeTemplate = "user:security:notice"

// Changes a security notice reports (Keycloak's UPDATE_PASSWORD, UPDATE_TOTP,
// REMOVE_TOTP, UPDATE_EMAIL and IDENTITY_PROVIDER_LINK event emails).
const (
	NoticePasswordChanged    = "The password of your account was changed."
	NoticePasswordSetByAdmin = "An administrator set a new password for your account."
	NoticeMFAEnabled         = "A sign-in verification method was added to your account."
	NoticeMFARemoved         = "A sign-in verification method was removed from your account."
	NoticeMFAResetByAdmin    = "An administrator reset the sign-in verification methods of your account."
	NoticeBackupCodesRenewed = "New backup codes were generated for your account; the old ones no longer work."
	NoticeUsernameChanged    = "The username of your account was changed."
	NoticePhoneChanged       = "The phone number of your account was changed."
	NoticeIdentityLinked     = "A sign-in from another identity provider was linked to your account."
	NoticeAccountLocked      = "Sign-in to your account was locked after too many failed attempts. If that was not you, somebody may be guessing your password."
	// NoticeNewDevice takes the browser and system, then the address (AUN-040).
	NoticeNewDevice        = "Somebody signed in to your account from a device it was not used on before: %s, address %s. If it was not you, change your password."
	NoticeErasureRequested = "An administrator requested the erasure of your account. Its personal data will be deleted at the end of the retention period."
)

const securityNoticeFooter = "If this was not you, contact your administrator immediately."

// SendSecurityNotice tells the account holder at `to` that a security-relevant
// change was made to their account. It renders the tenant's
// user:security:notice template and falls back to a built-in message when the
// tenant has none. Best effort: a failure is logged, never returned, so the
// change itself is never undone by a mail outage.
func SendSecurityNotice(ctx context.Context, m *Mailer, tenantID int64, to, change string) {
	to = strings.TrimSpace(to)
	if to == "" {
		return
	}
	data := struct{ Change, LogoURL string }{Change: change, LogoURL: GetLogoURL(ctx, m, tenantID)}
	msg := &RenderedEmail{
		Subject:   "Security alert for your account",
		BodyHTML:  "<p>" + html.EscapeString(change) + "</p><p>" + securityNoticeFooter + "</p>",
		BodyPlain: change + "\n\n" + securityNoticeFooter,
	}
	if rendered, err := RenderTemplate(ctx, m, SecurityNoticeTemplate, tenantID, data); err == nil {
		msg = rendered
	}
	if err := SendEmail(ctx, m, SendEmailParams{
		TenantID:  tenantID,
		To:        to,
		Subject:   msg.Subject,
		BodyHTML:  msg.BodyHTML,
		BodyPlain: msg.BodyPlain,
	}); err != nil {
		slog.WarnContext(ctx, "email: security notice not delivered", "tenant_id", tenantID, "error", err)
	}
}
