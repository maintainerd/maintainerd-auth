# MTN-015: SMS, email and registration throttles are keyed on a phone, email or username with no tenant, so requests on one tenant lock that identifier out of every tenant

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authn/service_sms_login.go`, `internal/authn/handler_email_verification.go` (`emailThrottleKey`), `internal/authn/service_register.go`, `internal/platform/security` (rate-limit store) |
| Standard | OWASP ASVS V2.2.1 (anti-automation without enabling account lockout DoS), MTN-001 item 7 (no cross-tenant effects) |
| Found | Multi-tenancy review 2026-12-03 |

## Summary
Password login keys its lockout counter by tenant (`"%d:%s"`). The other abuse throttles do not:
- SMS OTP send and verify use `"sms-otp:send:" + phone` and `"sms-otp:verify:" + phone`.
- Forgot-password, magic-link and email-verification sends use `flow + ":" + email`.
- Public registration uses the bare `username`.

Phones, emails and usernames are unique only within a tenant. So a few requests against **any** tenant, including the attacker's own free tenant, lock that phone, email or username out of the same flow in **every** tenant for the lockout period (30 min by default). This also skips the victim tenant's IP restriction gate, because the requests never touch the victim tenant.

## Evidence
- `internal/authn/service_sms_login.go:115` (`sendKey := "sms-otp:send:" + phone`, recorded before the tenant or user lookup), `:199` and `:252` (`"sms-otp:verify:" + phone`).
- `internal/authn/handler_email_verification.go:225-227`:
```go
func emailThrottleKey(flow, email string) string {
	return flow + ":" + strings.ToLower(strings.TrimSpace(email))
}
```
- `internal/authn/service_register.go:414` (`security.CheckRateLimit(username)`), `:611` (`security.RecordFailedAttempt(username)`).
- Compare `internal/authn/service_login.go:274`: `fmt.Sprintf("%d:%s", tenantIDForRL, usernameOrEmail)`.

## Impact
An attacker sends 5 SMS-OTP requests to a victim's phone through their own tenant's SMS login. The victim cannot receive SMS codes in their employer's tenant for 30 minutes, and the same holds for password reset or magic-link emails by address. Repeating it keeps the victim locked out of passwordless and recovery flows in every tenant on the platform. The noisy tenant's own SMS budget (fd7c0066) is spent, not the victim tenant's, so the victim tenant's monitoring sees nothing.

## Root cause
AUN-002 added these keys per flow and address but not per tenant. The tenant is resolved later in the request than the throttle check.

## Recommended fix
Prefix every identifier-keyed throttle with the resolved tenant id, the same as login:
- `"<tenantID>:sms-otp:send:<phone>"`, `"<tenantID>:<flow>:<email>"`, `"<tenantID>:register:<username>"`.
- The tenant is known from the `client_id` before the service work (the gate middleware already resolves it, `request_tenant.go:126-152`), so move the check after `resolvePublicClient`, or pass the client's tenant into the throttle.
- Keep the per-IP limits global, because they protect the platform.
- Optionally keep a **global** per-phone send cap that is much higher (e.g. 50/hour) purely as SMS-pumping protection, without locking verification.

Preserves: the AUN-002/AUN-003 limits and messages, per-IP limits, and the tenant SMS budget.

## Acceptance criteria
- [ ] Exhausting the SMS-OTP, email-send or registration throttle for an identifier in tenant A does not affect the same identifier in tenant B.
- [ ] The limits still trigger within one tenant at today's thresholds.

## Tests to add
- `service_sms_login_test.go`, `handler_email_verification_test.go`, `service_register_test.go`: the same identifier on two tenants has independent budgets.
- A key-shape test asserting each identifier key starts with the tenant id (fails if a new unprefixed key is added).

## Related
AUN-002, AUN-003, fd7c0066 (SMS budget), MTN-010.

## Fix 2026-12-03
Commit `51bb256b`. Every identifier throttle key now starts with the tenant: `identifierThrottleKey(tenantID, flow, id)` = `"<tenant>:<flow>:<id>"`, as password login already did.
- SMS OTP send/verify (`service_sms_login.go`): keyed on the resolved client's tenant. Send's throttle moved after client resolution (still before the user lookup, so no existence oracle); verify's check moved into the transaction right after client resolution.
- Forgot-password, magic-link, email-verification send/verify (handlers) and public registration (service): keyed on the client's tenant as the pre-auth gates resolved it for this request. `gateTenants` now memoises client→tenant; read with `middleware.GateClientTenantID` (test setter `WithGateClientTenants`). Unresolved (no gate, unknown client) → tenant 0, the old global budget, so no regression; all these routes sit behind the gates.
- Preserved: AUN-002/003 thresholds and messages, per-IP limits (global), the tenant SMS budget. No global per-phone cap was added (optional in the ticket).
- Tests (fail without the tenant in the key): `TestSendEndpoints_ThrottleIsPerTenant` (forgot/magic/email-verification), `TestSendOTP_ThrottleIsPerTenant`, `TestVerifyOTP_RateLimited` (now also cross-tenant), `TestRegisterPublic_RateLimited` (now also cross-tenant), `TestGateClientTenantID`.
- Also repaired a test call already broken at `1616fa65` (`NewEmailVerificationService` missing its `tenants` argument).
- Note: `service_register.go` is also in MTN-010's scope (other fixer); my hunk is the three throttle lines near the top of `RegisterPublic` and the record/reset after the transaction.
