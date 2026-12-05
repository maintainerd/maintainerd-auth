# AUN-006: Magic-link send returns 404 "no account found with that email address", turning the public endpoint into an account-enumeration oracle

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Design change |
| Severity | Medium |
| Confidence | Confirmed (traced in code) |
| Mode | Both |
| Component | `internal/authn/service_magic_link.go`, `internal/authn/handler_magic_link.go` |
| Standard | OWASP ASVS v4 V2.2.3 / V3.2.x (no credential-flow enumeration); OWASP Authentication Cheat Sheet, "Authentication and error messages" |

## Summary
`POST /api/v1/magic-link/send` builds the correct generic response ("If an account with that email exists, we've sent a sign-in link to it") but only reaches it for addresses that exist. For an unknown address it returns a typed `NotFound` with the message "no account found with that email address", which the handler renders as a 404. An unauthenticated caller can therefore test any address against any tenant and read the answer from the status code. The behaviour is deliberate and commented, so this is a design decision to revisit rather than an oversight.

## Evidence

`internal/authn/service_magic_link.go:118`
```go
		// Find the user by email within the resolved tenant. This interactive
		// passwordless flow intentionally reports an unknown address so the login
		// page can tell the requester that no account exists.
		user, txErr = txUserRepo.FindByEmailAndTenantID(emailAddr, clientTenantID(Client))
		...
		if user == nil {
			return apperror.NewNotFound("no account found with that email address")
		}
```

while the very next step masks an *inactive* account correctly (`:130`):
```go
		if user.Status != shared.StatusActive {
			user = nil
			return nil   // generic response
		}
```
and the generic response is constructed at `:168`. The handler surfaces the service error verbatim (`handler_magic_link.go:113` → `resp.HandleServiceError`).

Every sibling flow masks: forgot-password returns the generic body for unknown and inactive addresses alike (`service_forgot_password.go:121`), and even pads the response to a 250 ms floor specifically to close the timing side channel (`service_forgot_password.go:40-46`). Email-verification send also masks (`service_email_verification.go:124`). Magic-link is the only outlier, and it is also the cheapest to probe because it is not inside the strict per-IP limiter (AUN-003) and its in-service throttle is inert (AUN-002).

A secondary oracle rides along: `clientTenantID(Client)` scopes the lookup, so the 404/200 split also discloses *which tenant* a given address belongs to.

## Impact / failure scenario
An attacker enumerates valid user addresses per tenant at 100 req/min/IP with no credential needed — the standard precursor to credential stuffing, targeted phishing, and (for a B2B IdP) competitive intelligence about a tenant's user base. The generic string is also user-visible proof that the product intended not to leak this.

## Root cause
A UX requirement ("the login page should tell the user there is no account") was satisfied at the API layer, where it is indistinguishable from an attacker's probe.

## Recommended fix
- Return the generic 200 body for unknown addresses, matching forgot-password, and pad the response to a common floor the same way (`padToMinDuration`) so the DB-shaped timing difference is not a second oracle.
- If the "no such account" affordance must stay, move it behind a signal the attacker does not control: offer it only after the user completes a CAPTCHA/proof-of-work, or surface it only on the authenticated/ invited path — and document the residual risk in `docs/features.md` as an explicit, configurable trade-off (`registration` policy flag, off by default).
- Either way, apply the strict per-IP limiter and a working per-address throttle to this route (AUN-002, AUN-003).

## Acceptance criteria
- [ ] `POST /magic-link/send` returns an identical status code and body for a known, an unknown and an inactive address.
- [ ] Response timing for known vs unknown is within the same floor used by forgot-password.
- [ ] If a "no account" affordance is retained, it is opt-in per tenant and documented as an enumeration trade-off.

## Tests to add
- `internal/authn/service_magic_link_test.go`: unknown address → same DTO and nil error as a known address; no mail dispatched.
- `internal/authn/service_magic_link_timing_test.go` (mirroring `service_forgot_password_timing_test.go`): known and unknown addresses land in the same duration band.
- `internal/authn/handler_magic_link_test.go`: 200 for unknown address.

## Related
- AUN-005 — because lookups are case-sensitive, the same endpoint also answers "no account" for an address that does exist.
- AUN-002, AUN-003 — the missing throttles that make enumeration cheap.

## Fix 2026-11-28
Commit bc0edc25. `magicLinkService.sendMagicLink` (`internal/authn/service_magic_link.go`) returns the generic "If an account with that email exists…" success for an unknown address instead of a 404. It pads every response to the forgot-password floor (`padToMinDuration`) and sends the mail through `forgotPasswordDispatch`, off the request path, so neither the status nor the timing reveals whether the account exists. The per-address throttle and the strict IP limit come from AUN-002/003. The identity SPA shows the "link sent" screen on any 2xx, so nothing changes there.
- Preserved: the per-client `AllowMagicLink` 403, inactive users silently skipped, revoking earlier links.
- Test: `TestMagicLinkService_SendMagicLink/user_not_found_returns_the_generic_success`. It fails without the fix. The test suite now sets the floor to 0 in `init`; the timing tests set their own.
