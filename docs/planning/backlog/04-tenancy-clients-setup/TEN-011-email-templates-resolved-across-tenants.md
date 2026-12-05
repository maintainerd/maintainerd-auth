# TEN-011: Email templates are looked up across tenants: verification mail always uses another tenant's template, and invite, reset and magic-link mail fall back to one

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Bug |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/branding/repository_email_template.go` (`FindByName`), `internal/invite/service_invite.go` (`sendInviteEmail`), `internal/authn/service_email_verification.go`, `service_forgot_password.go`, `service_magic_link.go` |
| Standard | OWASP ASVS 5.0 V8.4 (multi-tenant data isolation) |

## Summary
`FindByName(name)` returns the first active template with that name from any tenant. GORM `First` orders by primary key, so in practice it returns the system tenant's row.
- Email verification calls only this function. Every tenant's verification email is rendered from the system tenant's template, and per-tenant customizations of that template are silently ignored.
- Invite, password-reset and magic-link mail use it as the fallback when the tenant's own template is missing or inactive. So a tenant that deactivates its invite template still sends invites, with another tenant's content.

If the system tenant's template is deactivated, the lowest-ID active row belongs to whichever tenant was created next. That tenant's admin-authored HTML would then be sent to every other tenant's users.

## Evidence
`internal/branding/repository_email_template.go:64-76`:
```go
// FindByName retrieves an active email template by its name
func (r *emailTemplateRepository) FindByName(name string) (*EmailTemplate, error) {
	var template EmailTemplate
	err := r.DB().
		Where("name = ? AND status = ?", name, shared.StatusActive).
		First(&template).Error
```
`internal/authn/service_email_verification.go:379-380` — the only lookup is unscoped:
```go
func (s *emailVerificationService) sendVerificationEmail(ctx context.Context, tenantID int64, to, otp string) error {
	templateEntity, err := s.emailTemplateRepo.FindByName(EmailVerificationTemplateName)
```
`internal/invite/service_invite.go:364-367` — tenant lookup, then the cross-tenant fallback:
```go
templateEntity, err = s.emailTemplateRepo.FindByNameAndTenantID("user:invite", tenantID)
if err != nil || templateEntity == nil {
	templateEntity, err = s.emailTemplateRepo.FindByName("user:invite")
}
```
The same fallback is at `internal/authn/service_forgot_password.go:222` and `service_magic_link.go:333`. Templates are seeded per tenant (`internal/setup/seeder/010_email_template.go:27-30`) and editable per tenant (`branding/routes.go:44-64`).

## Impact / failure scenario
- Tenants cannot brand or localize their verification email. Edits save successfully and are never used, while the system tenant's edits reach every tenant's users.
- A tenant admin who deactivates the invite or reset template to stop that mail does not stop it.
- With the system tenant's template inactive, one regular tenant's admin controls the HTML (links, wording) of security emails sent to all tenants' users. That is a cross-tenant phishing vector carrying genuine OTPs and links.

## Root cause
A global, tenant-agnostic repository method exists and is used as a convenience default.

## Recommended fix
- Remove `FindByName` or restrict it to the system tenant's built-in defaults (`tenant_id = system AND is_system = true`), and use it only as an explicit "platform default" fallback.
- Make `sendVerificationEmail` look up by `(name, tenantID)` like the other flows.
- Decide the semantics of an inactive tenant template: probably "use the shipped default", never another tenant's row.

## Acceptance criteria
- [ ] A tenant's customized verification template is used for that tenant's verification mail.
- [ ] No flow can render a template whose `tenant_id` differs from the mail's tenant, except an explicit system default.

## Tests to add
- Repository/service tests with two tenants and different template bodies, asserting each tenant's mail uses its own body.
- Test with the tenant template inactive: either shipped default or error, never a foreign tenant's body.

## Related
Authn area: email verification, password reset and magic-link mail paths.

## Fix 2026-11-28
Commit 1faec2a3. `EmailTemplateRepository.FindByName` now matches only the system tenant's active row (`tenant_id = (SELECT tenant_id FROM tenants WHERE is_system = true …)`), which is the platform default, instead of the lowest-id row of any tenant. `sendVerificationEmail` looks up `FindByNameAndTenantID` first and falls back to the default, like reset, magic-link and invite. It now returns an error instead of panicking when no template exists. A tenant whose template is inactive gets the shipped system default, never another tenant's content.
- Tests: `TestSendVerificationEmail_UsesTheTenantTemplate`, `TestEmailTemplateRepository_FindByName` (now requires the system-tenant predicate). Both fail without the fix.
