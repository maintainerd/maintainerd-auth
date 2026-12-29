package seeder

import (
	"log/slog"

	model "github.com/maintainerd/maintainerd-auth/internal/branding"
	"github.com/maintainerd/maintainerd-auth/internal/setup/seeder/emailtemplate"
	"gorm.io/gorm"
)

// The email-changed notice is addressed to the address that just LOST the
// account, so it names both addresses: an attacker who moved the sign-in
// identity to a mailbox they control is only detectable if the real owner can
// see where it went and act on it.
const emailChangedNoticeEmailHTML = `<!DOCTYPE html>
<html>
<body style="font-family: Arial, sans-serif; text-align: center;">
{{if .LogoURL}}<img src="{{.LogoURL}}" alt="Logo" style="max-height: 50px; margin: 20px auto;" />{{end}}
<h2>Your Account Email Address Was Changed</h2>
<p>The email address on your account was changed from <strong>{{.PreviousEmail}}</strong> to <strong>{{.NewEmail}}</strong>.</p>
<p>If you did not make this change, contact your administrator immediately — whoever made it can now receive your sign-in and password-reset mail.</p>
</body>
</html>`

const emailChangedNoticeEmailPlain = `The email address on your account was changed from {{.PreviousEmail}} to {{.NewEmail}}. If you did not make this change, contact your administrator immediately — whoever made it can now receive your sign-in and password-reset mail.`

// The security notice tells the account holder about a security-relevant change
// to their account (Keycloak's password/OTP/identity-link event emails).
const securityNoticeEmailHTML = `<!DOCTYPE html>
<html>
<body style="font-family: Arial, sans-serif; text-align: center;">
{{if .LogoURL}}<img src="{{.LogoURL}}" alt="Logo" style="max-height: 50px; margin: 20px auto;" />{{end}}
<h2>Security Alert</h2>
<p>{{.Change}}</p>
<p>If you did not make this change, contact your administrator immediately.</p>
</body>
</html>`

const securityNoticeEmailPlain = `{{.Change}} If you did not make this change, contact your administrator immediately.`

// The account-deletion notice confirms a self-service deletion and carries the
// single-use link that cancels it until the erasure runs (D1).
const accountDeletionEmailHTML = `<!DOCTYPE html>
<html>
<body style="font-family: Arial, sans-serif; text-align: center;">
{{if .LogoURL}}<img src="{{.LogoURL}}" alt="Logo" style="max-height: 50px; margin: 20px auto;" />{{end}}
<h2>Your Account Is Scheduled for Deletion</h2>
<p>Your account has been disabled and will be permanently deleted on <strong>{{.ScheduledFor}}</strong>.</p>
<p>Changed your mind? Cancel the deletion before then to keep your account:</p>
<p><a href="{{.CancelURL}}" style="display: inline-block; padding: 10px 20px; background: {{.BrandColor}}; color: {{.BrandTextColor}}; text-decoration: none; border-radius: 4px;">Keep my account</a></p>
<p>If you did not ask to delete your account, use the link above and contact your administrator.</p>
</body>
</html>`

const accountDeletionEmailPlain = `Your account has been disabled and will be permanently deleted on {{.ScheduledFor}}. To keep it, cancel the deletion before then: {{.CancelURL}} If you did not ask to delete your account, use the link and contact your administrator.`

func SeedEmailTemplates(db *gorm.DB, tenantID int64) error {
	for _, t := range defaultEmailTemplates(tenantID) {
		var existing model.EmailTemplate
		err := db.Where("name = ? AND tenant_id = ?", t.Name, tenantID).First(&existing).Error
		if err == nil {
			if existing.ParametersDoc == nil && t.ParametersDoc != nil {
				db.Model(&existing).Update("parameters_doc", *t.ParametersDoc)
				slog.InfoContext(db.Statement.Context, "Email template parameters_doc updated", "name", t.Name)
			} else {
				slog.InfoContext(db.Statement.Context, "Email template already exists, skipping", "name", t.Name)
			}
			continue
		}

		if err := db.Create(&t).Error; err != nil {
			return err
		}

		slog.InfoContext(db.Statement.Context, "Email template seeded", "name", t.Name)
	}

	return nil
}

func defaultEmailTemplates(tenantID int64) []model.EmailTemplate {
	return []model.EmailTemplate{
		newEmailTemplate(
			tenantID,
			"user:invite",
			"You have an invitation",
			emailtemplate.InviteEmailHTML,
			`You have been invited to join {{.Organization}}. Accept the invitation to create your account: {{.InviteURL}}`,
			`| Parameter | Description |
|-----------|-------------|
| `+"`{{.InviteURL}}`"+` | The invitation acceptance link the recipient clicks to join |
| `+"`{{.Organization}}`"+` | The display name of the tenant they are invited to |
| `+"`{{.LogoURL}}`"+` | Your organization's logo URL from the email delivery config |`,
		),
		newEmailTemplate(
			tenantID,
			"user:password:reset",
			"Password Reset Request",
			emailtemplate.ForgotPasswordEmailHTML,
			emailtemplate.ForgotPasswordEmailPlain,
			`| Parameter | Description |
|-----------|-------------|
| `+"`{{.ResetURL}}`"+` | Signed URL that directs the user to the password reset form |
| `+"`{{.LogoURL}}`"+` | Your organization's logo URL from the email delivery config |`,
		),
		newEmailTemplate(
			tenantID,
			"user:email:verification",
			"Verify Your Email Address",
			emailtemplate.EmailVerificationEmailHTML,
			emailtemplate.EmailVerificationEmailPlain,
			`| Parameter | Description |
|-----------|-------------|
| `+"`{{.OTP}}`"+` | One-time verification code the user enters to confirm their email |
| `+"`{{.LogoURL}}`"+` | Your organization's logo URL from the email delivery config |`,
		),
		newEmailTemplate(
			tenantID,
			"user:magic_link",
			"Sign in to your account",
			emailtemplate.MagicLinkEmailHTML,
			emailtemplate.MagicLinkEmailPlain,
			`| Parameter | Description |
|-----------|-------------|
| `+"`{{.MagicLinkURL}}`"+` | Signed URL that logs the user in without a password |
| `+"`{{.LogoURL}}`"+` | Your organization's logo URL from the email delivery config |`,
		),
		newEmailTemplate(
			tenantID,
			"user:ciba:notification",
			"Authentication Request",
			emailtemplate.CIBANotificationEmailHTML,
			emailtemplate.CIBANotificationEmailPlain,
			`| Parameter | Description |
|-----------|-------------|
| `+"`{{.ClientName}}`"+` | Display name of the application requesting access |
| `+"`{{.BindingMessage}}`"+` | Optional message from the requesting application (may be empty) |
| `+"`{{.ApproveURL}}`"+` | Page where the person approves or denies the request |
| `+"`{{.LogoURL}}`"+` | Your organization's logo URL from the email delivery config |`,
		),
		newEmailTemplate(
			tenantID,
			"user:device:approved",
			"Device Authorization Approved",
			emailtemplate.DeviceApprovedEmailHTML,
			emailtemplate.DeviceApprovedEmailPlain,
			`| Parameter | Description |
|-----------|-------------|
| `+"`{{.ClientName}}`"+` | Display name of the application that was authorized |
| `+"`{{.LogoURL}}`"+` | Your organization's logo URL from the email delivery config |`,
		),
		newEmailTemplate(
			tenantID,
			"user:email:change",
			"Your email change verification code",
			emailtemplate.EmailChangeOTPEmailHTML,
			emailtemplate.EmailChangeOTPEmailPlain,
			`| Parameter | Description |
|-----------|-------------|
| `+"`{{.OTP}}`"+` | One-time verification code to confirm the email address change |
| `+"`{{.LogoURL}}`"+` | Your organization's logo URL from the email delivery config |`,
		),
		newEmailTemplate(
			tenantID,
			"user:email:changed",
			"Your account email address was changed",
			emailChangedNoticeEmailHTML,
			emailChangedNoticeEmailPlain,
			`| Parameter | Description |
|-----------|-------------|
| `+"`{{.PreviousEmail}}`"+` | The address the account used before the change (the recipient of this notice) |
| `+"`{{.NewEmail}}`"+` | The address the account now uses |
| `+"`{{.LogoURL}}`"+` | Your organization's logo URL from the email delivery config |`,
		),
		newEmailTemplate(
			tenantID,
			"user:mfa:enroll",
			"MFA Enrollment Verification",
			emailtemplate.MFAEnrollEmailHTML,
			emailtemplate.MFAEnrollEmailPlain,
			`| Parameter | Description |
|-----------|-------------|
| `+"`{{.OTP}}`"+` | One-time code to verify email during MFA enrollment |
| `+"`{{.LogoURL}}`"+` | Your organization's logo URL from the email delivery config |`,
		),
		newEmailTemplate(
			tenantID,
			"user:mfa:stepup",
			"Verification Code",
			emailtemplate.MFAStepUpEmailHTML,
			emailtemplate.MFAStepUpEmailPlain,
			`| Parameter | Description |
|-----------|-------------|
| `+"`{{.OTP}}`"+` | One-time code for identity verification (step-up / login MFA) |
| `+"`{{.LogoURL}}`"+` | Your organization's logo URL from the email delivery config |`,
		),
		newEmailTemplate(
			tenantID,
			"user:security:notice",
			"Security alert for your account",
			securityNoticeEmailHTML,
			securityNoticeEmailPlain,
			`| Parameter | Description |
|-----------|-------------|
| `+"`{{.Change}}`"+` | One sentence naming the change (password changed, verification method added or removed, username or phone changed, identity provider linked) |
| `+"`{{.LogoURL}}`"+` | Your organization's logo URL from the email delivery config |`,
		),
		newEmailTemplate(
			tenantID,
			"user:account:deletion",
			"Your account is scheduled for deletion",
			accountDeletionEmailHTML,
			accountDeletionEmailPlain,
			`| Parameter | Description |
|-----------|-------------|
| `+"`{{.ScheduledFor}}`"+` | When the account is erased (UTC) |
| `+"`{{.CancelURL}}`"+` | Single-use link that cancels the deletion; it expires at the erasure |
| `+"`{{.LogoURL}}`"+` | Your organization's logo URL from the email delivery config |`,
		),
	}
}

func newEmailTemplate(tenantID int64, name, subject, bodyHTML, bodyPlain, parametersDoc string) model.EmailTemplate {
	return model.EmailTemplate{
		TenantID:      tenantID,
		Name:          name,
		Subject:       subject,
		BodyHTML:      bodyHTML,
		BodyPlain:     &bodyPlain,
		ParametersDoc: &parametersDoc,
		Status:        "active",
	}
}
