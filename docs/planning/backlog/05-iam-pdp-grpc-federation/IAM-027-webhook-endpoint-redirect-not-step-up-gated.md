# IAM-027: Creating a webhook endpoint or changing its URL/subscriptions is not step-up gated, while comparable client edits are

| Field | Value |
|---|---|
| Status | ✅ Done |
| Type | Security |
| Severity | Low |
| Confidence | Likely — the gap is confirmed in code; open question for the owner: is redirecting the tenant's event stream meant to be as sensitive as editing a client's redirect URIs? |
| Mode | Both |
| Component | `internal/webhook/routes.go` |
| Standard | OWASP ASVS 4.0.3 V4.3.3 (step-up for sensitive admin functions); NIST SP 800-63B §4.3 (reauthentication) |
| Found | Re-audit 2026-11-28 |

## Summary
A webhook endpoint receives the tenant's integration events, which include user and account changes. Creating one, changing its URL, or adding subscriptions needs only a `webhook-endpoint:*` permission with any session strength. Editing a client's redirect URIs or config, which is a similar "where does data go" change, requires a fresh acr=2 step-up. A stolen acr=1 console session can point a subscribe-all endpoint at an attacker's URL and receive every event.

## Evidence
`internal/webhook/routes.go:35-59`: Create, Update, AddSubscription and RemoveSubscription use `PermissionMiddleware` only.
Compare `internal/client/routes.go:46-64`: client update and client URI create/update/delete all add `middleware.RequireStepUp`.

## Impact / failure scenario
An attacker with a hijacked acr=1 admin session changes an existing endpoint's URL (or creates a new subscribe-all endpoint) and receives all future event payloads. The legitimate receiver silently stops getting events.

## Root cause
Step-up gating was applied route group by route group; the webhook group was not reviewed against the same rule.

## Recommended fix
If the owner agrees it is sensitive: add `middleware.RequireStepUp` to webhook Create and Update (URL change) and to AddSubscription. Reads, delivery history, and replay stay as they are. Preserved behaviour: SSRF checks, https-only, server-generated secret shown once, quarantine.

## Acceptance criteria
- [ ] Owner decision recorded.
- [ ] If accepted: create/update/subscribe return the step-up challenge for an acr=1 session.

## Tests to add
- `internal/webhook/routes_test.go`: acr=1 → 403 step-up on the gated routes; acr=2 → passes.

## Related
IAM-020 (WIF management not step-up gated), PLT-015 (webhook retrier), PLT-018 (webhook signing secret).

## Fix 2026-11-28
- Owner decision (2026-11-28): webhook URL and subscription changes need step-up, like client URI edits.
- `internal/webhook/routes.go`: `middleware.RequireStepUp` added to `POST /webhook-endpoints/` (before the rate-limit/cap middleware), `PUT /webhook-endpoints/{uuid}`, and `POST`/`DELETE /webhook-endpoints/{uuid}/subscriptions`.
- Unchanged: reads, delivery history, status PATCH, delete, replay; SSRF checks, https-only, one-time secret, quarantine.
- Tests: `TestWebhookDestinationRoutesRequireStepUp` (acr=1 → 403 `step_up_required` on all four). It failed before the fix (400 validation / handler reached).

---
